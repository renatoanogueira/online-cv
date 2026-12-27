package site

import (
	"bytes"
	"fmt"
	"html"
	"html/template"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/renatoanogueira/online-cv/internal/content"
	"github.com/renatoanogueira/online-cv/templates"
)

var (
	head = regexp.MustCompile(`(?s)<head>.*?</head>`)
	tag  = regexp.MustCompile(`<[^>]*>`)
)

// Text is the full résumé in one language as running text, from the same
// template as the PDF for applicant tracking systems. It needs no Chromium.
func Text(source, language string) (string, error) {
	base, err := content.Load(source)
	if err != nil {
		return "", err
	}
	t, err := template.New("ats.html").Funcs(pdfFuncs).ParseFS(templates.Files, "ats.html")
	if err != nil {
		return "", err
	}
	for _, c := range base.Languages() {
		if c.Code != language {
			continue
		}
		list, _, _ := cuts(c.Common)
		var out bytes.Buffer
		if err := t.Execute(&out, dataOf(c, list[0])); err != nil {
			return "", err
		}
		return noMarkup(out.String()), nil
	}
	return "", fmt.Errorf("there is no content in language %q", language)
}

// noMarkup only removes the template's tags: what came from the content is
// escaped.
func noMarkup(page string) string {
	s := head.ReplaceAllString(page, "")
	s = strings.ReplaceAll(s, "<li>", "- ")
	s = html.UnescapeString(tag.ReplaceAllString(s, ""))
	var lines []string
	for _, l := range strings.Split(s, "\n") {
		if l = strings.Join(strings.Fields(l), " "); l != "" {
			lines = append(lines, l)
		}
	}
	return strings.Join(lines, "\n")
}

// PDFTexts extracts the text of the full PDFs already built: language, then
// "visual" or "ats". Pages are separated by a line with their number.
func PDFTexts(source, target string) (map[string]map[string]string, error) {
	base, err := content.Load(source)
	if err != nil {
		return nil, err
	}
	texts := map[string]map[string]string{}
	for _, c := range base.Languages() {
		list, _, _ := cuts(c.Common)
		visual, ats := filesOf(c, list[0])
		texts[c.Code] = map[string]string{}
		for format, name := range map[string]string{"visual": visual, "ats": ats} {
			out, err := run("pdftotext", "-enc", "UTF-8", filepath.Join(target, name), "-")
			if err != nil {
				return nil, err
			}
			texts[c.Code][format] = withPages(string(out))
		}
	}
	return texts, nil
}

// withPages turns the form feed into a readable title.
func withPages(text string) string {
	var out strings.Builder
	for i, p := range strings.Split(strings.TrimRight(text, "\f\n"), "\f") {
		fmt.Fprintf(&out, "--- page %d ---\n%s\n", i+1, strings.TrimSpace(p))
	}
	return out.String()
}
