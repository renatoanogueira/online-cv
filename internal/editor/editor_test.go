package editor

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/renatoanogueira/online-cv/internal/content"
)

// folder copies the fictitious example and adds a second language.
func folder(t *testing.T) string {
	t.Helper()
	d := t.TempDir()
	for _, name := range []string{"common.yaml", "en.yaml"} {
		data, err := os.ReadFile(filepath.Join("..", "content", "testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		targets := []string{name}
		if name == "en.yaml" {
			targets = append(targets, "pt.yaml")
		}
		for _, target := range targets {
			if err := os.WriteFile(filepath.Join(d, target), data, 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	return d
}

func read(t *testing.T, dir string) Document {
	t.Helper()
	d, _, err := Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func version(t *testing.T, dir string) string {
	t.Helper()
	v, err := Version(dir)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func both(value string) Text  { return Text{"en": value, "pt": value} }
func lines(v ...string) Lines { return Lines{"en": v, "pt": v} }

func TestSaveWithoutChangeWritesNothing(t *testing.T) {
	dir := folder(t)
	before := version(t, dir)
	if _, err := Save(dir, read(t, dir), before); err != nil {
		t.Fatal(err)
	}
	if version(t, dir) != before {
		t.Error("written again with no change")
	}
}

// The first save neither loses nor swaps anything of the document.
func TestRoundTrip(t *testing.T) {
	dir := folder(t)
	d := read(t, dir)
	d.Name = "Another Person"
	if _, err := Save(dir, d, ""); err != nil {
		t.Fatal(err)
	}
	back := read(t, dir)
	d.Updated = back.Updated
	a, _ := json.Marshal(d)
	b, _ := json.Marshal(back)
	if !bytes.Equal(a, b) {
		t.Errorf("changed on the way back:\n%s\n%s", a, b)
	}
}

func TestAddChangeReorderRemove(t *testing.T) {
	dir := folder(t)
	d := read(t, dir)
	d.Links = append(d.Links, content.Link{Name: "New Blog", URL: "https://example.com/blog"})
	d.Skills = append(d.Skills, Skill{Name: both("New Group"), Items: lines("One", " ", "Two")})
	d.Experience = append([]Job{{Company: "New Company", Start: "2020", End: "current", Role: both("Role"), Location: both(""), Items: lines("Did something")}}, d.Experience...)
	d.Certifications = append(d.Certifications, Certification{Name: both("New Badge")})
	d.Education = append(d.Education, Education{Institution: "New School", Start: "2000", Course: both("New Course")})
	d.Languages = append(d.Languages, Language{Name: both("Italian"), Level: both("A1")})
	d.Profile = Text{"en": "Changed profile.", "pt": d.Profile["pt"]}
	warnings, err := Save(dir, d, version(t, dir))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(warnings, []string{"profile: English changed and PT did not"}) {
		t.Errorf("warnings: %q", warnings)
	}
	d = read(t, dir)
	if d.Experience[0].ID != "new-company" || d.Links[len(d.Links)-1].ID != "new-blog" {
		t.Errorf("ids: %q %q", d.Experience[0].ID, d.Links[len(d.Links)-1].ID)
	}
	if got := d.Skills[len(d.Skills)-1].Items["en"]; len(got) != 2 {
		t.Errorf("an empty line stayed: %q", got)
	}
	last := d.Skills[len(d.Skills)-1].ID
	d.Skills[0], d.Skills[len(d.Skills)-1] = d.Skills[len(d.Skills)-1], d.Skills[0]
	d.Links, d.Certifications, d.Education, d.Languages = d.Links[:len(d.Links)-1], d.Certifications[:len(d.Certifications)-1], nil, nil
	d.Experience = d.Experience[1:]
	if _, err := Save(dir, d, version(t, dir)); err != nil {
		t.Fatal(err)
	}
	d = read(t, dir)
	if d.Skills[0].ID != last || len(d.Education) != 0 || d.Experience[0].ID == "new-company" {
		t.Errorf("reorder or remove failed: %+v", d.Skills[0])
	}
}

// A rejected document does not touch the files.
func TestErrorWritesNothing(t *testing.T) {
	dir := folder(t)
	before := version(t, dir)
	for name, spoil := range map[string]func(*Document){
		"empty name":         func(d *Document) { d.Name = "" },
		"wrong date":         func(d *Document) { d.Experience[0].Start = "yesterday" },
		"line only in en":    func(d *Document) { d.Experience[0].Items["en"] = append(d.Experience[0].Items["en"], "Extra") },
		"out of order":       func(d *Document) { d.Experience[0], d.Experience[1] = d.Experience[1], d.Experience[0] },
		"phone in the text":  func(d *Document) { d.Profile = both("Call 912 345 678") },
		"link without https": func(d *Document) { d.Links[0].URL = "javascript:alert(1)" },
	} {
		d := read(t, dir)
		spoil(&d)
		if _, err := Save(dir, d, before); err == nil {
			t.Errorf("%s: written", name)
		}
		if version(t, dir) != before {
			t.Fatalf("%s: the files changed", name)
		}
	}
}

func TestOldVersionIsRefused(t *testing.T) {
	dir := folder(t)
	old, d := version(t, dir), read(t, dir)
	d.Name = "First"
	if _, err := Save(dir, d, old); err != nil {
		t.Fatal(err)
	}
	d.Name = "Second"
	if _, err := Save(dir, d, old); !errors.Is(err, ErrChanged) {
		t.Errorf("accepted an old version: %v", err)
	}
}

func TestServerOnlyServesItsScreen(t *testing.T) {
	dir := folder(t)
	s := newServer(dir, filepath.Join(t.TempDir(), "dist"), 8766)
	do := func(method, path, host, origin, token string, body []byte) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, bytes.NewReader(body))
		r.Host = host
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		r.Header.Set("X-Token", token)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w
	}
	const h = "127.0.0.1:8766"
	for name, w := range map[string]*httptest.ResponseRecorder{
		"other host":   do("GET", "/", "attacker.example:8766", "", "", nil),
		"other origin": do("GET", "/api/document", h, "https://attacker.example", s.token, nil),
		"no token":     do("GET", "/api/document", h, "", "", nil),
		"wrong token":  do("PUT", "/api/document", h, "", "x", []byte("{}")),
	} {
		if w.Code != http.StatusForbidden {
			t.Errorf("%s: %d", name, w.Code)
		}
	}
	if w := do("GET", "/", h, "", "", nil); w.Code != 200 || !strings.Contains(w.Body.String(), s.token) {
		t.Error("the screen came without the token")
	}
	w := do("GET", "/api/document", h, "http://"+h, s.token, nil)
	var p saveRequest
	if err := json.Unmarshal(w.Body.Bytes(), &p); err != nil || w.Code != 200 {
		t.Fatal(w.Code, err)
	}
	p.Document.Name = "From The Screen"
	body, _ := json.Marshal(p)
	if w := do("PUT", "/api/document", h, "http://"+h, s.token, body); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if read(t, dir).Name != "From The Screen" {
		t.Error("not written")
	}
	if w := do("PUT", "/api/document", h, "", s.token, body); w.Code != http.StatusConflict {
		t.Error("old version:", w.Code)
	}
	if w := do("PUT", "/api/document", h, "", s.token, bytes.Repeat([]byte("a"), limit+10)); w.Code != http.StatusBadRequest {
		t.Error("large body:", w.Code)
	}
	if w := do("POST", "/api/preview", h, "", s.token, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := do("GET", "/preview/", h, "", "", nil); w.Code != 200 || !strings.Contains(w.Body.String(), "From The Screen") {
		t.Error("the preview does not show what was saved:", w.Code)
	}
}

func TestMCP(t *testing.T) {
	dir := folder(t)
	request := func(name, args string) string {
		return `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"` + name + `","arguments":` + args + `}}`
	}
	input := strings.Join([]string{
		`{"jsonrpc":"2.0","id":0,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		request("read_resume", `{}`),
		request("save_block", `{"section":"experience","block":{"company":"From Claude","start":"2012","end":"2012","role":{"en":"R","pt":"R"},"items":{"en":["x"],"pt":["x"]}}}`),
		request("save_fields", `{"fields":{"title":{"pt":"Novo título"}}}`),
		request("move_block", `{"section":"skills","id":"does-not-exist","position":1}`),
		request("save_block", `{"section":"experience","block":{"compny":"wrong"}}`),
		request("remove_block", `{"section":"experience","id":"from-claude"}`),
	}, "\n")
	var output bytes.Buffer
	if err := MCP(dir, strings.NewReader(input), &output); err != nil {
		t.Fatal(err)
	}
	answers := strings.Split(strings.TrimSpace(output.String()), "\n")
	if len(answers) != 8 {
		t.Fatalf("%d answers:\n%s", len(answers), output.String())
	}
	if strings.Contains(answers[2], "000 000") {
		t.Error("the phone number went into the conversation")
	}
	for i, failed := range map[int]bool{3: false, 4: false, 5: true, 6: true, 7: false} {
		if strings.Contains(answers[i], `"isError":true`) != failed {
			t.Errorf("answer %d: %s", i, answers[i])
		}
	}
	d := read(t, dir)
	if d.Title["pt"] != "Novo título" || d.Title["en"] == "Novo título" || d.Phone.Number == "" {
		t.Errorf("fields: %+v", d.Title)
	}
}

// Saves at the same time with the same version: only one passes, and the content
// stays readable.
func TestSimultaneousSaves(t *testing.T) {
	dir := folder(t)
	for round := range 10 {
		v, d := version(t, dir), read(t, dir)
		results := make(chan error, 2)
		for _, name := range []string{"One", "Two"} {
			clone := d
			clone.Name = fmt.Sprintf("%s %d", name, round)
			go func() {
				_, err := Save(dir, clone, v)
				results <- err
			}()
		}
		a, b := <-results, <-results
		if (a == nil) == (b == nil) || !(errors.Is(a, ErrChanged) || errors.Is(b, ErrChanged)) {
			t.Fatalf("round %d: %v / %v", round, a, b)
		}
		read(t, dir)
	}
}

func TestUnknownLanguage(t *testing.T) {
	dir := folder(t)
	d := read(t, dir)
	d.Title = Text{"en": d.Title["en"], "pt": d.Title["pt"], "EN": "Lost"}
	if _, err := Save(dir, d, ""); err == nil {
		t.Error("accepted a language that does not exist")
	}
}
