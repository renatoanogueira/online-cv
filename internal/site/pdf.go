package site

import (
	"context"
	"errors"
	"fmt"
	"html/template"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/renatoanogueira/online-cv/internal/content"
	"github.com/renatoanogueira/online-cv/templates"
)

// cut is a set of jobs that becomes a PDF. Empty Name: the full one.
type cut struct {
	Name string
	Jobs []int // positions in common.experience
}

// cuts returns the distinct sets and, for each visitor choice, its set:
// byYear[x-1] for the last x years and byJobs[n-1] for the last n jobs. The
// reference is the update date, never the clock. As dates may have only the
// year, the comparison is by year and inclusive.
func cuts(common content.Common) (list []cut, byYear, byJobs []int) {
	total := len(common.Experience)
	year := func(v string) int { a, _ := strconv.Atoi(v[:4]); return a }
	today := year(common.Updated)

	all := make([]int, total)
	first := today
	for i, e := range common.Experience {
		all[i] = i
		first = min(first, year(e.Start))
	}
	list = []cut{{Jobs: all}}
	index := func(jobs []int, name string) int {
		for i, r := range list {
			if slices.Equal(r.Jobs, jobs) {
				return i
			}
		}
		list = append(list, cut{Name: name, Jobs: jobs})
		return len(list) - 1
	}
	for n := 1; n <= total; n++ {
		byJobs = append(byJobs, index(all[:n:n], fmt.Sprintf("last-%d-jobs", n)))
	}
	for x := 1; x <= max(1, today-first); x++ {
		var inside []int
		for i, e := range common.Experience {
			if e.End == content.Current || year(e.End) >= today-x {
				inside = append(inside, i)
			}
		}
		if len(inside) == 0 {
			inside = []int{0} // never a résumé without a job
		}
		byYear = append(byYear, index(inside, fmt.Sprintf("last-%d-years", x)))
	}
	return list, byYear, byJobs
}

// baseName is how PDF names start: cv-first-last-en.
func baseName(name, language string) string {
	plain := strings.NewReplacer("á", "a", "à", "a", "â", "a", "ã", "a", "é", "e", "ê", "e", "í", "i", "ó", "o", "ô", "o", "õ", "o", "ú", "u", "ü", "u", "ç", "c")
	parts := strings.FieldsFunc(plain.Replace(strings.ToLower(name)), func(r rune) bool { return r > unicode.MaxASCII || !unicode.IsLetter(r) })
	return "cv-" + strings.Join(append(parts, language), "-")
}

func filesOf(c *content.Content, r cut) (visual, ats string) {
	name := baseName(c.Common.Name, c.Code)
	if r.Name != "" {
		// cuts names them in English; the words come out in the language
		l := c.Texts.Labels
		name += "-" + strings.NewReplacer("last", l.FileLast, "years", l.FileYears,
			"jobs", l.FileJobs).Replace(r.Name)
	}
	return name + ".pdf", name + "-ats.pdf"
}

// pdfOptions feeds the button: the full PDF and, for each choice, the file.
type pdfOptions struct {
	Full                   string
	Years, Jobs            string // names without .pdf, comma separated
	MaxYears, InitialYears int
	MaxJobs                int
}

func pdfButton(c *content.Content) *pdfOptions {
	list, byYear, byJobs := cuts(c.Common)
	names := func(indices []int) string {
		var n []string
		for _, i := range indices {
			visual, _ := filesOf(c, list[i])
			n = append(n, strings.TrimSuffix(visual, ".pdf"))
		}
		return strings.Join(n, ",")
	}
	full, _ := filesOf(c, list[0])
	return &pdfOptions{
		Full: full, Years: names(byYear), Jobs: names(byJobs),
		MaxYears: len(byYear), InitialYears: min(10, len(byYear)), MaxJobs: len(byJobs),
	}
}

// dataOf is the page with only the jobs of the cut. In the PDF the phone is
// written out if the switch is on; on the page it stays hidden.
func dataOf(c *content.Content, r cut) page {
	p := assemble(c)
	p.Phone = ""
	if c.Common.Phone.Publish {
		p.Phone = c.Common.Phone.Number
	}
	var inside []job
	for _, i := range r.Jobs {
		inside = append(inside, p.Experience[i])
	}
	p.Experience = inside
	return p
}

var pdfFuncs = template.FuncMap{
	"join":     func(items []string) string { return strings.Join(items, ", ") },
	"noScheme": func(u string) string { return strings.TrimPrefix(u, "https://") },
}

// pdfTemplates are the two formats, in the order of filesOf.
var pdfTemplates = []string{"print", "ats"}

// buildPDFs prints every cut in both formats. The print HTML stays in a
// temporary folder, outside the site.
func buildPDFs(dir string, base *content.Content) error {
	work, err := os.MkdirTemp("", "cv-pdf-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	if err := os.Mkdir(filepath.Join(work, "fonts"), 0o755); err != nil {
		return err
	}
	needed := []string{"print.css", "ats.css", "fonts/Archivo.woff2", "fonts/IBMPlexMono-Regular.woff2"}
	for _, name := range needed {
		data, err := templates.Files.ReadFile(name)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(work, name), data, 0o644); err != nil {
			return err
		}
	}
	list, _, _ := cuts(base.Common)
	for m, model := range pdfTemplates {
		t, err := template.New(model+".html").Funcs(pdfFuncs).ParseFS(templates.Files, model+".html")
		if err != nil {
			return err
		}
		for _, c := range base.Languages() {
			for _, r := range list {
				var html strings.Builder
				if err := t.Execute(&html, dataOf(c, r)); err != nil {
					return err
				}
				source := filepath.Join(work, model+".html")
				if err := os.WriteFile(source, []byte(html.String()), 0o644); err != nil {
					return err
				}
				visual, ats := filesOf(c, r)
				name := []string{visual, ats}[m]
				if err := printPDF(source, filepath.Join(dir, name), work); err != nil {
					return fmt.Errorf("%s: %w", name, err)
				}
			}
		}
	}
	return nil
}

