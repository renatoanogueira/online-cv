package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The hook must look at the index: a term staged for the commit and already
// erased from the working tree still blocks.
func TestHookReadsTheIndex(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the program")
	}
	goEnv, err := exec.Command("go", "env", "GOCACHE", "GOMODCACHE").Output()
	if err != nil {
		t.Fatal(err)
	}
	caches := strings.Fields(string(goEnv))

	repo := t.TempDir()
	for _, name := range []string{"go.mod", "go.sum", ".githooks", "cmd", "internal", "templates", "content"} {
		source := filepath.Join("..", "..", name)
		info, err := os.Stat(source)
		if err != nil {
			t.Fatal(err)
		}
		if info.IsDir() {
			err = os.CopyFS(filepath.Join(repo, name), os.DirFS(source))
		} else {
			var data []byte
			if data, err = os.ReadFile(source); err == nil {
				err = os.WriteFile(filepath.Join(repo, name), data, 0o644)
			}
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	home := t.TempDir()
	// the two words stay apart in the source: this file is checked too
	first := "zebra"
	second := "squared"
	run := func(command string, args ...string) (string, error) {
		c := exec.Command(command, args...)
		c.Dir = repo
		c.Env = []string{
			"PATH=" + os.Getenv("PATH"), "HOME=" + home,
			"GOCACHE=" + caches[0], "GOMODCACHE=" + caches[1], "GOFLAGS=-modcacherw",
			"CV_TERMS=" + first + " " + second,
		}
		output, err := c.CombinedOutput()
		return string(output), err
	}
	git := func(args ...string) {
		t.Helper()
		if output, err := run("git", args...); err != nil {
			t.Fatal(output)
		}
	}
	git("init", "-q")
	git("add", ".")
	if output, err := run("bash", ".githooks/pre-commit"); err != nil {
		t.Fatalf("the hook blocked the clean repository: %s", output)
	}
	note := filepath.Join(repo, "note.txt")
	if err := os.WriteFile(note, []byte("one "+strings.ToUpper(first)+" "+second+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git("add", "note.txt")
	if err := os.WriteFile(note, []byte("clean\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	output, err := run("bash", ".githooks/pre-commit")
	if err == nil || !strings.Contains(output, "blocked term no. 1") {
		t.Fatalf("the hook should block through the index: %v\n%s", err, output)
	}
}
