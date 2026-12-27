// Package editor reads the content as a single document, with the three
// languages side by side, and writes it back to the YAML files. The screen
// (cv edit) and the MCP (cv mcp) use the same functions, so the same rules apply.
package editor

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strings"
	"syscall"
	"time"
	"unicode"

	"go.yaml.in/yaml/v4"

	"github.com/renatoanogueira/online-cv/internal/content"
	"github.com/renatoanogueira/online-cv/internal/site"
)

// Text is a translatable field: language -> value.
type Text map[string]string

// Lines is a translatable list: language -> items.
type Lines map[string][]string

// Document is the whole résumé, as the screen and the MCP see it.
type Document struct {
	Fictitious bool           `json:"fictitious,omitempty"`
	Updated    string         `json:"updated"`
	Name       string         `json:"name"`
	Email      string         `json:"email"`
	Phone      content.Phone  `json:"phone"`
	Links      []content.Link `json:"links"`
	Title      Text           `json:"title"`
	Location   Text           `json:"location"`
	Profile    Text           `json:"profile"`

	Skills         []Skill         `json:"skills"`
	Experience     []Job           `json:"experience"`
	Certifications []Certification `json:"certifications"`
	Education      []Education     `json:"education"`
	Languages      []Language      `json:"languages"`
}

type Skill struct {
	ID    string `json:"id"`
	Name  Text   `json:"name"`
	Items Lines  `json:"items"`
}

type Job struct {
	ID           string   `json:"id"`
	Company      string   `json:"company"`
	Start        string   `json:"start"`
	End          string   `json:"end"`
	Technologies []string `json:"technologies"`
	Role         Text     `json:"role"`
	Location     Text     `json:"location"`
	Items        Lines    `json:"items"`
}

type Certification struct {
	ID     string `json:"id"`
	Issuer string `json:"issuer"`
	Date   string `json:"date"`
	Name   Text   `json:"name"`
}

type Education struct {
	ID          string `json:"id"`
	Institution string `json:"institution"`
	Start       string `json:"start"`
	End         string `json:"end"`
	Course      Text   `json:"course"`
}

type Language struct {
	ID    string `json:"id"`
	Name  Text   `json:"name"`
	Level Text   `json:"level"`
}

// primary is the required language, the reference for translations.
var primary = content.Codes[0]

func codesOf(c *content.Content) []string {
	var l []string
	for _, i := range c.Languages() {
		l = append(l, i.Code)
	}
	return l
}

// Read returns the document and the languages that have a file.
func Read(dir string) (Document, []string, error) {
	c, err := content.Load(dir)
	if err != nil {
		return Document{}, nil, err
	}
	m := c.Common
	d := Document{
		Fictitious: m.Fictitious, Updated: m.Updated, Name: m.Name, Email: m.Email, Phone: m.Phone,
		Links: m.Links, Title: Text{}, Location: Text{}, Profile: Text{},
	}
	for _, b := range m.Skills {
		d.Skills = append(d.Skills, Skill{ID: b.ID, Name: Text{}, Items: Lines{}})
	}
	for _, e := range m.Experience {
		d.Experience = append(d.Experience, Job{
			ID: e.ID, Company: e.Company, Start: e.Start, End: e.End, Technologies: e.Technologies,
			Role: Text{}, Location: Text{}, Items: Lines{},
		})
	}
	for _, x := range m.Certifications {
		d.Certifications = append(d.Certifications, Certification{ID: x.ID, Issuer: x.Issuer, Date: x.Date, Name: Text{}})
	}
	for _, e := range m.Education {
		d.Education = append(d.Education, Education{ID: e.ID, Institution: e.Institution, Start: e.Start, End: e.End, Course: Text{}})
	}
	for _, b := range m.Languages {
		d.Languages = append(d.Languages, Language{ID: b.ID, Name: Text{}, Level: Text{}})
	}
	for _, l := range c.Languages() {
		code, t := l.Code, l.Texts
		d.Title[code], d.Location[code], d.Profile[code] = t.Title, t.Location, t.Profile
		for i := range d.Skills {
			x := &d.Skills[i]
			x.Name[code], x.Items[code] = t.Skills[x.ID].Name, t.Skills[x.ID].Items
		}
		for i := range d.Experience {
			x := &d.Experience[i]
			o := t.Experience[x.ID]
			x.Role[code], x.Location[code], x.Items[code] = o.Role, o.Location, o.Items
		}
		for i := range d.Certifications {
			x := &d.Certifications[i]
			x.Name[code] = t.Certifications[x.ID].Name
		}
		for i := range d.Education {
			x := &d.Education[i]
			x.Course[code] = t.Education[x.ID].Course
		}
		for i := range d.Languages {
			x := &d.Languages[i]
			x.Name[code], x.Level[code] = t.Languages[x.ID].Name, t.Languages[x.ID].Level
		}
	}
	return d, codesOf(c), nil
}

