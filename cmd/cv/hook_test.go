package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// O hook tem de olhar o índice: um termo preparado para o commit e já apagado
// da árvore de trabalho ainda barra.
func TestHookLeOIndice(t *testing.T) {
	if testing.Short() {
		t.Skip("compila o programa")
	}
	ambiente, err := exec.Command("go", "env", "GOCACHE", "GOMODCACHE").Output()
	if err != nil {
		t.Fatal(err)
	}
	caches := strings.Fields(string(ambiente))

	repo := t.TempDir()
	for _, nome := range []string{"go.mod", "go.sum", ".githooks", "cmd", "internal", "templates", "conteudo"} {
		origem := filepath.Join("..", "..", nome)
		info, err := os.Stat(origem)
		if err != nil {
			t.Fatal(err)
		}
		if info.IsDir() {
			err = os.CopyFS(filepath.Join(repo, nome), os.DirFS(origem))
		} else {
			var dados []byte
			if dados, err = os.ReadFile(origem); err == nil {
				err = os.WriteFile(filepath.Join(repo, nome), dados, 0o644)
			}
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	casa := t.TempDir()
	// as duas palavras ficam separadas no fonte: este arquivo também é checado
	primeira := "zebra"
	segunda := "quadrada"
	rodar := func(comando string, args ...string) (string, error) {
		c := exec.Command(comando, args...)
		c.Dir = repo
		c.Env = []string{
			"PATH=" + os.Getenv("PATH"), "HOME=" + casa,
			"GOCACHE=" + caches[0], "GOMODCACHE=" + caches[1], "GOFLAGS=-modcacherw",
			"CV_TERMOS=" + primeira + " " + segunda,
		}
		saida, err := c.CombinedOutput()
		return string(saida), err
	}
	git := func(args ...string) {
		t.Helper()
		if saida, err := rodar("git", args...); err != nil {
			t.Fatal(saida)
		}
	}
	git("init", "-q")
	git("add", ".")
	if saida, err := rodar("bash", ".githooks/pre-commit"); err != nil {
		t.Fatalf("o hook barrou o repositório limpo: %s", saida)
	}
	nota := filepath.Join(repo, "nota.txt")
	if err := os.WriteFile(nota, []byte("uma "+strings.ToUpper(primeira)+" "+segunda+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git("add", "nota.txt")
	if err := os.WriteFile(nota, []byte("limpo\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	saida, err := rodar("bash", ".githooks/pre-commit")
	if err == nil || !strings.Contains(saida, "termo proibido nº 1") {
		t.Fatalf("o hook devia barrar pelo índice: %v\n%s", err, saida)
	}
}
