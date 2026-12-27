package privacy

import (
	"bytes"
	"errors"
	"fmt"
	"html"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"go.yaml.in/yaml/v4"
)

// Rule says what to look for in a folder.
type Rule struct {
	Terms []Term
	// Phones turns on the phone search; Declared is the one in common.yaml.
	Phones   bool
	Declared string
	// InContent accepts the declared number once, on the "number:" line of
	// common.yaml. It is never accepted in text outputs.
	InContent bool
	// InPDFs accepts the whole declared number inside a PDF: it is the
	// phone.publish switch turned on.
	InPDFs bool
	// PDF extracts the text and metadata of a PDF; without it, a PDF fails like
	// any binary.
	PDF func(path string) (string, error)
	// Skip is a folder, relative to the root, that is not walked.
	Skip string
}

var (
	candidate  = regexp.MustCompile(`\+?\d(?:[\p{Zs}\p{Pd}.()/·_]{0,4}\d)+`)
	numberLine = regexp.MustCompile(`^\s+number:`)
	groups     = regexp.MustCompile(`\d+`)
	year       = regexp.MustCompile(`^(19|20)\d\d$`)
	dayOrMonth = regexp.MustCompile(`^(0?[1-9]|[12]\d|3[01])$`)
)

// Check walks the folder, except .git, and gathers every finding. A file that is
// not UTF-8 text is an error: what cannot be read does not pass.
func Check(dir string, r Rule) error {
	var findings []error
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, walkErr error) error {
		if d != nil && d.IsDir() && d.Name() == ".git" {
			return fs.SkipDir
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return errors.New("could not walk the folder")
		}
		if d != nil && d.IsDir() && r.Skip != "" && rel == r.Skip {
			return fs.SkipDir
		}
		shown := path
		if rel != "." {
			// the name is published too; if it matches, it is not repeated
			inName := map[string]bool{}
			for _, v := range byLine(rel, false) {
				for _, a := range r.check(v) {
					if !inName[a.reason] {
						inName[a.reason] = true
						shown = "(name omitted)"
						findings = append(findings, fmt.Errorf("file or folder name: %s", a.reason))
					}
				}
			}
		}
		// system errors quote the path; here only what passed above goes out
		if walkErr != nil {
			return fmt.Errorf("%s: could not read", shown)
		}
		if d.IsDir() {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("%s: could not read", shown)
		}
		ext := filepath.Ext(path)
		fromPDF := false
		if ext == ".pdf" && r.PDF != nil {
			text, err := r.PDF(path)
			if err != nil {
				findings = append(findings, fmt.Errorf("%s: could not read the PDF", shown))
				return nil
			}
			data, ext, fromPDF = []byte(text), ".txt", true
		}
		if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
			// exempt only when binary: Finder litter and the program built at the
			// root, both outside git
			if d.Name() == ".DS_Store" || rel == "cv" || AcceptedBinary(data) {
				return nil
			}
			findings = append(findings, fmt.Errorf("%s: not UTF-8 text, the check cannot read it", shown))
			return nil
		}
		// only the common.yaml at the root may hold the declared number
		common := r.InContent && rel == "common.yaml"
		seen := map[finding]bool{}
		for _, v := range views(ext, string(data), common) {
			v.numberAllowed = fromPDF && r.InPDFs
			for _, a := range r.check(v) {
				if !seen[a] {
					seen[a] = true
					findings = append(findings, fmt.Errorf("%s: line %d: %s", shown, a.line, a.reason))
				}
			}
		}
		return nil
	})
	return errors.Join(append(findings, err)...)
}

// view is one reading of the file: the text as is, without markup, or a value
// already decoded from YAML.
type view struct {
	lines []string
	base  int // file line of the first line, minus 1
	// allowNumber accepts the declared number on a "number:" line.
	allowNumber bool
	// numberAllowed accepts the declared number anywhere in the PDF.
	numberAllowed bool
}

type finding struct {
	line   int
	reason string
}

var (
	percent = regexp.MustCompile(`(%[0-9A-Fa-f]{2})+`)
	markup  = regexp.MustCompile(`<[^<>]*>`)
)