// Version identifies what is on disk: writing over an old reading is refused.
func Version(dir string) (string, error) {
	sum := sha256.New()
	for _, name := range append([]string{"common"}, content.Codes...) {
		data, err := os.ReadFile(filepath.Join(dir, name+".yaml"))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
		fmt.Fprintf(sum, "%s %d\n", name, len(data))
		sum.Write(data)
	}
	return hex.EncodeToString(sum.Sum(nil)), nil
}

// ErrChanged says the files changed after they were read.
var ErrChanged = errors.New("the content changed since it was opened (another save): reload before saving")

// newID gives new blocks an id and never changes the id of existing ones.
func newID(used map[string]bool, base string) string {
	plain := strings.NewReplacer("á", "a", "à", "a", "â", "a", "ã", "a", "é", "e", "ê", "e", "í", "i", "ó", "o", "ô", "o", "õ", "o", "ú", "u", "ü", "u", "ç", "c", "ñ", "n")
	parts := strings.FieldsFunc(plain.Replace(strings.ToLower(base)), func(r rune) bool {
		return r > unicode.MaxASCII || (!unicode.IsLetter(r) && !unicode.IsDigit(r))
	})
	id := strings.Join(parts[:min(3, len(parts))], "-")
	if id == "" {
		id = "block"
	}
	free := id
	for n := 2; used[free]; n++ {
		free = fmt.Sprintf("%s-%d", id, n)
	}
	used[free] = true
	return free
}

func fillIDs(d *Document) {
	fill := func(ids []*string, names []string) {
		used := map[string]bool{}
		for _, id := range ids {
			used[*id] = true
		}
		for i, id := range ids {
			if *id == "" {
				*id = newID(used, names[i])
			}
		}
	}
	var ids []*string
	var names []string
	add := func(id *string, name string) { ids, names = append(ids, id), append(names, name) }
	flush := func() { fill(ids, names); ids, names = nil, nil }
	for i := range d.Links {
		add(&d.Links[i].ID, d.Links[i].Name)
	}
	flush()
	for i := range d.Skills {
		add(&d.Skills[i].ID, d.Skills[i].Name[primary])
	}
	flush()
	for i := range d.Experience {
		add(&d.Experience[i].ID, d.Experience[i].Company)
	}
	flush()
	for i := range d.Certifications {
		add(&d.Certifications[i].ID, d.Certifications[i].Name[primary])
	}
	flush()
	for i := range d.Education {
		add(&d.Education[i].ID, d.Education[i].Course[primary])
	}
	flush()
	for i := range d.Languages {
		add(&d.Languages[i].ID, d.Languages[i].Name[primary])
	}
	flush()
}

// trimmed removes outer spaces and empty lines.
func trimmed(items []string) []string {
	var l []string
	for _, i := range items {
		if i = strings.TrimSpace(i); i != "" {
			l = append(l, i)
		}
	}
	return l
}

