package site

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const source = "../content/testdata"

// TestMain isolates the real list: the tests never read it.
func TestMain(m *testing.M) {
	WithPDF = false // the PDF is checked in the container, by cv validate
	home, err := os.MkdirTemp("", "home")
	if err != nil {
		panic(err)
	}
	os.Setenv("HOME", home)
	os.Unsetenv("CV_TERMS")
	os.Unsetenv("CV_TERMS_FILE")
	Warnings = io.Discard
	code := m.Run()
	os.RemoveAll(home)
	os.Exit(code)
}

func TestBuildAndValidate(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "dist")
	// twice: the second replaces the first and leaves nothing behind
	for range 2 {
		if err := Build(source, target); err != nil {
			t.Fatal(err)
		}
	}
	if err := Validate(source, target); err != nil {
		t.Fatal(err)
	}
	items, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 {
		t.Fatalf("temporary folders left: %v", items)
	}
}

func TestBuildRemovesOldFile(t *testing.T) {
	target := filepath.Join(t.TempDir(), "dist")
	if err := Build(source, target); err != nil {
		t.Fatal(err)
	}
	old := filepath.Join(target, "old.txt")
	if err := os.WriteFile(old, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Build(source, target); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatal("the old file stayed in dist")
	}
}

func TestBuildDoesNotDeleteAFile(t *testing.T) {
	target := filepath.Join(t.TempDir(), "dist")
	if err := os.WriteFile(target, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if Build(source, target) == nil {
		t.Fatal("expected an error: the target is a file")
	}
}

func TestValidateFails(t *testing.T) {
	cases := map[string]func(t *testing.T, dir string){
		"missing folder": func(t *testing.T, dir string) {},
		"missing file": func(t *testing.T, dir string) {
			if err := os.Mkdir(dir, 0o755); err != nil {
				t.Fatal(err)
			}
		},
		"empty file": func(t *testing.T, dir string) {
			if err := os.Mkdir(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "index.html"), nil, 0o644); err != nil {
				t.Fatal(err)
			}
		},
	}
	for name, prepare := range cases {
		t.Run(name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "dist")
			prepare(t, dir)
			if checkFiles(dir, []string{"index.html"}) == nil {
				t.Fatal("expected an error")
			}
		})
	}
}

func readPage(t *testing.T, target string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(target, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestInvalidContentKeepsThePrevious(t *testing.T) {
	target := filepath.Join(t.TempDir(), "dist")
	if err := Build(source, target); err != nil {
		t.Fatal(err)
	}
	before := readPage(t, target)
	if !strings.Contains(before, "Example Person") {
		t.Fatal("the page does not use the content")
	}
	if Build(t.TempDir(), target) == nil {
		t.Fatal("expected an error: source with no content")
	}
	if readPage(t, target) != before {
		t.Fatal("the target changed")
	}
}

func TestSwapRestoresThePrevious(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "dist")
	if err := Build(source, target); err != nil {
		t.Fatal(err)
	}
	before := readPage(t, target)
	if swap(filepath.Join(root, "missing"), target) == nil {
		t.Fatal("expected an error")
	}
	if readPage(t, target) != before {
		t.Fatal("the previous target was not restored")
	}
}

// copyData returns a copy of the test content with one replacement in one file.
func copyData(t *testing.T, file, old, new string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "content")
	if err := os.CopyFS(dir, os.DirFS(source)); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, file)
	data, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(data), old) {
		t.Fatalf("%s without %q: %v", file, old, err)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(string(data), old, new, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// The page does not show the phone, so the output check is proven by planting
// the number in a built file, with the switch off and on.
func TestNumberInOutputs(t *testing.T) {
	on := copyData(t, "common.yaml", "+000 000 000 000", "+000 000 000 000\n  publish: true")
	for _, from := range []string{source, on} {
		target := filepath.Join(t.TempDir(), "dist")
		if err := Build(from, target); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(readPage(t, target), "000 000") {
			t.Fatal("the number went to the page")
		}
		if err := os.WriteFile(filepath.Join(target, "cv.md"), []byte("tel. 000000000000"), 0o644); err != nil {
			t.Fatal(err)
		}
		if Validate(from, target) == nil {
			t.Fatal("expected an error: number in the output")
		}
	}
}

// A number that reaches the page through a shown field blocks before the swap.
func TestBuildBlockedBeforeSwap(t *testing.T) {
	target := filepath.Join(t.TempDir(), "dist")
	if err := Build(source, target); err != nil {
		t.Fatal(err)
	}
	before := readPage(t, target)
	bad := copyData(t, "en.yaml", "title: Example Engineering", "title: Call 912 345 678")
	if Build(bad, target) == nil {
		t.Fatal("expected an error: phone in the title")
	}
	// straight in the outputs, without the content check
	t.Setenv("CV_TERMS", "example engineering")
	if Build(source, target) == nil {
		t.Fatal("expected an error: blocked term")
	}
	if readPage(t, target) != before {
		t.Fatal("the target changed")
	}
}

func TestOutputItCannotRead(t *testing.T) {
	target := filepath.Join(t.TempDir(), "dist")
	if err := Build(source, target); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, "cv.pdf"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if Validate(source, target) == nil {
		t.Fatal("expected an error for the PDF")
	}
}

func TestListRequiredForRealContent(t *testing.T) {
	real := copyData(t, "common.yaml", "fictitious: true\n", "")
	target := filepath.Join(t.TempDir(), "dist")
	err := Build(real, target)
	if err == nil || !strings.Contains(err.Error(), "missing the blocked-terms list") {
		t.Fatalf("expected a missing list, got %v", err)
	}
	t.Setenv("CV_TERMS", "made up name")
	if err := Build(real, target); err != nil {
		t.Fatal(err)
	}
}

// A comment does not go to the page: only the content check catches it.
func TestPhoneInAComment(t *testing.T) {
	bad := copyData(t, "en.yaml", "profile: Fictitious profile", "# call 912 345 678\nprofile: Fictitious profile")
	target := filepath.Join(t.TempDir(), "dist")
	if Build(bad, target) == nil {
		t.Fatal("expected an error: phone in the profile")
	}
}
