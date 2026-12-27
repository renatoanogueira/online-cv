package content

import (
	"errors"
	"fmt"
	"maps"
	"net/url"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"time"
)

var (
	dateFormat  = regexp.MustCompile(`^\d{4}(-(0[1-9]|1[0-2]))?$`)
	phoneFormat = regexp.MustCompile(`^\+?[0-9 ()-]+$`)
	emailFormat = regexp.MustCompile(`^[^\s@?&%<>"]+@[^\s@?&%<>"]+$`)
)

type problems []error

func (p *problems) add(format string, args ...any) {
	*p = append(*p, fmt.Errorf(format, args...))
}

func (p *problems) required(where, value string) {
	if strings.TrimSpace(value) == "" {
		p.add("%s: required", where)
	}
}

func (p *problems) items(where string, items []string) {
	for i, item := range items {
		p.required(fmt.Sprintf("%s.items[%d]", where, i), item)
	}
}

// period checks the dates. If one side has only the year, only years compare.
func (p *problems) period(where, start, end string) {
	if !dateFormat.MatchString(start) {
		p.add("%s.start: use YYYY or YYYY-MM", where)
		return
	}
	if end == "" {
		return
	}
	if !dateFormat.MatchString(end) {
		p.add("%s.end: use YYYY or YYYY-MM", where)
		return
	}
	n := min(len(start), len(end))
	if end[:n] < start[:n] {
		p.add("%s: end is before start", where)
	}
}

// ids requires filled and unique ids within the section. It returns one per
// block, in file order, empty where the id is not valid, to keep positions.
func ids[T any](p *problems, section string, blocks []T, id func(T) string) []string {
	var list []string
	for i, b := range blocks {
		v := id(b)
		switch {
		case strings.TrimSpace(v) == "":
			p.add("common.%s[%d].id: required", section, i)
			v = ""
		case slices.Contains(list, v):
			p.add("common.%s: repeated id", block(section, i))
			v = ""
		}
		list = append(list, v)
	}
	return list
}

// link checks that every block has a text and that no text is left without a
// block. Blocks come in the order of common.yaml.
func link[T any](p *problems, language, section string, blocks []string, texts map[string]T, check func(where string, t T)) {
	for i, id := range blocks {
		if id == "" {
			continue
		}
		t, ok := texts[id]
		if !ok {
			p.add("%s.%s: missing the text of block common.%s", language, section, block(section, i))
			continue
		}
		check(language+"."+block(section, i), t)
	}
	leftover := 0
	for id := range maps.Keys(texts) {
		if !slices.Contains(blocks, id) {
			leftover++
		}
	}
	if leftover > 0 {
		p.add("%s.%s: %d text(s) without a block in common.yaml", language, section, leftover)
	}
}

// labels requires every label, by its YAML name.
func (p *problems) labels(language string, l Labels) {
	v := reflect.ValueOf(l)
	for i := range v.NumField() {
		name := v.Type().Field(i).Tag.Get("yaml")
		if v.Field(i).Kind() == reflect.String {
			p.required(language+".labels."+name, v.Field(i).String())
		}
	}
	if len(l.Months) != 12 {
		p.add("%s.labels.months: 12 are required, January to December", language)
	}
	for j, m := range l.Months {
		p.required(fmt.Sprintf("%s.labels.months[%d]", language, j), m)
	}
}

func validate(c *Content) error {
	var p problems
	common, texts := c.Common, c.Texts
	lang := c.Code // start of the messages

	p.required("common.name", common.Name)
	p.required("common.email", common.Email)
	if common.Email != "" && !emailFormat.MatchString(common.Email) {
		p.add("common.email: invalid address")
	}
	if _, err := time.Parse(time.DateOnly, common.Updated); err != nil {
		p.add("common.updated: use YYYY-MM-DD")
	}
	if n := common.Phone.Number; n != "" && (!phoneFormat.MatchString(n) || len(onlyDigits(n)) < 9) {
		p.add("common.phone.number: use at least 9 digits, with +, spaces, parentheses or hyphens")
	}
	if common.Phone.Publish {
		p.required("common.phone.number", common.Phone.Number)
	}
	if common.Fictitious && !strings.HasSuffix(common.Email, "@example.com") {
		p.add("common.fictitious: only allowed with an @example.com email; remove it from real content")
	}

	ids(&p, "links", common.Links, func(l Link) string { return l.ID })
	for i, l := range common.Links {
		where := "common." + block("links", i)
		p.required(where+".name", l.Name)
		if u, err := url.Parse(l.URL); err != nil || u.Scheme != "https" || u.Host == "" {
			p.add("%s.url: use an https address", where)
		}
	}

	p.required(lang+".title", texts.Title)
	p.required(lang+".location", texts.Location)
	p.required(lang+".profile", texts.Profile)
	p.labels(lang, texts.Labels)

	blockID := func(b Block) string { return b.ID }

	link(&p, lang, "skills", ids(&p, "skills", common.Skills, blockID), texts.Skills,
		func(where string, t SkillText) {
			p.required(where+".name", t.Name)
			if len(t.Items) == 0 {
				p.add("%s.items: required", where)
			}
			p.items(where, t.Items)
		})

	if len(common.Experience) == 0 {
		p.add("common.experience: at least one job is required")
	}
	for i, e := range common.Experience {
		where := "common." + block("experience", i)
		p.required(where+".company", e.Company)
		end := e.End
		switch end {
		case "":
			p.add("%s.end: required (a date or %q)", where, Current)
		case Current:
			end = ""
		}
		p.period(where, e.Start, end)
		for j, name := range e.Technologies {
			p.required(fmt.Sprintf("%s.technologies[%d]", where, j), name)
		}
	}
	link(&p, lang, "experience", ids(&p, "experience", common.Experience, func(e Job) string { return e.ID }), texts.Experience,
		func(where string, t JobText) {
			p.required(where+".role", t.Role)
			if len(t.Items) == 0 {
				p.add("%s.items: required", where)
			}
			p.items(where, t.Items)
		})

	for i, x := range common.Certifications {
		if x.Date != "" && !dateFormat.MatchString(x.Date) {
			p.add("common.%s.date: use YYYY or YYYY-MM", block("certifications", i))
		}
	}
	link(&p, lang, "certifications", ids(&p, "certifications", common.Certifications, func(x Certification) string { return x.ID }), texts.Certifications,
		func(where string, t CertificationText) { p.required(where+".name", t.Name) })

	for i, e := range common.Education {
		where := "common." + block("education", i)
		p.required(where+".institution", e.Institution)
		p.period(where, e.Start, e.End)
	}
	link(&p, lang, "education", ids(&p, "education", common.Education, func(e Education) string { return e.ID }), texts.Education,
		func(where string, t EducationText) { p.required(where+".course", t.Course) })

	link(&p, lang, "languages", ids(&p, "languages", common.Languages, blockID), texts.Languages,
		func(where string, t LanguageText) {
			p.required(where+".name", t.Name)
			p.required(where+".level", t.Level)
		})

	return errors.Join(p...)
}

func onlyDigits(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, s)
}