// clean undoes entities and %xx and replaces invisible characters.
func clean(s, invisible string) string {
	// whole sequences: an accented letter takes more than one %xx
	s = percent.ReplaceAllStringFunc(html.UnescapeString(s), func(c string) string {
		if d, err := url.PathUnescape(c); err == nil {
			return d
		}
		return c
	})
	var b strings.Builder
	for _, r := range s {
		if unicode.Is(unicode.Cf, r) {
			b.WriteString(invisible)
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// byLine reads the text line by line. An invisible character may be inside a
// word or in place of a space, so both readings count.
func byLine(text string, allowNumber bool) []view {
	var list []view
	for _, invisible := range []string{"", " "} {
		lines := strings.Split(text, "\n")
		for i := range lines {
			lines[i] = clean(lines[i], invisible)
		}
		list = append(list, view{lines: lines, allowNumber: allowNumber})
	}
	return list
}

func views(ext, text string, common bool) []view {
	list := byLine(text, common)
	switch strings.ToLower(ext) {
	case ".html", ".htm", ".svg", ".xml", ".md":
		// markup may separate words or cut one in half
		for _, knot := range []string{" ", ""} {
			bare := markup.ReplaceAllStringFunc(text, func(m string) string {
				return knot + strings.Repeat("\n", strings.Count(m, "\n"))
			})
			list = append(list, byLine(bare, false)...)
		}
	case ".yaml", ".yml", ".json":
		// escapes and folded blocks only show after decoding; if the file is not
		// valid, only the text readings remain
		var documents []yaml.Node
		if yaml.Load([]byte(text), &documents, yaml.WithAllDocuments()) == nil {
			for i := range documents {
				list = values(&documents[i], "", common, list)
			}
		}
	}
	return list
}

// values gathers every scalar. The phone.number one in common.yaml is left out:
// it is checked by its line.
func values(n *yaml.Node, path string, skipNumber bool, list []view) []view {
	if n.Kind == yaml.ScalarNode {
		if !skipNumber || path != ".phone.number" {
			for _, invisible := range []string{"", " "} {
				list = append(list, view{lines: []string{clean(n.Value, invisible)}, base: n.Line - 1})
			}
		}
		return list
	}
	for i, child := range n.Content {
		sub := path
		if n.Kind == yaml.MappingNode && i%2 == 1 {
			sub = path + "." + n.Content[i-1].Value
		}
		list = values(child, sub, skipNumber, list)
	}
	return list
}

func (r Rule) check(v view) []finding {
	found := terms(v, r.Terms)
	if !r.Phones {
		return found
	}
	// A single text, with one space in place of each run of blanks, to catch a
	// number broken across indented lines. starts says where each line begins.
	var b strings.Builder
	starts := make([]int, len(v.lines))
	for i, l := range v.lines {
		if fields := strings.Fields(l); len(fields) > 0 {
			if b.Len() > 0 {
				b.WriteByte(' ')
			}
			starts[i] = b.Len()
			b.WriteString(strings.Join(fields, " "))
		} else {
			starts[i] = b.Len()
		}
	}
	text := b.String()
	used := false // the declared number already showed up in its place
	for _, pos := range candidate.FindAllStringIndex(text, -1) {
		c := text[pos[0]:pos[1]]
		reason := phone(c, r.Declared)
		if reason == "" {
			continue
		}
		if v.numberAllowed && digits(c) == digits(r.Declared) {
			continue
		}
		// the last line starting up to where the match starts
		n := sort.Search(len(starts), func(i int) bool { return starts[i] > pos[0] }) - 1
		if v.allowNumber && !used && numberLine.MatchString(v.lines[n]) && digits(c) == digits(r.Declared) {
			used = true
			continue
		}
		found = append(found, finding{v.base + n + 1, reason})
	}
	return found
}

// terms finds each term as a sequence of words, even across lines.
func terms(v view, list []Term) []finding {
	if len(list) == 0 {
		return nil
	}
	var text []string
	var where []int
	for i, l := range v.lines {
		for _, w := range words(l) {
			text = append(text, w)
			where = append(where, v.base+i+1)
		}
	}
	var found []finding
	for _, t := range list {
		for i := 0; i+len(t.words) <= len(text); i++ {
			if slices.Equal(text[i:i+len(t.words)], t.words) {
				found = append(found, finding{where[i], fmt.Sprintf("blocked term no. %d of the list", t.Number)})
			}
		}
	}
	return found
}

func digits(s string) string {
	return strings.Join(groups.FindAllString(s, -1), "")
}

// phone says why the match is a phone number, or returns empty.
func phone(match, declared string) string {
	d, target := digits(match), digits(declared)
	// the last 8 digits catch the number with or without the country code
	if len(target) >= 8 && strings.Contains(d, target[len(target)-8:]) {
		return "declared phone number out of place"
	}
	if len(d) < 9 || dates(match) {
		return ""
	}
	return "number that looks like a phone"
}

// dates says whether the match is only years, months and days, like
// "03/2015 - 05/2019".
func dates(match string) bool {
	hasYear := false
	for _, g := range groups.FindAllString(match, -1) {
		switch {
		case year.MatchString(g):
			hasYear = true
		case !dayOrMonth.MatchString(g):
			return false
		}
	}
	return hasYear
}
