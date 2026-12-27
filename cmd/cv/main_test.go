package main

import (
	"os"
	"strings"
	"testing"
)

func TestRun(t *testing.T) {
	example := os.DirFS("../../internal/content/testdata")
	root := t.TempDir()
	if err := os.CopyFS(root+"/content", example); err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("CV_TERMS", "")
	t.Setenv("CV_TERMS_FILE", "")
	t.Setenv("CV_CONTACT_FORM", "")
	for _, args := range [][]string{nil, {"other"}, {"build", "extra"}, {"validate"}} {
		if run(args) == nil {
			t.Fatalf("%q: expected an error", args)
		}
	}
	form := func() bool {
		page, err := os.ReadFile("dist/index.html")
		if err != nil {
			t.Fatal(err)
		}
		return strings.Contains(string(page), `id="request"`)
	}
	for _, args := range [][]string{{"build", "--no-pdf"}, {"validate", "--no-pdf"}, {"privacy"}} {
		if err := run(args); err != nil {
			t.Fatalf("%q: %v", args, err)
		}
	}
	// without a bot there is no form to send
	if form() {
		t.Error("the form showed without a bot")
	}
	t.Setenv("CV_CONTACT_FORM", "true")
	if err := run([]string{"build", "--no-pdf"}); err != nil {
		t.Fatal(err)
	}
	if !form() {
		t.Error("the form is missing")
	}
	// broken content: validate fails even with dist/ ready
	if err := os.WriteFile("content/common.yaml", []byte("address: x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"build", "--no-pdf"}, {"validate", "--no-pdf"}} {
		if run(args) == nil {
			t.Fatalf("%q: expected an error", args)
		}
	}
}
