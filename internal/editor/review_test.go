package editor

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/renatoanogueira/online-cv/internal/site"
)

func withKey(key string) func(*http.Request) {
	return func(r *http.Request) {
		r.Header.Set("Authorization", "Bearer "+key)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Accept", "application/json, text/event-stream")
	}
}

func newEnv(t *testing.T) Env {
	t.Helper()
	base := t.TempDir()
	e := Env{Dir: folder(t), History: filepath.Join(base, "history"), Queue: filepath.Join(base, "queue")}
	if err := os.Mkdir(e.Queue, 0o755); err != nil {
		t.Fatal(err)
	}
	return e
}

func callOK(t *testing.T, e Env, name, args string) string {
	t.Helper()
	text, err := call(e, name, json.RawMessage(args))
	if err != nil {
		t.Fatalf("%s %s: %v", name, args, err)
	}
	return text
}

func TestPhoneOnlyComesWhenPublished(t *testing.T) {
	e := newEnv(t)
	number := read(t, e.Dir).Phone.Number
	hidden := callOK(t, e, "read_resume", `{}`)
	if strings.Contains(hidden, number) || !strings.Contains(hidden, `"on_file": true`) {
		t.Error("hidden:", hidden)
	}
	if strings.Contains(callOK(t, e, "view_text", `{}`), number) {
		t.Error("the text brought the hidden number")
	}
	// partial send: turns it on without erasing the number
	callOK(t, e, "save_fields", `{"fields":{"phone":{"publish":true}}}`)
	if d := read(t, e.Dir).Phone; d.Number != number || !d.Publish {
		t.Fatalf("phone: %+v", d)
	}
	for _, name := range []string{"read_resume", "view_text"} {
		if !strings.Contains(callOK(t, e, name, `{}`), number) {
			t.Error(name, "without the published number")
		}
	}
	// null does not erase
	callOK(t, e, "save_fields", `{"fields":{"phone":null}}`)
	if read(t, e.Dir).Phone.Number != number {
		t.Error("null erased the number")
	}
}

func TestViewText(t *testing.T) {
	e := newEnv(t)
	d := read(t, e.Dir)
	text := callOK(t, e, "view_text", `{"language":"pt"}`)
	rest := text
	for _, piece := range []string{d.Name, d.Profile["pt"], d.Experience[0].Items["pt"][0], d.Experience[1].Company, d.Education[0].Institution} {
		_, after, ok := strings.Cut(rest, piece)
		if !ok {
			t.Fatalf("%q is missing or out of order in:\n%s", piece, text)
		}
		rest = after
	}
	if strings.Contains(text, "<") || strings.Contains(text, "&#") {
		t.Error("markup left:", text)
	}
	for _, args := range []string{`{"language":"fr"}`, `{"source":"other"}`, `{"source":"published"}`} {
		if _, err := call(e, "view_text", json.RawMessage(args)); err == nil {
			t.Error("accepted", args)
		}
	}
	if _, err := call(e, "view_pdf_text", json.RawMessage(`{}`)); err == nil || !strings.Contains(err.Error(), "not available yet") {
		t.Error("without publication:", err)
	}
}

func TestRegressionBetweenPublishedAndSaved(t *testing.T) {
	before := site.WithPDF
	site.WithPDF = false
	defer func() { site.WithPDF = before }()
	e := newEnv(t)
	v, _, err := Changes(e.Dir, e.Queue)
	if err != nil {
		t.Fatal(err)
	}
	if err := Publish(e.Dir, e.Queue, v, "claude"); err != nil {
		t.Fatal(err)
	}
	if err := HandleQueue(e.Queue, filepath.Join(t.TempDir(), "dist")); err != nil {
		t.Fatal(err)
	}
	callOK(t, e, "save_fields", `{"fields":{"profile":{"en":"New profile."}}}`)
	if strings.Contains(callOK(t, e, "view_text", `{"source":"published"}`), "New profile.") {
		t.Error("what is published changed without publishing")
	}
	if !strings.Contains(callOK(t, e, "view_text", `{"source":"saved"}`), "New profile.") {
		t.Error("what is saved does not show the change")
	}
}

// Each field a block accepts is in the schema of its section.
func TestBlockSchemaFollowsTheStructs(t *testing.T) {
	variants := blockSchema()["anyOf"].([]any)
	if len(variants) != len(sections) {
		t.Fatal("one variant per section:", len(variants))
	}
	for i, v := range variants {
		fields := v.(map[string]any)["properties"].(map[string]any)
		kind := sectionTypes[i]
		for j := range kind.NumField() {
			name, _, _ := strings.Cut(kind.Field(j).Tag.Get("json"), ",")
			if _, ok := fields[name]; !ok {
				t.Errorf("%s: %q is missing", sections[i], name)
			}
		}
	}
	link := variants[0].(map[string]any)["properties"].(map[string]any)["name"]
	if !reflect.DeepEqual(link, map[string]any{"type": "string"}) {
		t.Error("the link name is not translatable:", link)
	}
}

func TestInstructionsInBothMCP(t *testing.T) {
	var output strings.Builder
	if err := MCP(folder(t), strings.NewReader(`{"jsonrpc":"2.0","id":0,"method":"initialize","params":{}}`), &output); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "view_text") || strings.Contains(output.String(), "publish_status") {
		t.Error("local:", output.String())
	}
	s, c := remote(t)
	start := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}`
	_, body := do(t, s, "POST", "/mcp", start, withKey(c.Key))
	if !strings.Contains(body, "view_pdf_text") {
		t.Error("remote:", body)
	}
}

// view_changes only shows a number that is public: the old one by what is
// online, the new one by what is saved.
func TestChangesDoNotLeakThePhone(t *testing.T) {
	before := site.WithPDF
	site.WithPDF = false
	defer func() { site.WithPDF = before }()
	const old, fresh = "+000 111 111 111", "+000 222 222 222"
	for _, online := range []bool{false, true} {
		for _, saved := range []bool{false, true} {
			e := newEnv(t)
			save := func(number string, publish bool) {
				callOK(t, e, "save_fields", fmt.Sprintf(`{"fields":{"phone":{"number":%q,"publish":%t}}}`, number, publish))
			}
			save(old, online)
			v, _, err := Changes(e.Dir, e.Queue)
			if err != nil {
				t.Fatal(err)
			}
			if err := Publish(e.Dir, e.Queue, v, "claude"); err != nil {
				t.Fatal(err)
			}
			if err := HandleQueue(e.Queue, filepath.Join(t.TempDir(), "dist")); err != nil {
				t.Fatal(err)
			}
			save(fresh, saved)
			text := callOK(t, e, "view_changes", `{}`)
			if strings.Contains(text, old) != online || strings.Contains(text, fresh) != saved {
				t.Errorf("online %t, saved %t: %s", online, saved, text)
			}
		}
	}
}