// inOrder requires the most recent job first: the shortened PDFs count on it.
func inOrder(list []Job) error {
	end := func(e Job) string {
		if e.End == content.Current {
			return "9999"
		}
		if len(e.End) >= 4 {
			return e.End[:4]
		}
		return e.End
	}
	for i := 1; i < len(list); i++ {
		if end(list[i]) > end(list[i-1]) {
			return fmt.Errorf("jobs out of order: %q ended after %q and must come first (most recent first)", list[i].Company, list[i-1].Company)
		}
	}
	return nil
}

// mapping builds a YAML map in the order of common.yaml.
func mapping[T any](ids []string, values []T) (*yaml.Node, error) {
	n := &yaml.Node{Kind: yaml.MappingNode}
	for i, id := range ids {
		var key, value yaml.Node
		key.SetString(id)
		data, err := yaml.Dump(values[i])
		if err != nil {
			return nil, err
		}
		if err := yaml.Load(data, &value); err != nil {
			return nil, err
		}
		if value.Kind == yaml.DocumentNode {
			value = *value.Content[0]
		}
		n.Content = append(n.Content, &key, &value)
	}
	return n, nil
}

type textsFile struct {
	Title          string     `yaml:"title"`
	Location       string     `yaml:"location"`
	Profile        string     `yaml:"profile"`
	Skills         *yaml.Node `yaml:"skills"`
	Experience     *yaml.Node `yaml:"experience"`
	Certifications *yaml.Node `yaml:"certifications"`
	Education      *yaml.Node `yaml:"education"`
	Languages      *yaml.Node `yaml:"languages"`
}

func commonOf(d Document) content.Common {
	c := content.Common{
		Fictitious: d.Fictitious, Updated: d.Updated, Name: d.Name, Email: d.Email, Phone: d.Phone, Links: d.Links,
	}
	for _, x := range d.Skills {
		c.Skills = append(c.Skills, content.Block{ID: x.ID})
	}
	for _, x := range d.Experience {
		c.Experience = append(c.Experience, content.Job{
			ID: x.ID, Company: x.Company, Start: x.Start, End: x.End, Technologies: trimmed(x.Technologies),
		})
	}
	for _, x := range d.Certifications {
		c.Certifications = append(c.Certifications, content.Certification{ID: x.ID, Issuer: x.Issuer, Date: x.Date})
	}
	for _, x := range d.Education {
		c.Education = append(c.Education, content.Education{ID: x.ID, Institution: x.Institution, Start: x.Start, End: x.End})
	}
	for _, x := range d.Languages {
		c.Languages = append(c.Languages, content.Block{ID: x.ID})
	}
	return c
}

func textsOf(d Document, code string) (textsFile, error) {
	a := textsFile{Title: d.Title[code], Location: d.Location[code], Profile: d.Profile[code]}
	var ids [5][]string
	var skills []content.SkillText
	var experience []content.JobText
	var certifications []content.CertificationText
	var education []content.EducationText
	var languages []content.LanguageText
	for _, x := range d.Skills {
		ids[0] = append(ids[0], x.ID)
		skills = append(skills, content.SkillText{Name: x.Name[code], Items: trimmed(x.Items[code])})
	}
	for _, x := range d.Experience {
		ids[1] = append(ids[1], x.ID)
		experience = append(experience, content.JobText{Role: x.Role[code], Location: x.Location[code], Items: trimmed(x.Items[code])})
	}
	for _, x := range d.Certifications {
		ids[2] = append(ids[2], x.ID)
		certifications = append(certifications, content.CertificationText{Name: x.Name[code]})
	}
	for _, x := range d.Education {
		ids[3] = append(ids[3], x.ID)
		education = append(education, content.EducationText{Course: x.Course[code]})
	}
	for _, x := range d.Languages {
		ids[4] = append(ids[4], x.ID)
		languages = append(languages, content.LanguageText{Name: x.Name[code], Level: x.Level[code]})
	}
	var e [5]error
	a.Skills, e[0] = mapping(ids[0], skills)
	a.Experience, e[1] = mapping(ids[1], experience)
	a.Certifications, e[2] = mapping(ids[2], certifications)
	a.Education, e[3] = mapping(ids[3], education)
	a.Languages, e[4] = mapping(ids[4], languages)
	return a, errors.Join(e[:]...)
}

