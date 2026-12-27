package main

import (
	"os"
	"testing"
)

func TestRodar(t *testing.T) {
	exemplo := os.DirFS("../../internal/conteudo/testdata")
	raiz := t.TempDir()
	if err := os.CopyFS(raiz+"/conteudo", exemplo); err != nil {
		t.Fatal(err)
	}
	t.Chdir(raiz)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("CV_TERMOS", "")
	t.Setenv("CV_TERMOS_ARQUIVO", "")
	for _, args := range [][]string{nil, {"outro"}, {"gerar", "a mais"}, {"validar"}} {
		if rodar(args) == nil {
			t.Fatalf("%q: esperava erro", args)
		}
	}
	for _, args := range [][]string{{"gerar", "--sem-pdf"}, {"validar", "--sem-pdf"}, {"privacidade"}} {
		if err := rodar(args); err != nil {
			t.Fatalf("%q: %v", args, err)
		}
	}
	// conteúdo quebrado: validar falha mesmo com dist/ pronto
	if err := os.WriteFile("conteudo/comum.yaml", []byte("endereco: x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"gerar", "--sem-pdf"}, {"validar", "--sem-pdf"}} {
		if rodar(args) == nil {
			t.Fatalf("%q: esperava erro", args)
		}
	}
}
