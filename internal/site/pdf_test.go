package site

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/renatoanogueira/curriculo-online-publico/internal/conteudo"
)

func TestRecortes(t *testing.T) {
	comum := conteudo.Comum{Atualizado: "2026-12-25", Experiencias: []conteudo.Experiencia{
		{Inicio: "2022", Fim: conteudo.Atual},
		{Inicio: "2013", Fim: "2016"},
		{Inicio: "2010", Fim: "2011"},
	}}
	lista, porAno, porEmpregos := recortes(comum)
	empregos := func(i int) []int { return lista[i].Empregos }

	if len(porAno) != 16 || len(porEmpregos) != 3 {
		t.Fatalf("opções: %d anos, %d empregos", len(porAno), len(porEmpregos))
	}
	// o limite é inclusivo: com 10 anos, o que terminou em 2016 entra
	if !slices.Equal(empregos(porAno[9]), []int{0, 1}) || !slices.Equal(empregos(porAno[8]), []int{0}) {
		t.Errorf("10 anos: %v; 9 anos: %v", empregos(porAno[9]), empregos(porAno[8]))
	}
	// conjuntos iguais viram o mesmo arquivo
	if porAno[9] != porEmpregos[1] || porEmpregos[2] != 0 || porAno[15] != 0 {
		t.Errorf("repetidos: %v %v", porAno, porEmpregos)
	}
	if len(lista) != 3 {
		t.Errorf("%d conjuntos", len(lista))
	}
}

func TestNomeDoPDF(t *testing.T) {
	if n := base("João  da Conceição", "pt"); n != "cv-joao-da-conceicao-pt" {
		t.Error(n)
	}
}

func TestEmOrdem(t *testing.T) {
	texto := "um dois\ntrês quatro"
	if _, ok := emOrdem(texto+" HyperV", []string{"um", "dois três", "quatro", "Hyper-V"}); !ok {
		t.Error("quebra de linha não deve importar")
	}
	if i, ok := emOrdem(texto, []string{"três", "um"}); ok || i != 1 {
		t.Error("fora de ordem passou")
	}
}

// Sem o navegador a geração falha inteira: não sai página sem os PDFs.
func TestFalhaNoPDFNaoTrocaODestino(t *testing.T) {
	ComPDF = true
	defer func() { ComPDF = false }()
	t.Setenv("CV_CHROMIUM", filepath.Join(t.TempDir(), "nao-existe"))
	destino := filepath.Join(t.TempDir(), "dist")
	if err := Gerar(origem, destino); err == nil {
		t.Fatal("gerou sem o navegador")
	}
	if _, err := os.Stat(destino); !os.IsNotExist(err) {
		t.Errorf("o destino foi criado: %v", err)
	}
}

func TestTelefoneNoPDFSegueAChave(t *testing.T) {
	c, err := conteudo.Carregar(origem)
	if err != nil {
		t.Fatal(err)
	}
	lista, _, _ := recortes(c.Comum)
	for _, publicar := range []bool{true, false} {
		c.Comum.Telefone = conteudo.Telefone{Numero: numeroFicticio, Publicar: publicar}
		quer := ""
		if publicar {
			quer = numeroFicticio
		}
		if p := dadosDo(c, lista[0]); p.Telefone != quer {
			t.Errorf("publicar=%v: telefone errado no recorte", publicar)
		}
	}
}
