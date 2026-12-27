package editor

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"github.com/renatoanogueira/online-cv/internal/content"
	"github.com/renatoanogueira/online-cv/internal/site"
)

// What the MCP tells whoever reviews the résumé only through it.

// instructions goes in initialize; with no queue (local MCP) there is no publishing.
func instructions(env Env) string {
	text := "A résumé in up to three languages (en, pt, es). To review: read_resume brings the data by field, and view_text, the résumé as a recruiter reads it. " +
		"When changing it, keep all languages saying the same. Do not invent facts, numbers or dates: ask the owner for what is missing. " +
		"Change only what they asked. After saving, check with view_text."
	if env.Queue == "" {
		return text
	}
	return text + " Saving does not publish. Order: save, view_text, view_changes, show the owner and wait for the OK, publish, " +
		"publish_status until \"online\", then check with view_pdf_text. To find regressions, compare view_text with source published and saved."
}

type phoneRead struct {
	Number  string `json:"number,omitempty"`
	Publish bool   `json:"publish"`
	OnFile  bool   `json:"on_file"`
}

// forReading shows the number only when it is already public. It never puts a
// text in place of the number: the reader could save it back.
func forReading(d Document) any {
	p := phoneRead{Publish: d.Phone.Publish, OnFile: d.Phone.Number != ""}
	if p.Publish {
		p.Number = d.Phone.Number
	}
	// the outer field, less deep, wins over the one in Document
	return struct {
		Document
		Phone phoneRead `json:"phone"`
	}{d, p}
}

// hidePhone lets through only a number that is public: the old one by what is
// online, the new one by what is saved.
func hidePhone(env Env, list []Change) error {
	saved, _, err := Read(env.Dir)
	if err != nil {
		return err
	}
	published := filepath.Join(env.Queue, "published")
	var online Document
	if _, err := os.Stat(published); err == nil {
		if online, _, err = Read(published); err != nil {
			return err
		}
	}
	for i := range list {
		if !strings.HasPrefix(list[i].Where, "phone / number") {
			continue
		}
		if !online.Phone.Publish && list[i].Before != "" {
			list[i].Before = "(hidden)"
		}
		if !saved.Phone.Publish {
			list[i].After = "(changed)"
		}
	}
	return nil
}

func languageAsked(code string) (string, error) {
	if code == "" {
		return primary, nil
	}
	if !slices.Contains(content.Codes, code) {
		return "", fmt.Errorf("unknown language %q: use %s", code, strings.Join(content.Codes, ", "))
	}
	return code, nil
}

func viewText(env Env, a arguments) (string, error) {
	language, err := languageAsked(a.Language)
	if err != nil {
		return "", err
	}
	dir := env.Dir
	switch {
	case a.Source == "" || a.Source == "saved":
	case a.Source == "published" && env.Queue != "":
		dir = filepath.Join(env.Queue, "published")
		if _, err := os.Stat(dir); errors.Is(err, fs.ErrNotExist) {
			return "", errors.New("there is no recorded publication yet")
		}
	default:
		return "", fmt.Errorf("unknown source %q", a.Source)
	}
	return site.Text(dir, language)
}

// pdfTexts is what the generator leaves in the queue, which is not public.
type pdfTexts struct {
	Version string                       `json:"version"`
	Texts   map[string]map[string]string `json:"texts"` // language -> format
}

const textsName = "texts.json"

func viewPDFText(queue string, a arguments) (string, error) {
	language, err := languageAsked(a.Language)
	if err != nil {
		return "", err
	}
	format := a.Format
	if format == "" {
		format = "ats"
	}
	if format != "ats" && format != "visual" {
		return "", fmt.Errorf("format %q: use ats or visual", format)
	}
	noText := errors.New("the PDF text is not available yet: it is kept on each publication")
	data, err := os.ReadFile(filepath.Join(queue, textsName))
	if errors.Is(err, fs.ErrNotExist) {
		return "", noText
	} else if err != nil {
		return "", err
	}
	var t pdfTexts
	if err := json.Unmarshal(data, &t); err != nil {
		return "", err
	}
	text, ok := t.Texts[language][format]
	if !ok {
		return "", noText
	}
	return fmt.Sprintf("published version: %s\n\n%s", t.Version, text), nil
}

