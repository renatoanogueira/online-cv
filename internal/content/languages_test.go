package content

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The program's three label sets are complete.
func TestLabelsOfEveryLanguage(t *testing.T) {
	base, err := Load("testdata")
	if err != nil {
		t.Fatal(err)
	}
	for _, code := range Codes {
		c := *base
		c.Code, c.Texts.Labels = code, Labels{}
		if err := readLabels(code, &c.Texts.Labels); err != nil {
			t.Fatal(err)
		}
		if err := validate(&c); err != nil {
			t.Error(err)
		}
	}
	c := *base
	c.Texts.Labels.Close = ""
	if err := validate(&c); err == nil || !strings.Contains(err.Error(), "en.labels.close") {
		t.Errorf("empty label accepted: %v", err)
	}
}

// A language is used when its file exists, and it cannot lose a line.
func TestSecondLanguage(t *testing.T) {
	en, err := os.ReadFile(filepath.Join("testdata", "en.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct{ old, new, want string }{
		"complete":   {"", "", ""},
		"extra line": {"      - Fictitious activity\n", "      - Fictitious activity\n      - Extra\n", "pt.experience"},
	} {
		dir := copyData(t, "common.yaml", "fictitious: true", "fictitious: true")
		pt := strings.Replace(string(en), tc.old, tc.new, 1)
		if err := os.WriteFile(filepath.Join(dir, "pt.yaml"), []byte(pt), 0o644); err != nil {
			t.Fatal(err)
		}
		c, err := Load(dir)
		if tc.want == "" {
			if err != nil || len(c.Languages()) != 2 || c.Languages()[1].Texts.Labels.Profile != "Perfil" {
				t.Errorf("%s: %v", name, err)
			}
		} else if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: want %q, got %v", name, tc.want, err)
		}
	}
}