var fileHeaders = map[string]string{
	"common.yaml": "# Facts that are not translated. Edited by cv edit or cv mcp.\n",
	"en.yaml":     "# Texts in English.\n",
	"pt.yaml":     "# Textos em português do Brasil.\n",
	"es.yaml":     "# Textos en español.\n",
}

// lock keeps the screen and the MCP, which are different processes, from writing
// at the same time. The lock is the folder itself: it does not depend on each
// process's environment or on how the path was written.
func lock(dir string) (func(), error) {
	f, err := os.Open(dir)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		f.Close()
		return nil, err
	}
	return func() { f.Close() }, nil // closing releases the lock
}

// checkCodes refuses text in a language that has no file: it would be silently
// discarded.
func checkCodes(d Document, codes []string) error {
	var find func(v reflect.Value) error
	find = func(v reflect.Value) error {
		switch v.Kind() {
		case reflect.Map:
			for _, k := range v.MapKeys() {
				if !slices.Contains(codes, k.String()) {
					return fmt.Errorf("unknown language %q: use %s", k.String(), strings.Join(codes, ", "))
				}
			}
		case reflect.Struct:
			for i := range v.NumField() {
				if err := find(v.Field(i)); err != nil {
					return err
				}
			}
		case reflect.Slice:
			for i := range v.Len() {
				if err := find(v.Index(i)); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return find(reflect.ValueOf(d))
}

// pending says what changed in English without changing in the other languages.
func pending(before, after Document, codes []string) []string {
	var list []string
	see := func(where string, a, b any) {
		va, vb := reflect.ValueOf(a), reflect.ValueOf(b)
		value := func(v reflect.Value, code string) any {
			x := v.MapIndex(reflect.ValueOf(code))
			if !x.IsValid() {
				return nil
			}
			return x.Interface()
		}
		if reflect.DeepEqual(value(va, primary), value(vb, primary)) {
			return
		}
		for _, code := range codes {
			if code != primary && reflect.DeepEqual(value(va, code), value(vb, code)) {
				list = append(list, fmt.Sprintf("%s: English changed and %s did not", where, strings.ToUpper(code)))
			}
		}
	}
	see("title", before.Title, after.Title)
	see("location", before.Location, after.Location)
	see("profile", before.Profile, after.Profile)
	jobs := map[string]Job{}
	for _, x := range before.Experience {
		jobs[x.ID] = x
	}
	for _, x := range after.Experience {
		if a, ok := jobs[x.ID]; ok {
			see(x.Company+" (role)", a.Role, x.Role)
			see(x.Company+" (items)", a.Items, x.Items)
			see(x.Company+" (location)", a.Location, x.Location)
		}
	}
	groups := map[string]Skill{}
	for _, x := range before.Skills {
		groups[x.ID] = x
	}
	for _, x := range after.Skills {
		if a, ok := groups[x.ID]; ok {
			see("skill group "+x.Name[primary], a.Name, x.Name)
			see("skill group "+x.Name[primary]+" (items)", a.Items, x.Items)
		}
	}
	certifications := map[string]Text{}
	for _, x := range before.Certifications {
		certifications[x.ID] = x.Name
	}
	for _, x := range after.Certifications {
		if a, ok := certifications[x.ID]; ok {
			see("certification "+x.Name[primary], a, x.Name)
		}
	}
	courses := map[string]Text{}
	for _, x := range before.Education {
		courses[x.ID] = x.Course
	}
	for _, x := range after.Education {
		if a, ok := courses[x.ID]; ok {
			see("education "+x.Course[primary], a, x.Course)
		}
	}
	spoken := map[string]Language{}
	for _, x := range before.Languages {
		spoken[x.ID] = x
	}
	for _, x := range after.Languages {
		if a, ok := spoken[x.ID]; ok {
			see("language "+x.Name[primary], a.Name, x.Name)
			see("level of "+x.Name[primary], a.Level, x.Level)
		}
	}
	sort.Strings(list)
	return slices.Compact(list)
}

// Save validates the document in a temporary folder, with the same rules as the
// build, and only then swaps the files. It returns the translations left behind.
// An empty version does not check for another write in between.
func Save(dir string, d Document, version string) ([]string, error) {
	return SaveWith(dir, d, version, Record{})
}

// SaveWith is Save that also keeps the previous version in the history.
func SaveWith(dir string, d Document, version string, record Record) ([]string, error) {
	unlock, err := lock(dir)
	if err != nil {
		return nil, err
	}
	defer unlock()
	if version != "" {
		current, err := Version(dir)
		if err != nil {
			return nil, err
		}
		if current != version {
			return nil, ErrChanged
		}
	}
	before, codes, err := Read(dir)
	if err != nil {
		return nil, err
	}
	if err := checkCodes(d, codes); err != nil {
		return nil, err
	}
	fillIDs(&d)
	d.Fictitious = before.Fictitious
	if err := inOrder(d.Experience); err != nil {
		return nil, err
	}
	// something changed and the date did not: it becomes today's
	same, err := equal(before, d, codes)
	if err != nil {
		return nil, err
	}
	if same && (d.Updated == before.Updated || d.Updated == "") {
		return nil, nil
	}
	if d.Updated == before.Updated || d.Updated == "" {
		d.Updated = time.Now().Format(time.DateOnly)
	}

	files, err := serialize(d, codes)
	if err != nil {
		return nil, err
	}
	tmp, err := os.MkdirTemp("", "cv-edit-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(tmp, name), data, 0o644); err != nil {
			return nil, err
		}
	}
	if err := site.Verify(tmp); err != nil {
		return nil, errors.New(strings.ReplaceAll(err.Error(), tmp, dir))
	}
	if err := record.keep(dir); err != nil {
		return nil, fmt.Errorf("could not keep the previous version, nothing was written: %w", err)
	}
	if err := replace(dir, files); err != nil {
		return nil, err
	}
	return pending(before, d, codes), nil
}

func serialize(d Document, codes []string) (map[string][]byte, error) {
	files := map[string][]byte{}
	write := func(name string, v any) error {
		data, err := yaml.Dump(v, yaml.WithIndent(2), yaml.WithLineWidth(-1))
		files[name] = append([]byte(fileHeaders[name]), data...)
		return err
	}
	if err := write("common.yaml", commonOf(d)); err != nil {
		return nil, err
	}
	for _, code := range codes {
		t, err := textsOf(d, code)
		if err != nil {
			return nil, err
		}
		if err := write(code+".yaml", t); err != nil {
			return nil, err
		}
	}
	return files, nil
}

// equal compares by what would be written, without the date.
func equal(a, b Document, codes []string) (bool, error) {
	a.Updated, b.Updated = "", ""
	x, err := serialize(a, codes)
	if err != nil {
		return false, err
	}
	y, err := serialize(b, codes)
	return reflect.DeepEqual(x, y), err
}

// replace swaps the files one by one and undoes everything if one fails.
func replace(dir string, files map[string][]byte) (err error) {
	old := map[string][]byte{}
	for name := range files {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return err
		}
		old[name] = data
	}
	write := func(name string, data []byte) error {
		fresh, err := os.CreateTemp(dir, "."+name+".*.new")
		if err != nil {
			return err
		}
		defer os.Remove(fresh.Name()) // nothing is left if something fails
		_, err = fresh.Write(data)
		if err := errors.Join(err, fresh.Chmod(0o644), fresh.Close()); err != nil {
			return err
		}
		return os.Rename(fresh.Name(), filepath.Join(dir, name))
	}
	var done []string
	for name, data := range files {
		if err := write(name, data); err != nil {
			for _, f := range done {
				err = errors.Join(err, write(f, old[f]))
			}
			return err
		}
		done = append(done, name)
	}
	return nil
}
