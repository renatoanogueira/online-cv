package privacy

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const number = "+351 912 345 678" // fictitious

func folder(t *testing.T, name, text string) string {
	t.Helper()
	p, err := os.MkdirTemp("", "c")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(p) })
	if err := os.WriteFile(filepath.Join(p, name), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func isolate(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv(envContent, "")
	t.Setenv(envFile, "")
	return home
}

func TestPhoneInOutputs(t *testing.T) {
	output := Rule{Phones: true, Declared: number}
	for _, text := range []string{
		"Call +351 912 345 678",
		"Call 912345678",
		"912-345-678",
		"912\u00a0345\u00a0678",
		`<a href="tel:+351912345678">`,
		"&#43;351 912 345 678",
		"<p>(11) 98765-4321</p>", // another number
	} {
		if Check(folder(t, "index.html", text), output) == nil {
			t.Errorf("did not flag %q", text)
		}
	}
	for _, text := range []string{
		"2010-2015",
		"2010-03 to 2015-02",
		"2008 2010 2012",
		"03/2015 - 05/2019",
		"10 000 000 hits",
		"port 8080, version 1.27.4",
	} {
		if err := Check(folder(t, "index.html", text), output); err != nil {
			t.Errorf("flagged %q: %v", text, err)
		}
	}
}

func TestPhoneInContent(t *testing.T) {
	rule := Rule{Phones: true, Declared: number, InContent: true}
	right := "phone:\n  number: " + number + "\n"
	if err := Check(folder(t, "common.yaml", right), rule); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{
		"common.yaml repeated":  right + "name: 912 345 678\n",
		"same line":             "phone:\n  number: " + number + " # " + number + "\n",
		"outside the field":     "name: " + number + "\n",
		"other number in field": "phone:\n  number: +351 934 000 111\n",
	} {
		if Check(folder(t, "common.yaml", text), rule) == nil {
			t.Errorf("did not flag %s", name)
		}
	}
	if Check(folder(t, "en.yaml", "  number: "+number), rule) == nil {
		t.Error("did not flag the number in en.yaml")
	}
}

func TestTerms(t *testing.T) {
	list, err := parse("# fictitious\nRua Inventada\n\nAna\nJosé Falso\n")
	if err != nil {
		t.Fatal(err)
	}
	rule := Rule{Terms: list}
	for _, text := range []string{
		"I live at rua inventada, 1", "RUA  INVENTADA", "profile: >\n  on Rua\n  Inventada",
		"rua-inventada", "Jose Falso", "Jose\u0301 falso", "Rua&#32;Inventada", "ana@example.com",
	} {
		err := Check(folder(t, "a.txt", text), rule)
		if err == nil {
			t.Errorf("did not flag %q", text)
			continue
		}
		for _, w := range []string{"inventada", "falso", "ana"} {
			if strings.Contains(strings.ToLower(err.Error()), w) {
				t.Errorf("the message repeats the term: %v", err)
			}
		}
	}
	if err := Check(folder(t, "a.txt", "banana week; rua with no name inventada"), rule); err != nil {
		t.Error(err)
	}
	if _, err := parse("ab\n"); err == nil {
		t.Error("expected an error for a short term")
	}
}

func TestLoadTerms(t *testing.T) {
	home := isolate(t)
	want := func(n int) {
		t.Helper()
		list, err := LoadTerms()
		if err != nil || len(list) != n {
			t.Fatalf("got %d terms and error %v, want %d", len(list), err, n)
		}
	}
	want(0) // no list

	def := filepath.Join(home, ".config", "online-cv")
	if err := os.MkdirAll(def, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(def, "blocked-terms.txt"), []byte("one term\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	want(1)

	t.Setenv(envFile, filepath.Join(folder(t, "l.txt", "one\nto\nthree\nfour\n"), "l.txt"))
	if _, err := LoadTerms(); err == nil {
		t.Fatal("expected an error: 'to' has fewer than 3 letters")
	}
	t.Setenv(envFile, filepath.Join(home, "missing"))
	if _, err := LoadTerms(); err == nil {
		t.Fatal("expected an error: the given path does not exist")
	}
	t.Setenv(envFile, "relative.txt")
	if _, err := LoadTerms(); err == nil {
		t.Fatal("expected an error: relative path")
	}
	// the file exists and is valid: only its place is the problem
	repo := folder(t, "list.txt", "one term\n")
	t.Chdir(repo)
	here, _ := os.Getwd()
	t.Setenv(envFile, filepath.Join(here, "list.txt"))
	if _, err := LoadTerms(); err == nil {
		t.Fatal("expected an error: list inside the repository")
	}
	t.Setenv(envContent, "alpha\nbeta\n")
	want(2) // the variable with the content comes first
	t.Setenv(envContent, " \n")
	t.Setenv(envFile, "")
	want(1) // an empty variable counts as absent
}

// Ways of writing that would escape a plain reading of the file.
func TestNothingEscapes(t *testing.T) {
	list, err := parse("girafa lilás\n")
	if err != nil {
		t.Fatal(err)
	}
	r := Rule{Terms: list, Phones: true, Declared: number}
	for _, tc := range [][2]string{
		{"a.html", "girafa <b>lilás</b>"},
		{"a.txt", "?q=girafa%20lil%C3%A1s"},
		{"a.txt", "gira\u200bfa li\u00adlás"},
		{"a.yaml", `perfil: "gir\u0061fa lilás"`},
		{"a.html", "<span>912</span> <span>345</span> <span>678</span>"},
		{"a.txt", "912%20345%20678"},
		{"a.txt", "912\n345 678"},
		{"a.yaml", "perfil: >\n  912 345\n  678\n"},
		{"a.yaml", `perfil: "\u0039\u0031\u0032345678"`},
		{"a.txt", "912\u2011345·678"},
		{"a.txt", "912_345_678"},
		{"a.txt", "girafa\u200blilás"},
		{"a.txt", "girafa&#8203;lilás"},
		{"a.html", "gira<b>fa</b> lilás"},
		{"a.HTM", "girafa <i>lilás</i>"},
		{"a.json", `{"x": "gir\u0061fa lilás"}`},
		{"a.html", "<span>934</span>\n      <span>000</span>\n      <span>111</span>"},
		{"a.html", "<li><b>934</b></li> <li><b>000</b></li> <li><b>111</b></li>"},
		{"a.txt", "tel 934\n    000 111"},
		{"girafa%20lil%C3%A1s.md", "limpo"},
		{"girafa\u200blilas.md", "limpo"},
		{"girafa\u200blilas.txt", "girafa lilás"},
		{"a.txt", "(912) - 345 678"},
		{"a.html", "<p>(21) - 3456-7890</p>"},
		{"girafa-lilas.md", "limpo"},
		{"912345678.txt", "limpo"},
		{"a.docx", "PK\x03\x04\x00\x00"},
		{"a.txt", "Jos\xe9"}, // Latin-1
	} {
		dir := folder(t, tc[0], tc[1])
		err := Check(dir, r)
		if err == nil {
			t.Errorf("did not flag %q in %s", tc[1], tc[0])
			continue
		}
		// the random name of the temporary folder may contain the digits
		if m := strings.ReplaceAll(err.Error(), dir, ""); strings.Contains(m, "girafa") || strings.Contains(m, "912345678") || strings.Contains(m, "3456") {
			t.Errorf("the message repeats the value: %v", err)
		}
	}
}

func TestCommentInTheMiddle(t *testing.T) {
	if _, err := parse("girafa # apelido\n"); err == nil {
		t.Fatal("expected an error")
	}
}

func TestNoPanicNorWrongLine(t *testing.T) {
	r := Rule{Phones: true, Declared: number, InContent: true}
	text := "a: x%0A%0A%0A%0A912345000\nphone:\n  number: " + number + "\n"
	err := Check(folder(t, "common.yaml", text), r)
	if err == nil || !strings.Contains(err.Error(), "line 1:") || strings.Contains(err.Error(), "line 3:") {
		t.Fatalf("expected only line 1: %v", err)
	}
	ok := "a: x%0Ay&#10;z\nphone:\n  number: " + number + "\n"
	if err := Check(folder(t, "common.yaml", ok), r); err != nil {
		t.Fatal(err)
	}
}

func TestOnlyOneCommonYAML(t *testing.T) {
	r := Rule{Phones: true, Declared: number, InContent: true}
	right := "phone:\n  number: " + number + "\n"
	p := folder(t, "common.yaml", right)
	if err := os.WriteFile(filepath.Join(p, ".DS_Store"), []byte{0, 1}, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Check(p, r); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(p, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(p, "sub", "common.yaml"), []byte(right), 0o644); err != nil {
		t.Fatal(err)
	}
	if Check(p, r) == nil {
		t.Fatal("expected an error: second common.yaml")
	}
}

// cv and .DS_Store are exempt only when binary.
func TestExemptionOnlyForBinary(t *testing.T) {
	list, err := parse("girafa lilás\n")
	if err != nil {
		t.Fatal(err)
	}
	r := Rule{Terms: list}
	for _, name := range []string{"cv", ".DS_Store"} {
		if err := Check(folder(t, name, "\x00\x01"), r); err != nil {
			t.Errorf("binary %s: %v", name, err)
		}
		if Check(folder(t, name, "girafa lilás"), r) == nil {
			t.Errorf("text %s passed unchecked", name)
		}
	}
}
