// Package privacy blocks forbidden terms and phone numbers in files. The
// messages never repeat what was found.
package privacy

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

const (
	envContent = "CV_TERMS"
	envFile    = "CV_TERMS_FILE"
)

// Term is one line of the list, already normalized into words.
type Term struct {
	Number int // position in the list, for the message
	words  []string
}

// LoadTerms reads the list, which lives outside the repository: the content in
// CV_TERMS (CI secret), the file in CV_TERMS_FILE or the default file. With no
// list it returns nil and no error.
func LoadTerms() ([]Term, error) {
	if text := os.Getenv(envContent); strings.TrimSpace(text) != "" {
		return parse(text)
	}
	path, asked := os.Getenv(envFile), true
	if path == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, nil
		}
		path, asked = filepath.Join(home, ".config", "online-cv", "blocked-terms.txt"), false
	}
	if err := outsideRepository(path); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if !asked && errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("terms list: %w", err)
	}
	return parse(string(data))
}

func outsideRepository(path string) error {
	if !filepath.IsAbs(path) {
		return fmt.Errorf("%s: use an absolute path", envFile)
	}
	here, err := os.Getwd()
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(here, path)
	if err == nil && filepath.IsLocal(rel) {
		return errors.New("the terms list cannot be inside the repository")
	}
	return nil
}

// parse reads one term per line; empty lines and comments (#) are ignored.
func parse(text string) ([]Term, error) {
	var terms []Term
	for i, l := range strings.Split(text, "\n") {
		l = strings.TrimSpace(l)
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		if strings.Contains(l, "#") {
			return nil, fmt.Errorf("terms list, line %d: comments only on their own line", i+1)
		}
		w := words(l)
		if len([]rune(strings.Join(w, ""))) < 3 {
			return nil, fmt.Errorf("terms list, line %d: term with fewer than 3 letters or digits", i+1)
		}
		terms = append(terms, Term{Number: len(terms) + 1, words: w})
	}
	return terms, nil
}

var unaccent = strings.NewReplacer(
	"á", "a", "à", "a", "â", "a", "ã", "a", "ä", "a",
	"é", "e", "è", "e", "ê", "e", "ë", "e",
	"í", "i", "ì", "i", "î", "i", "ï", "i",
	"ó", "o", "ò", "o", "ô", "o", "õ", "o", "ö", "o",
	"ú", "u", "ù", "u", "û", "u", "ü", "u",
	"ç", "c", "ñ", "n",
)

// words splits into words without case, accent or punctuation. Combining marks
// (text in decomposed form) are dropped.
func words(s string) []string {
	s = strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Mn, r) {
			return -1
		}
		return r
	}, unaccent.Replace(strings.ToLower(s)))
	return strings.FieldsFunc(s, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}
