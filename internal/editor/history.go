package editor

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"time"
)

// Record says where to keep the previous version on every write, and who wrote.
// With no folder there is no history: on the owner's computer, git undoes.
type Record struct {
	Dir, Author string
}

// Entry is a kept version: the content as it was before a write.
type Entry struct {
	Name   string `json:"name"`
	When   string `json:"when"`
	Author string `json:"author"`
}

const entryFormat = "20060102-150405.000000000"

var entryName = regexp.MustCompile(`^(\d{8}-\d{6}\.\d{9})-(editor|claude)$`)

func (r Record) keep(dir string) error {
	if r.Dir == "" {
		return nil
	}
	target := filepath.Join(r.Dir, time.Now().UTC().Format(entryFormat)+"-"+r.Author)
	return copyContent(dir, target)
}

// copyContent copies the .yaml files into a folder that does not exist yet; it
// only shows up complete.
func copyContent(source, target string) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(filepath.Dir(target), ".copy-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	files, err := filepath.Glob(filepath.Join(source, "*.yaml"))
	if err != nil {
		return err
	}
	for _, a := range files {
		data, err := os.ReadFile(a)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(tmp, filepath.Base(a)), data, 0o644); err != nil {
			return err
		}
	}
	if err := os.Chmod(tmp, 0o755); err != nil {
		return err
	}
	return os.Rename(tmp, target)
}

// History lists the kept versions, newest first.
func History(dir string) ([]Entry, error) {
	items, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return []Entry{}, nil
	} else if err != nil {
		return nil, err
	}
	list := []Entry{}
	for _, i := range items {
		m := entryName.FindStringSubmatch(i.Name())
		if m == nil {
			continue
		}
		when, err := time.Parse(entryFormat, m[1])
		if err != nil {
			continue
		}
		list = append(list, Entry{Name: i.Name(), When: when.Format(time.RFC3339), Author: m[2]})
	}
	slices.Reverse(list)
	return list, nil
}

// Restore takes the content back to a kept version. The current one goes to the
// history too, so restoring can be undone.
func Restore(dir, name string, record Record) error {
	if !entryName.MatchString(name) {
		return fmt.Errorf("there is no version %q in the history", name)
	}
	old := filepath.Join(record.Dir, name)
	d, _, err := Read(old)
	if err != nil {
		return fmt.Errorf("there is no version %q in the history: %w", name, err)
	}
	version, err := Version(dir)
	if err != nil {
		return err
	}
	d.Updated = "" // what comes back carries today's date, not the old one
	_, err = SaveWith(dir, d, version, record)
	return err
}
