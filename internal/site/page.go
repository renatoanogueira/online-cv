package site

import (
	"slices"
	"strconv"
	"strings"

	"github.com/renatoanogueira/online-cv/internal/content"
)

// page is only what the template shows. The phone only goes in encoded, and only
// with the switch on.
type page struct {
	Lang                                  string     // lang attribute of the page
	Root                                  string     // path to the site root: "" or "../"
	Switcher                              []language // empty with a single language
	Name, Title, Location, Email, Profile string
	Phone                                 string // encoded; empty: no button
	Labels                                content.Labels
	Links                                 []content.Link
	Skills                                []content.SkillText
	Experience                            []job
	Certifications                        []certification
	Education                             []course
	Languages                             []content.LanguageText
	Updated                               date
	Axis                                  []mark
	PDF                                   *pdfOptions // nil: no PDF, no button
	ContactForm                           bool
}

// languageNames says, for each language, the page's lang, its code and its name.
var languageNames = map[string]language{
	"en": {Lang: "en", Code: "EN", Name: "English"},
	"pt": {Lang: "pt-BR", Code: "PT", Name: "Português"},
	"es": {Lang: "es", Code: "ES", Name: "Español"},
}

// language is an item of the language switch.
type language struct {
	Lang, Code, Name, Href string
	Current                bool
}

// pathOf is the folder of a language's page: English sits at the root.
func pathOf(code string) string {
	if code == content.Codes[0] {
		return ""
	}
	return code + "/"
}

// switcher builds the links from one language to the others.
func switcher(base *content.Content, current, root string) []language {
	if len(base.Others) == 0 {
		return nil
	}
	var list []language
	for _, c := range base.Languages() {
		l := languageNames[c.Code]
		l.Current = c.Code == current
		l.Href = root + pathOf(c.Code)
		if l.Href == "" {
			l.Href = "./"
		}
		list = append(list, l)
	}
	return list
}

// date carries the shown text and the machine value of <time>.
type date struct{ Value, Text string }

type job struct {
	Role, Company, Location string
	Items, Technologies     []string
	Start, End              date // End.Value empty: current job
	Bar                     bar
}

type certification struct {
	Name, Issuer string
	Date         date
}

type course struct {
	Course, Institution string
	Start, End          date
}

// assemble joins facts and texts, in the order of common.yaml. The content
// arrives already validated.
func assemble(c *content.Content) page {
	common, texts := c.Common, c.Texts
	when := func(v string) date {
		if v == "" {
			return date{}
		}
		parts := strings.Split(v, "-")
		text := parts[0]
		if len(parts) > 1 {
			month, _ := strconv.Atoi(parts[1])
			text = texts.Labels.Months[month-1] + " " + text
		}
		if len(parts) > 2 {
			day, _ := strconv.Atoi(parts[2])
			text = strconv.Itoa(day) + " " + text
		}
		return date{Value: v, Text: text}
	}
	p := page{
		Lang: languageNames[c.Code].Lang,
		Name: common.Name, Title: texts.Title, Location: texts.Location, Email: common.Email,
		Profile: texts.Profile, Labels: texts.Labels, Links: common.Links,
		Updated: when(common.Updated),
	}
	for _, b := range common.Skills {
		p.Skills = append(p.Skills, texts.Skills[b.ID])
	}
	for _, e := range common.Experience {
		t := texts.Experience[e.ID]
		end := date{Text: texts.Labels.Current}
		if e.End != content.Current {
			end = when(e.End)
		}
		p.Experience = append(p.Experience, job{
			Role: t.Role, Company: e.Company, Location: t.Location, Items: t.Items, Technologies: e.Technologies,
			Start: when(e.Start), End: end,
		})
	}
	for _, x := range common.Certifications {
		p.Certifications = append(p.Certifications, certification{
			Name: texts.Certifications[x.ID].Name, Issuer: x.Issuer, Date: when(x.Date),
		})
	}
	for _, e := range common.Education {
		p.Education = append(p.Education, course{
			Course: texts.Education[e.ID].Course, Institution: e.Institution,
			Start: when(e.Start), End: when(e.End),
		})
	}
	for _, b := range common.Languages {
		p.Languages = append(p.Languages, texts.Languages[b.ID])
	}
	if common.Phone.Publish {
		p.Phone = encode(common.Phone.Number)
	}
	p.Axis = timeline(common, p.Experience)
	return p
}

// encode writes the number backwards with letters instead of digits, so it is
// not in the HTML as text; page.js undoes it on click. It is not a secret: it
// only gets in the way of simple harvesting.
func encode(number string) string {
	others := map[rune]rune{'+': 'p', ' ': '_', '(': 'x', ')': 'y', '-': 'z'}
	r := []rune(number)
	slices.Reverse(r)
	for i, c := range r {
		if c >= '0' && c <= '9' {
			r[i] = 'a' + c - '0'
		} else {
			r[i] = others[c]
		}
	}
	return string(r)
}
