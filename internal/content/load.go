package content

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/renatoanogueira/online-cv/templates"
	"go.yaml.in/yaml/v4"
)

// Load reads common.yaml and one text file per language (en.yaml is required;
// pt.yaml and es.yaml are used if present), adds the program's labels and
// validates everything.
func Load(dir string) (*Content, error) {
	var common Common
	if err := read(filepath.Join(dir, "common.yaml"), &common); err != nil {
		return nil, errors.Join(err, read(filepath.Join(dir, Codes[0]+".yaml"), &Texts{}))
	}
	var base *Content
	for _, code := range Codes {
		c := &Content{Common: common, Code: code}
		file := filepath.Join(dir, code+".yaml")
		if _, err := os.Stat(file); base != nil && errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err := read(file, &c.Texts); err != nil {
			return nil, err
		}
		if err := readLabels(code, &c.Texts.Labels); err != nil {
			return nil, err
		}
		err := validate(c)
		if err == nil && base != nil {
			err = sameItems(base, c)
		}
		if err != nil {
			return nil, fmt.Errorf("invalid content in %s:\n%w", dir, err)
		}
		if base == nil {
			base = c
		} else {
			base.Others = append(base.Others, c)
		}
	}
	return base, nil
}

func readLabels(code string, l *Labels) error {
	name := "labels/" + code + ".yaml"
	data, err := templates.Files.ReadFile(name)
	if err != nil {
		return err
	}
	if err := yaml.Load(data, l, yaml.WithKnownFields()); err != nil {
		return yamlError(name, err)
	}
	return nil
}

// sameItems requires, in every block, as many items as in English: no line is
// lost in translation without notice.
func sameItems(base, c *Content) error {
	var p problems
	for id, t := range base.Texts.Experience {
		if len(c.Texts.Experience[id].Items) != len(t.Items) {
			p.add("%s.experience: a job has a different number of items than in English", c.Code)
		}
	}
	for id, t := range base.Texts.Experience {
		if t.Location != "" && c.Texts.Experience[id].Location == "" {
			p.add("%s.experience: missing the location of a job that English has", c.Code)
		}
	}
	for id, t := range base.Texts.Skills {
		if len(c.Texts.Skills[id].Items) != len(t.Items) {
			p.add("%s.skills: a group has a different number of items than in English", c.Code)
		}
	}
	return errors.Join(p...)
}

// read requires a single document, with no repeated key (Load's default) and no
// unknown field.
func read(path string, target any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := yaml.Load(data, target, yaml.WithKnownFields()); err != nil {
		return yamlError(path, err)
	}
	return nil
}