// keepTexts swaps the PDF text for that of the publication just made. The old
// one goes first: better no text than that of another version.
func keepTexts(queue, version, source, target string) error {
	final := filepath.Join(queue, textsName)
	if err := os.Remove(final); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if !site.WithPDF {
		return nil
	}
	texts, err := site.PDFTexts(source, target)
	if err != nil {
		return err
	}
	data, err := json.Marshal(pdfTexts{Version: version, Texts: texts})
	if err != nil {
		return err
	}
	tmp := filepath.Join(queue, ".new-texts")
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, final)
}

// The schemas come from the structs themselves, so they do not fall behind.

var hints = map[string]string{
	"id":           "empty or absent creates a new block",
	"start":        "YYYY or YYYY-MM",
	"end":          "YYYY or YYYY-MM; required for a job, which accepts \"current\"; optional in education",
	"date":         "YYYY or YYYY-MM; optional",
	"issuer":       "optional",
	"url":          "https address",
	"technologies": "not translated; optional",
	"items":        "at least one; the same number of items in every language, so add them in all at once",
	"location":     "optional",
	"level":        "A1 to C2, or Native (Nativo in pt and es)",
	"updated":      "YYYY-MM-DD; if not sent, becomes today when something changes",
}

func perLanguage(value map[string]any) map[string]any {
	fields := map[string]any{}
	for _, c := range content.Codes {
		fields[c] = value
	}
	return map[string]any{"type": "object", "properties": fields, "additionalProperties": false}
}

func schema(t reflect.Type) map[string]any {
	text := map[string]any{"type": "string"}
	list := map[string]any{"type": "array", "items": text}
	switch {
	case t == reflect.TypeFor[Text]():
		return perLanguage(text)
	case t == reflect.TypeFor[Lines]():
		return perLanguage(list)
	case t.Kind() == reflect.Slice:
		return map[string]any{"type": "array", "items": text}
	case t.Kind() == reflect.Bool:
		return map[string]any{"type": "boolean"}
	case t.Kind() == reflect.Struct:
		fields := map[string]any{}
		for i := range t.NumField() {
			name, _, _ := strings.Cut(t.Field(i).Tag.Get("json"), ",")
			c := schema(t.Field(i).Type)
			if d := hints[name]; d != "" {
				c["description"] = d
			}
			fields[name] = c
		}
		return map[string]any{"type": "object", "properties": fields, "additionalProperties": false}
	default:
		return map[string]any{"type": "string"}
	}
}

// sectionTypes follows the order of sections.
var sectionTypes = []reflect.Type{
	reflect.TypeFor[content.Link](), reflect.TypeFor[Skill](), reflect.TypeFor[Job](),
	reflect.TypeFor[Certification](), reflect.TypeFor[Education](), reflect.TypeFor[Language](),
}

// blockSchema gives one shape per section. No field is required in the schema
// because the change is partial.
func blockSchema() map[string]any {
	var variants []any
	for i, t := range sectionTypes {
		v := schema(t)
		v["title"] = sections[i]
		variants = append(variants, v)
	}
	return map[string]any{"type": "object", "description": "The fields of the block, according to the section.", "anyOf": variants}
}

func fieldsSchema() map[string]any {
	text := func(name string) map[string]any {
		c := map[string]any{"type": "string"}
		if d := hints[name]; d != "" {
			c["description"] = d
		}
		return c
	}
	translatable := perLanguage(map[string]any{"type": "string"})
	phone := schema(reflect.TypeFor[content.Phone]())
	phone["description"] = "publish decides whether the number shows on the page and in the PDFs: change it only when the owner asks"
	return map[string]any{"type": "object", "additionalProperties": false, "properties": map[string]any{
		"name": text("name"), "email": text("email"), "updated": text("updated"),
		"title": translatable, "location": translatable, "profile": translatable, "phone": phone,
	}}
}
