package site

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/renatoanogueira/online-cv/internal/content"
)

func TestCuts(t *testing.T) {
	common := content.Common{Updated: "2026-12-25", Experience: []content.Job{
		{Start: "2022", End: content.Current},
		{Start: "2013", End: "2016"},
		{Start: "2010", End: "2011"},
	}}
	list, byYear, byJobs := cuts(common)
	jobs := func(i int) []int { return list[i].Jobs }

	if len(byYear) != 16 || len(byJobs) != 3 {
		t.Fatalf("options: %d years, %d jobs", len(byYear), len(byJobs))
	}
	// the limit is inclusive: with 10 years, what ended in 2016 is in
	if !slices.Equal(jobs(byYear[9]), []int{0, 1}) || !slices.Equal(jobs(byYear[8]), []int{0}) {
		t.Errorf("10 years: %v; 9 years: %v", jobs(byYear[9]), jobs(byYear[8]))
	}
	// equal sets become the same file
	if byYear[9] != byJobs[1] || byJobs[2] != 0 || byYear[15] != 0 {
		t.Errorf("repeated: %v %v", byYear, byJobs)
	}
	if len(list) != 3 {
		t.Errorf("%d sets", len(list))
	}
}

func TestPDFName(t *testing.T) {
	if n := baseName("João  da Conceição", "pt"); n != "cv-joao-da-conceicao-pt" {
		t.Error(n)
	}
}

func TestShortPDFNamesFollowTheLanguage(t *testing.T) {
	c, err := content.Load(source)
	if err != nil {
		t.Fatal(err)
	}
	visual, ats := filesOf(c, cut{Name: "last-2-jobs"})
	if visual != "cv-example-person-en-last-2-jobs.pdf" || ats != "cv-example-person-en-last-2-jobs-ats.pdf" {
		t.Error(visual, ats)
	}
}

func TestInOrder(t *testing.T) {
	text := "one two\nthree four"
	if _, ok := inOrder(text+" HyperV", []string{"one", "two three", "four", "Hyper-V"}); !ok {
		t.Error("line breaks must not matter")
	}
	if i, ok := inOrder(text, []string{"three", "one"}); ok || i != 1 {
		t.Error("out of order passed")
	}
}

// Without the browser the whole build fails: no page goes out without the PDFs.
func TestPDFFailureKeepsTheTarget(t *testing.T) {
	WithPDF = true
	defer func() { WithPDF = false }()
	t.Setenv("CV_CHROMIUM", filepath.Join(t.TempDir(), "missing"))
	target := filepath.Join(t.TempDir(), "dist")
	if err := Build(source, target); err == nil {
		t.Fatal("built without the browser")
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Errorf("the target was created: %v", err)
	}
}

func TestPhoneInPDFFollowsTheSwitch(t *testing.T) {
	c, err := content.Load(source)
	if err != nil {
		t.Fatal(err)
	}
	list, _, _ := cuts(c.Common)
	for _, publish := range []bool{true, false} {
		c.Common.Phone = content.Phone{Number: fakeNumber, Publish: publish}
		want := ""
		if publish {
			want = fakeNumber
		}
		if p := dataOf(c, list[0]); p.Phone != want {
			t.Errorf("publish=%v: wrong phone in the cut", publish)
		}
	}
}
