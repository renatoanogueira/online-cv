package site

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Each language has its page, with its own lang, labels and paths, and the
// switch links them to one another.
func TestPagePerLanguage(t *testing.T) {
	from := copyData(t, "common.yaml", "fictitious: true", "fictitious: true")
	en, err := os.ReadFile(filepath.Join(from, "en.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, code := range []string{"pt", "es"} {
		if err := os.WriteFile(filepath.Join(from, code+".yaml"), en, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	target := filepath.Join(t.TempDir(), "dist")
	if err := Build(from, target); err != nil {
		t.Fatal(err)
	}
	for file, wanted := range map[string][]string{
		"index.html":    {`<html lang="en">`, `href="style.css"`, `href="pt/"`, `href="es/"`, "Timeline"},
		"pt/index.html": {`<html lang="pt-BR">`, `href="../style.css"`, `src="../page.js"`, `href="../"`, `href="../es/"`, "Linha do tempo"},
		"es/index.html": {`<html lang="es">`, `href="../pt/"`, "Línea de tiempo"},
	} {
		data, err := os.ReadFile(filepath.Join(target, file))
		if err != nil {
			t.Fatal(err)
		}
		for _, text := range wanted {
			if !strings.Contains(string(data), text) {
				t.Errorf("%s: missing %q", file, text)
			}
		}
		if file != "index.html" && strings.Contains(string(data), ">Timeline<") {
			t.Errorf("%s: label in English", file)
		}
	}
	if err := Validate(from, target); err != nil {
		t.Error(err)
	}
}