// run runs a program with a time limit and returns its output.
func run(name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	// minimal environment: the terms list (CV_TERMS) is not passed on
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME"), "LANG=C.UTF-8"}
	cmd.WaitDelay = 5 * time.Second
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Base(name), err)
	}
	return out, nil
}

// printPDF turns a local HTML into PDF with Chromium. Without its sandbox: the
// container runs with no network and no capabilities, and the page is ours.
func printPDF(html, pdf, work string) error {
	chromium := os.Getenv("CV_CHROMIUM")
	if chromium == "" {
		chromium = "chromium"
	}
	_, err := run(chromium, "--headless=new", "--no-sandbox", "--disable-gpu", "--disable-dev-shm-usage",
		"--user-data-dir="+filepath.Join(work, "profile"), "--no-pdf-header-footer",
		"--print-to-pdf="+pdf, "file://"+html)
	if err != nil {
		return fmt.Errorf("no PDF (build in the container or use --no-pdf): %w", err)
	}
	info, err := os.Stat(pdf)
	if err != nil || info.Size() == 0 {
		return errors.New("the PDF was not written by Chromium")
	}
	return nil
}

// pdfText joins the text, the written metadata and the links. Creation dates
// are left out: their digits would look like a phone.
func pdfText(path string) (string, error) {
	text, err := run("pdftotext", "-enc", "UTF-8", "-nopgbrk", path, "-")
	if err != nil {
		return "", err
	}
	if len(strings.TrimSpace(string(text))) == 0 {
		return "", errors.New("PDF with no text")
	}
	info, err := run("pdfinfo", "-enc", "UTF-8", path)
	if err != nil {
		return "", err
	}
	all := []string{string(text)}
	for _, line := range strings.Split(string(info), "\n") {
		field, value, _ := strings.Cut(line, ":")
		if slices.Contains([]string{"Title", "Subject", "Keywords", "Author", "Creator", "Producer"}, field) {
			all = append(all, strings.TrimSpace(value))
		}
	}
	for _, option := range []string{"-meta", "-url"} {
		out, err := run("pdfinfo", "-enc", "UTF-8", option, path)
		if err != nil {
			return "", err
		}
		all = append(all, string(out))
	}
	return strings.Join(all, "\n"), nil
}

// noSpaces compares PDF text, where line breaks are free. Hyphens go too:
// pdftotext joins a word broken at one ("Hyper-V" becomes "HyperV").
func noSpaces(s string) string {
	return strings.ReplaceAll(strings.Join(strings.Fields(s), ""), "-", "")
}

// fragments are the texts the PDF of a cut must bring, in order.
func fragments(p page) []string {
	t := []string{p.Name, p.Title, p.Location, p.Phone, p.Email}
	for _, l := range p.Links {
		t = append(t, strings.TrimPrefix(l.URL, "https://"))
	}
	t = append(t, p.Labels.Profile, p.Profile, p.Labels.Experience)
	for _, e := range p.Experience {
		t = append(t, e.Role, e.Start.Text)
		if e.Start.Value != e.End.Value {
			t = append(t, e.End.Text)
		}
		t = append(t, e.Company, e.Location)
		t = append(t, e.Items...)
		t = append(t, e.Technologies...)
	}
	for _, c := range p.Skills {
		t = append(t, c.Name)
		t = append(t, c.Items...)
	}
	for _, c := range p.Certifications {
		t = append(t, c.Name, c.Issuer, c.Date.Text)
	}
	for _, e := range p.Education {
		t = append(t, e.Course, e.Institution, e.Start.Text, e.End.Text)
	}
	for _, l := range p.Languages {
		t = append(t, l.Name, l.Level)
	}
	return append(t, p.Updated.Text)
}

// inOrder says which is the first fragment missing or out of order.
func inOrder(text string, list []string) (int, bool) {
	rest := noSpaces(text)
	for i, t := range list {
		target := noSpaces(t)
		pos := strings.Index(rest, target)
		if pos < 0 {
			return i, false
		}
		rest = rest[pos+len(target):]
	}
	return 0, true
}

// checkPDFs requires every PDF, with the content of the cut in order and without
// the items of the jobs left out.
func checkPDFs(dir string, base *content.Content) error {
	var errs []error
	for _, c := range base.Languages() {
		errs = append(errs, checkPDFsOf(dir, c))
	}
	return errors.Join(errs...)
}

func checkPDFsOf(dir string, c *content.Content) error {
	list, _, _ := cuts(c.Common)
	all := assemble(c).Experience
	var errs []error
	for _, r := range list {
		data := dataOf(c, r)
		visual, ats := filesOf(c, r)
		for _, name := range []string{visual, ats} {
			text, err := pdfText(filepath.Join(dir, name))
			if err != nil {
				errs = append(errs, fmt.Errorf("%s: %w", name, err))
				continue
			}
			if i, ok := inOrder(text, fragments(data)); !ok {
				errs = append(errs, fmt.Errorf("%s: fragment no. %d is missing or out of order", name, i+1))
			}
			joined := noSpaces(text)
			for i, e := range all {
				if !slices.Contains(r.Jobs, i) && len(e.Items) > 0 && strings.Contains(joined, noSpaces(e.Items[0])) {
					errs = append(errs, fmt.Errorf("%s: brings a job outside the cut", name))
				}
			}
		}
	}
	return errors.Join(errs...)
}
