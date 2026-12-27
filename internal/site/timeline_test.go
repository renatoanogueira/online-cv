package site

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/renatoanogueira/online-cv/internal/content"
	"github.com/renatoanogueira/online-cv/internal/privacy"
)

func TestTimeline(t *testing.T) {
	common := content.Common{Updated: "2020-06-15", Experience: []content.Job{
		{Start: "2020-03", End: content.Current}, // starts in the year of the update
		{Start: "2015", End: "2015"},             // a single year
		{Start: "2010-07", End: "2015-06"},
	}}
	jobs := make([]job, 3)
	axis := timeline(common, jobs)
	// axis from 2010 to 2021: 11 years
	want := []bar{{X: "92.4", Width: "4.5"}, {X: "45.5", Width: "4.5"}, {X: "4.5", Width: "45.5"}}
	for i, w := range want {
		if jobs[i].Bar != w {
			t.Errorf("bar %d: %v, want %v", i, jobs[i].Bar, w)
		}
	}
	if len(axis) == 0 || axis[0] != (mark{X: "0.0", Year: 2010}) || axis[len(axis)-1].Year > 2020 {
		t.Errorf("axis: %v", axis)
	}
}

func TestBarFitsInTheChart(t *testing.T) {
	common := content.Common{Updated: "2020-12-31", Experience: []content.Job{{Start: "2020-12", End: content.Current}}}
	jobs := make([]job, 1)
	timeline(common, jobs)
	if b := jobs[0].Bar; b != (bar{X: "50.0", Width: "50.0"}) {
		t.Errorf("bar: %v", b)
	}
}

// fakeNumber is built in parts: this file is checked too.
var fakeNumber = "+000 " + "123 456 " + "789"

func withPhone(t *testing.T, publish string) string {
	return copyData(t, "common.yaml", "number: +000 000 000 000", "number: \""+fakeNumber+"\"\n  publish: "+publish)
}

func TestPhoneButton(t *testing.T) {
	code := encode(fakeNumber)
	on := buildPage(t, withPhone(t, "true"))
	if !strings.Contains(on, `data-t="`+code+`"`) {
		t.Error("the button is missing")
	}
	if strings.Contains(on, "123 456") || strings.Contains(on, "123456") {
		t.Error("the number went out as text")
	}
	off := buildPage(t, withPhone(t, "false"))
	if strings.Contains(off, code) || strings.Contains(off, "class=\"button phone\"") {
		t.Error("switch off, but there is a button")
	}
}

// The encoded number outside the button blocks the output.
func TestEncodedOutsideTheButton(t *testing.T) {
	phone := content.Phone{Number: fakeNumber, Publish: true}
	code := encode(fakeNumber)
	button := `<button data-t="` + code + `"></button>`
	for name, tc := range map[string]struct {
		file, text  string
		publish, ok bool
	}{
		"on the button": {"index.html", button, true, true},
		"twice":         {"index.html", button + button, true, false},
		"loose":         {"index.html", button + code, true, false},
		"other file":    {"cv.md", button, true, false},
		"off":           {"index.html", button, false, false},
	} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, tc.file), []byte(tc.text), 0o644); err != nil {
			t.Fatal(err)
		}
		phone.Publish = tc.publish
		if err := checkButton(dir, []string{"index.html"}, phone); (err == nil) != tc.ok {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// Only the exact font passes: one more byte fails.
func TestOnlyTheExactFont(t *testing.T) {
	font, err := os.ReadFile("../../templates/fonts/Archivo.woff2")
	if err != nil {
		t.Fatal(err)
	}
	if !privacy.AcceptedBinary(font) {
		t.Error("the repository font is not on the list")
	}
	if privacy.AcceptedBinary(append(font, 0)) {
		t.Error("a changed font passed")
	}
}
