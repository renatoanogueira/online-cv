// Package site builds and validates the publishable folder.
package site

import (
	"bytes"
	"errors"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/renatoanogueira/online-cv/internal/content"
	"github.com/renatoanogueira/online-cv/internal/privacy"
	"github.com/renatoanogueira/online-cv/templates"
)

// Warnings receives what does not stop the build.
var Warnings io.Writer = os.Stderr

// WithPDF turns on building and checking the PDFs, which need Chromium and
// poppler (the container image has both). Off, the button does not show.
var WithPDF = true

// ContactForm puts the "request an update" button and dialog on the page. It
// only makes sense behind the server with a chat bot configured; a static host
// has nothing to receive the form.
var ContactForm = false

// expected are the copied files every build must have, besides the pages.
var expected = []string{"style.css", "page.js",
	"fonts/IBMPlexMono-Regular.woff2", "fonts/IBMPlexMono-SemiBold.woff2",
	"fonts/Archivo.woff2", "fonts/OFL-Archivo.txt", "fonts/OFL-IBM-Plex.txt"}

// Build reads the content in source, assembles the site in a temporary folder
// next to target and only swaps at the end: if anything fails before the swap,
// the previous target stays as it was. The privacy check runs before the swap.
func Build(source, target string) error {
	return build(source, target, WithPDF)
}

func build(source, target string, withPDF bool) error {
	c, terms, err := load(source)
	if err != nil {
		return err
	}
	if err := checkContent(source, c, terms); err != nil {
		return err
	}
	if info, err := os.Lstat(target); err == nil && !info.IsDir() {
		return fmt.Errorf("%s exists and is not a folder", target)
	} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}

	parent := filepath.Dir(target)
	fresh, err := os.MkdirTemp(parent, ".dist-new-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(fresh)
	if err := os.Chmod(fresh, 0o755); err != nil {
		return err
	}

	if err := write(fresh, c, withPDF); err != nil {
		return err
	}
	if withPDF {
		if err := buildPDFs(fresh, c); err != nil {
			return err
		}
		if err := checkPDFs(fresh, c); err != nil {
			return fmt.Errorf("PDF rejected, %s did not change:\n%w", target, err)
		}
	}
	if err := checkOutputs(fresh, c, terms); err != nil {
		return fmt.Errorf("output blocked, %s did not change:\n%s", target, strings.ReplaceAll(err.Error(), fresh, target))
	}
	return swap(fresh, target)
}

func write(dir string, c *content.Content, withPDF bool) error {
	model, err := template.ParseFS(templates.Files, "index.html")
	if err != nil {
		return err
	}
	if err := os.Mkdir(filepath.Join(dir, "fonts"), 0o755); err != nil {
		return err
	}
	// what is not a page is copied as is
	for _, name := range expected {
		data, err := templates.Files.ReadFile(name)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			return err
		}
	}
	for _, l := range c.Languages() {
		data := assemble(l)
		if pathOf(l.Code) != "" {
			data.Root = "../"
		}
		data.Switcher = switcher(c, l.Code, data.Root)
		data.ContactForm = ContactForm
		if withPDF {
			data.PDF = pdfButton(l)
		}
		var out bytes.Buffer
		if err := model.Execute(&out, data); err != nil {
			return err
		}
		target := filepath.Join(dir, pathOf(l.Code))
		if err := os.MkdirAll(target, 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(target, "index.html"), out.Bytes(), 0o644); err != nil {
			return err
		}
	}
	return nil
}

// pages are the index.html files the build must produce.
func pages(c *content.Content) []string {
	var list []string
	for _, l := range c.Languages() {
		list = append(list, pathOf(l.Code)+"index.html")
	}
	return list
}

// swap puts fresh in place of target, restoring the previous one on failure.
func swap(fresh, target string) error {
	backup := fresh + ".old"
	existed := true
	if err := os.Rename(target, backup); errors.Is(err, fs.ErrNotExist) {
		existed = false
	} else if err != nil {
		return err
	}
	if err := os.Rename(fresh, target); err != nil {
		if existed {
			return errors.Join(err, os.Rename(backup, target))
		}
		return err
	}
	return os.RemoveAll(backup)
}

// Validate checks the content in source and the built folder.
func Validate(source, target string) error {
	c, terms, err := load(source)
	if err != nil {
		return err
	}
	errs := errors.Join(checkContent(source, c, terms), checkOutputs(target, c, terms))
	if WithPDF {
		errs = errors.Join(errs, checkPDFs(target, c))
	}
	return errs
}

