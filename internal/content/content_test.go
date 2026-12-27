package content

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// copyData returns a copy of testdata with one text replacement in one file.
func copyData(t *testing.T, file, old, new string) string {
	t.Helper()
	// neutral name: t.TempDir() carries the subtest name, which shows in the
	// error and would make the message comparison pass on its own
	dir, err := os.MkdirTemp("", "c")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	for _, name := range []string{"common.yaml", "en.yaml"} {
		data, err := os.ReadFile(filepath.Join("testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		text := string(data)
		if name == file {
			if !strings.Contains(text, old) {
				t.Fatalf("%s does not contain %q", name, old)
			}
			text = strings.Replace(text, old, new, 1)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestLoad(t *testing.T) {
	c, err := Load("testdata")
	if err != nil {
		t.Fatal(err)
	}
	// unquoted, they must arrive as the written text
	for _, tc := range [][2]string{
		{c.Common.Experience[1].Start, "2010"},
		{c.Common.Experience[0].Start, "2015-03"},
		{c.Common.Phone.Number, "+000 000 000 000"},
		{c.Common.Updated, "2026-12-24"},
	} {
		if tc[0] != tc[1] {
			t.Errorf("got %q, want %q", tc[0], tc[1])
		}
	}
	if c.Common.Phone.Publish {
		t.Error("publishing the phone must start off")
	}
}

func TestNumberWithoutSpacesStaysText(t *testing.T) {
	c, err := Load(copyData(t, "common.yaml", "+000 000 000 000", "+000000000"))
	if err != nil {
		t.Fatal(err)
	}
	if c.Common.Phone.Number != "+000000000" {
		t.Fatalf("got %q", c.Common.Phone.Number)
	}
}

func TestLoadFails(t *testing.T) {
	const c, e = "common.yaml", "en.yaml"
	cases := []struct{ name, file, old, new, want string }{
		{"address at the root", c, "name: Example", "address: X Street\nname: Example", "line 4: unknown field"},
		{"address in a block", c, "company: Company B", "company: Company B\n    address: X Street", "unknown field"},
		{"field in phone", c, "  number:", "  other: 1\n  number:", "unknown field"},
		{"address in the texts", e, "location: City", "address: X Street\nlocation: City", "unknown field"},
		{"address in a text", e, "role: Role B", "role: Role B\n    address: X Street", "unknown field"},
		{"repeated key", c, "email:", "name: Other\nemail:", "repeated key"},
		{"second document", e, "title:", "title: X\n---\ntitle:", "single document"},
		{"no name", c, "name: Example Person", "name: ''", "common.name"},
		{"repeated id", c, "id: company-a", "id: company-b", "experience[1]: repeated id"},
		{"block without text", c, "  - id: portuguese", "  - id: portuguese\n  - id: english", "missing the text of block common.languages[1]"},
		{"text without block", e, "  cert:\n", "  extra:\n    name: X\n  cert:\n", "en.certifications: 1 text(s) without a block"},
		{"malformed date", c, "start: 2015-03", "start: 03/2015", "YYYY"},
		{"invalid month", c, "start: 2015-03", "start: 2015-13", "YYYY"},
		{"end before start", c, "end: 2015-02", "end: 2009-12", "before start"},
		{"link without https", c, "https://example.com", "javascript:alert(1)", "use an https address"},
		{"publish without number", c, "number: +000 000 000 000", "publish: true", "phone.number"},
		{"empty item", e, "- Fictitious item", "- ''", "items[0]"},
		{"missing end", c, "    end: current\n", "", "experience[0].end: required"},
		{"position after repeated", c, "  - id: portuguese", "  - id: portuguese\n  - id: portuguese\n  - id: english", "block common.languages[2]"},
		{"email with parameter", c, "person@example.com", "x?bcc=y@example.com", "common.email"},
		{"updated date", c, "updated: 2026-12-24", "updated: 2026-02-30", "common.updated"},
		{"empty technology", c, "    end: 2015-02\n", "    end: 2015-02\n    technologies: ['']\n", "experience[1].technologies[0]"},
		{"no experience", c, "experience:\n  - id: company-b\n    company: Company B\n    start: 2015-03\n    end: current\n    technologies: [ToolOne, ToolTwo]\n  - id: company-a\n    company: Company A\n    start: 2010\n    end: 2015-02\n", "", "at least one job"},
		{"job without items", e, "    items:\n      - Fictitious activity\n", "", "experience[0].items: required"},
		{"skill without items", e, "    items:\n      - Fictitious item\n", "", "skills[0].items: required"},
		{"short phone", c, "+000 000 000 000", "12345", "at least 9 digits"},
		{"fictitious with real email", c, "person@example.com", "person@domain.pt", "common.fictitious"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Load(copyData(t, tc.file, tc.old, tc.new))
			if err == nil {
				t.Fatal("expected an error")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error without %q: %v", tc.want, err)
			}
		})
	}
}

func TestSameYearWithMonthOnOneSide(t *testing.T) {
	if _, err := Load(copyData(t, "common.yaml", "end: 2015-02", "end: 2010")); err != nil {
		t.Fatal(err)
	}
}

// No value from the file may show in the message, which goes to the CI log.
func TestErrorDoesNotRepeatValue(t *testing.T) {
	const s = "912345678"
	cases := []struct{ name, file, old, new string }{
		{"unknown field", "common.yaml", "name: Example", s + ": x\nname: Example"},
		{"repeated key", "common.yaml", "email:", "x" + s + ": a\nx" + s + ": b\nemail:"},
		{"wrong subfield", "common.yaml", "  number:", "  " + s + ":"},
		{"wrong type", "common.yaml", "phone:\n  number: +000 000 000 000", "phone: " + s},
		{"syntax", "common.yaml", "name: Example Person", "name: \"" + s},
		{"syntax 2", "common.yaml", "name: Example Person", "name: [" + s + ": : :"},
		{"missing alias", "common.yaml", "name: Example Person", "name: *x" + s},
		{"date", "common.yaml", "start: 2015-03", "start: " + s},
		{"url", "common.yaml", "https://example.com", "http://" + s},
		{"phone", "common.yaml", "+000 000 000 000", "tel " + s},
		{"id", "common.yaml", "id: cloud", "id: tel-" + s},
		{"slug id", "common.yaml", "  - id: portuguese", "  - id: purple-giraffe\n  - id: portuguese"},
		{"text without block", "en.yaml", "  cert:\n", "  purple-giraffe:\n    name: X\n  cert:\n"},
		{"key in texts", "en.yaml", "  cert:\n", "  t" + s + ":\n    name: X\n  cert:\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Load(copyData(t, tc.file, tc.old, tc.new))
			if err == nil {
				t.Fatal("expected an error")
			}
			// the file path does not count
			if strings.Contains(err.Error(), "91234") || strings.Contains(err.Error(), "giraffe") {
				t.Fatalf("the message repeats the value: %v", err)
			}
		})
	}
}
