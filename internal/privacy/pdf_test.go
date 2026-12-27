package privacy

import (
	"os"
	"path/filepath"
	"testing"
)

// The declared number only passes inside a PDF, and only with InPDFs.
func TestDeclaredNumberOnlyInPDF(t *testing.T) {
	// built in parts: this file is checked too
	number := "+000 " + "123 456 " + "789"
	for name, tc := range map[string]struct {
		file, text string
		inPDFs, ok bool
	}{
		"in PDF, on":     {"cv.pdf", number, true, true},
		"in PDF, off":    {"cv.pdf", number, false, false},
		"another number": {"cv.pdf", "+000 " + "999 888 " + "777", true, false},
		"outside PDF":    {"cv.md", number, true, false},
	} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, tc.file), []byte(tc.text), 0o644); err != nil {
			t.Fatal(err)
		}
		err := Check(dir, Rule{Phones: true, Declared: number, InPDFs: tc.inPDFs,
			PDF: func(c string) (string, error) { d, err := os.ReadFile(c); return string(d), err }})
		if (err == nil) != tc.ok {
			t.Errorf("%s: %v", name, err)
		}
	}
}