// Privacy looks for the blocked terms in every file of the folder.
func Privacy(source, dir string) error {
	_, terms, err := load(source)
	if err != nil {
		return err
	}
	// dist is output: validate is the one that checks it
	return privacy.Check(dir, privacy.Rule{Terms: terms, Skip: "dist"})
}

// load reads the content and the terms list. The list may only be missing when
// the content is fictitious.
func load(source string) (*content.Content, []privacy.Term, error) {
	c, err := content.Load(source)
	if err != nil {
		return nil, nil, err
	}
	terms, err := privacy.LoadTerms()
	if err != nil {
		return nil, nil, err
	}
	if len(terms) == 0 {
		if !c.Common.Fictitious {
			return nil, nil, errors.New("missing the blocked-terms list: set CV_TERMS (content) or CV_TERMS_FILE (path), or create ~/.config/online-cv/blocked-terms.txt")
		}
		fmt.Fprintln(Warnings, "warning: no blocked-terms list (accepted only because the content is fictitious)")
	}
	return c, terms, nil
}

func checkContent(source string, c *content.Content, terms []privacy.Term) error {
	return privacy.Check(source, privacy.Rule{
		Terms: terms, Phones: true, Declared: c.Common.Phone.Number, InContent: true,
	})
}

// readable are the outputs the check knows how to read as text.
var readable = []string{".html", ".json", ".md", ".txt", ".css", ".js", ".svg", ".xml", ".pdf", ""}

func checkOutputs(dir string, c *content.Content, terms []privacy.Term) error {
	if err := checkFiles(dir, pages(c)); err != nil {
		return err
	}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if filepath.Ext(path) == ".woff2" {
			data, err := os.ReadFile(path)
			if err != nil || !privacy.AcceptedBinary(data) {
				return fmt.Errorf("%s: font that is not on the accepted list", path)
			}
			return nil
		}
		if ext := filepath.Ext(path); !slices.Contains(readable, ext) || (ext == "" && d.Name() != "_headers") {
			return fmt.Errorf("%s: the privacy check cannot read this kind of file", path)
		}
		return nil
	})
	if err != nil {
		return err
	}
	return errors.Join(privacy.Check(dir, privacy.Rule{
		Terms: terms, Phones: true, Declared: c.Common.Phone.Number, PDF: pdfText,
		InPDFs: c.Common.Phone.Publish,
	}), checkButton(dir, pages(c), c.Common.Phone))
}

// checkButton is the phone exception: the encoded number may only appear once
// per page, on the button, and only with the switch on.
func checkButton(dir string, pages []string, p content.Phone) error {
	if p.Number == "" {
		return nil
	}
	code := encode(p.Number)
	return filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		accepted := 0
		if rel, err := filepath.Rel(dir, path); err == nil && p.Publish && slices.Contains(pages, filepath.ToSlash(rel)) {
			accepted = bytes.Count(data, []byte(`data-t="`+template.HTMLEscapeString(code)+`"`))
			accepted = min(accepted, 1)
		}
		written := bytes.Count(data, []byte(code)) + bytes.Count(data, []byte(template.HTMLEscapeString(code)))
		if template.HTMLEscapeString(code) == code {
			written /= 2
		}
		if written > accepted {
			return fmt.Errorf("%s: encoded phone outside the button", path)
		}
		return nil
	})
}

// checkFiles requires every expected file, not empty.
func checkFiles(dir string, pages []string) error {
	var errs []error
	for _, name := range slices.Concat(pages, expected) {
		path := filepath.Join(dir, name)
		info, err := os.Stat(path)
		switch {
		case err != nil:
			errs = append(errs, fmt.Errorf("missing %s: %w", path, err))
		case !info.Mode().IsRegular() || info.Size() == 0:
			errs = append(errs, fmt.Errorf("%s is empty or not a file", path))
		}
	}
	return errors.Join(errs...)
}

// Verify validates the content as the build does, without building.
func Verify(source string) error {
	c, terms, err := load(source)
	if err != nil {
		return err
	}
	return checkContent(source, c, terms)
}

// Preview builds the site without the PDFs, to look at an edit.
func Preview(source, target string) error {
	return build(source, target, false)
}
