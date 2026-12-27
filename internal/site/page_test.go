package site

import (
	"html/template"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/renatoanogueira/online-cv/internal/content"
	"github.com/renatoanogueira/online-cv/templates"
)

// texts gathers every string of a value, except the given fields.
func texts(v reflect.Value, skip map[string]bool, list []string) []string {
	switch v.Kind() {
	case reflect.String:
		if v.String() != "" {
			list = append(list, v.String())
		}
	case reflect.Struct:
		for i := range v.NumField() {
			if !skip[v.Type().Field(i).Name] {
				list = texts(v.Field(i), skip, list)
			}
		}
	case reflect.Slice:
		for i := range v.Len() {
			list = texts(v.Index(i), skip, list)
		}
	case reflect.Map:
		for _, k := range v.MapKeys() {
			list = texts(v.MapIndex(k), skip, list)
		}
	}
	return list
}

func buildPage(t *testing.T, from string) string {
	t.Helper()
	target := filepath.Join(t.TempDir(), "dist")
	if err := Build(from, target); err != nil {
		t.Fatal(err)
	}
	return readPage(t, target)
}

// Everything in the source shows on the page, except control fields, the phone
// and the months (which show inside dates).
func TestPageHasAllTheContent(t *testing.T) {
	c, err := content.Load(source)
	if err != nil {
		t.Fatal(err)
	}
	// with the PDF button and the form, without printing: their labels go in
	WithPDF, ContactForm = true, true
	defer func() { WithPDF, ContactForm = false, false }()
	target := t.TempDir()
	if err := write(target, c, WithPDF); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(target, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	out := string(data)
	skip := map[string]bool{"ID": true, "Phone": true, "Updated": false, "Start": true, "End": true, "Date": true, "Months": true, "ShowPhone": true}
	wanted := texts(reflect.ValueOf(c.Texts), skip, nil)
	skip["Updated"] = true // in common.yaml it is a date, checked below
	wanted = texts(reflect.ValueOf(c.Common), skip, wanted)
	wanted = append(wanted,
		"Mar 2015", "2010", "Feb 2015", "2020", "2005", "2009", "24 Dec 2026",
		`datetime="2015-03"`, `datetime="2026-12-24"`)
	for _, text := range wanted {
		if !strings.Contains(out, text) && !strings.Contains(out, template.HTMLEscapeString(text)) {
			t.Errorf("the page does not show %q", text)
		}
	}
	if strings.Contains(out, "000 000") {
		t.Error("the phone went to the page")
	}
}

// Without a chat bot there is nothing to receive the form: no button, no dialog.
func TestContactFormOnlyWhenTurnedOn(t *testing.T) {
	for _, on := range []bool{false, true} {
		ContactForm = on
		out := buildPage(t, source)
		ContactForm = false
		for _, part := range []string{`data-open="request"`, `<dialog id="request"`} {
			if strings.Contains(out, part) != on {
				t.Errorf("form on=%v, %q wrong", on, part)
			}
		}
	}
}

// With only what is required, no empty title or loose separator is left.
func TestMinimalPage(t *testing.T) {
	from := t.TempDir()
	common := `fictitious: true
updated: 2026-12-24
name: Example Person
email: person@example.com
experience:
  - id: only
    company: Company
    start: 2010
    end: current
`
	en := `title: Title
location: City
profile: Profile.
experience:
  only:
    role: Role
    items: [Activity]
`
	for name, text := range map[string]string{"common.yaml": common, "en.yaml": en} {
		if err := os.WriteFile(filepath.Join(from, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	out := buildPage(t, from)
	for _, leftover := range []string{`id="skills"`, `id="certifications"`, `id="education"`, `id="languages"`, "Company ·", `datetime=""`} {
		if strings.Contains(out, leftover) {
			t.Errorf("left over %q", leftover)
		}
	}
}

func TestPageEscapesHTML(t *testing.T) {
	from := copyData(t, "en.yaml", "title: Example Engineering", `title: "<script>alert(1)</script>"`)
	if strings.Contains(buildPage(t, from), "<script>") {
		t.Fatal("HTML from a field went out unescaped")
	}
}

// Whole fragments, so one text does not stand for the same text elsewhere.
func TestPageFragments(t *testing.T) {
	out := buildPage(t, source)
	order := []string{
		`<link rel="stylesheet" href="style.css">`,
		"<h1>Example Person</h1>",
		`<p class="headline">Example Engineering</p>`,
		"<h3>Role B</h3>",
		`<time datetime="2015-03">Mar 2015</time> – Present</p>`,
		`<li class="tag">ToolOne</li>`,
		"<h3>Role A</h3>",
		`<time datetime="2010">2010</time> – <time datetime="2015-02">Feb 2015</time></p>`,
		`<time datetime="2020">2020</time>`,
		`<time datetime="2005">2005</time> – <time datetime="2009">2009</time>`,
	}
	rest := out
	for _, fragment := range order {
		_, after, found := strings.Cut(rest, fragment)
		if !found {
			t.Fatalf("missing or out of order: %q", fragment)
		}
		rest = after
	}
}

// A name ending in a number, followed by a year, must not look like a phone.
func TestNameWithNumberBeforeTheDate(t *testing.T) {
	for _, change := range [][3]string{
		{"en.yaml", "role: Role A", "role: ISO 27001 Auditor"},
		{"en.yaml", "course: Example Course", "course: ISO 27001 Auditor"},
		{"en.yaml", "name: Example Certification", "name: CCNA 200-301"},
	} {
		from := copyData(t, change[0], change[1], change[2])
		path := filepath.Join(from, "common.yaml")
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		// without an issuer, the date sits right after the name
		if err := os.WriteFile(path, []byte(strings.Replace(string(data), "    issuer: Example Issuer\n", "", 1)), 0o644); err != nil {
			t.Fatal(err)
		}
		buildPage(t, from)
	}
}

// Education with no end and a certification with no date leave nothing behind.
func TestPageWithoutOptionals(t *testing.T) {
	from := copyData(t, "common.yaml", "    end: 2009\n", "")
	path := filepath.Join(from, "common.yaml")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(string(data), "    date: 2020\n", "", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	out := buildPage(t, from)
	if !strings.Contains(out, `<time datetime="2005">2005</time></span>`) {
		t.Error("education with no end must show only the start")
	}
	if strings.Contains(out, `datetime=""`) || strings.Contains(out, "Issued") {
		t.Error("an empty date or a label without date was left")
	}
}

// A period followed by a description starting with a number is not a phone.
func TestNumberAfterThePeriod(t *testing.T) {
	buildPage(t, copyData(t, "en.yaml", "- Another fictitious activity", "- 150 000 hits a day"))
}

// A job that starts and ends on the same date shows the date only once.
func TestPageSingleDatePeriod(t *testing.T) {
	c := &content.Content{
		Common: content.Common{Updated: "2026", Experience: []content.Job{{ID: "a", Start: "2017", End: "2017"}}},
	}
	model, err := template.ParseFS(templates.Files, "index.html")
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := model.Execute(&out, assemble(c)); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `<time datetime="2017">2017</time></p>`) {
		t.Error("the period is not just the date, once")
	}
}
