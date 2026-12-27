package site

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/renatoanogueira/curriculo-online-publico/internal/conteudo"
	"github.com/renatoanogueira/curriculo-online-publico/internal/privacidade"
)

func TestLinhaDoTempo(t *testing.T) {
	comum := conteudo.Comum{Atualizado: "2020-06-15", Experiencias: []conteudo.Experiencia{
		{Inicio: "2020-03", Fim: conteudo.Atual}, // começa no ano da atualização
		{Inicio: "2015", Fim: "2015"},            // um ano só
		{Inicio: "2010-07", Fim: "2015-06"},
	}}
	empregos := make([]emprego, 3)
	eixo := linhaDoTempo(comum, empregos)
	// eixo de 2010 a 2021: 11 anos
	esperadas := []barra{{X: "92.4", Largura: "4.5"}, {X: "45.5", Largura: "4.5"}, {X: "4.5", Largura: "45.5"}}
	for i, e := range esperadas {
		if empregos[i].Barra != e {
			t.Errorf("barra %d: %v, esperada %v", i, empregos[i].Barra, e)
		}
	}
	if len(eixo) == 0 || eixo[0] != (marca{X: "0.0", Ano: 2010}) || eixo[len(eixo)-1].Ano > 2020 {
		t.Errorf("eixo: %v", eixo)
	}
}

func TestBarraCabeNoGrafico(t *testing.T) {
	comum := conteudo.Comum{Atualizado: "2020-12-31", Experiencias: []conteudo.Experiencia{{Inicio: "2020-12", Fim: conteudo.Atual}}}
	empregos := make([]emprego, 1)
	linhaDoTempo(comum, empregos)
	if b := empregos[0].Barra; b != (barra{X: "50.0", Largura: "50.0"}) {
		t.Errorf("barra: %v", b)
	}
}

// numeroFicticio é montado em partes: este arquivo também é checado.
var numeroFicticio = "+000 " + "123 456 " + "789"

func comTelefone(t *testing.T, publicar string) string {
	return copiar(t, "comum.yaml", "numero: +000 000 000 000", "numero: \""+numeroFicticio+"\"\n  publicar: "+publicar)
}

func TestBotaoDoTelefone(t *testing.T) {
	codigo := codificar(numeroFicticio)
	ligada := gerarPagina(t, comTelefone(t, "true"))
	if !strings.Contains(ligada, `data-t="`+codigo+`"`) {
		t.Error("falta o botão")
	}
	if strings.Contains(ligada, "123 456") || strings.Contains(ligada, "123456") {
		t.Error("o número saiu em texto")
	}
	desligada := gerarPagina(t, comTelefone(t, "false"))
	if strings.Contains(desligada, codigo) || strings.Contains(desligada, "telefone") {
		t.Error("chave desligada, mas há botão")
	}
}

// O número codificado fora do botão barra a saída.
func TestCodificadoForaDoBotao(t *testing.T) {
	tel := conteudo.Telefone{Numero: numeroFicticio, Publicar: true}
	codigo := codificar(numeroFicticio)
	botao := `<button data-t="` + codigo + `"></button>`
	for nome, caso := range map[string]struct {
		arquivo, texto string
		publicar, ok   bool
	}{
		"no botão":      {"index.html", botao, true, true},
		"duas vezes":    {"index.html", botao + botao, true, false},
		"solto":         {"index.html", botao + codigo, true, false},
		"outro arquivo": {"cv.md", botao, true, false},
		"desligada":     {"index.html", botao, false, false},
	} {
		pasta := t.TempDir()
		if err := os.WriteFile(filepath.Join(pasta, caso.arquivo), []byte(caso.texto), 0o644); err != nil {
			t.Fatal(err)
		}
		tel.Publicar = caso.publicar
		if err := conferirBotao(pasta, []string{"index.html"}, tel); (err == nil) != caso.ok {
			t.Errorf("%s: %v", nome, err)
		}
	}
}

// Só a fonte exata passa: um byte a mais reprova.
func TestSoAFonteExata(t *testing.T) {
	fonte, err := os.ReadFile("../../templates/fontes/Archivo.woff2")
	if err != nil {
		t.Fatal(err)
	}
	if !privacidade.BinarioAceito(fonte) {
		t.Error("a fonte do repositório não está na lista")
	}
	if privacidade.BinarioAceito(append(fonte, 0)) {
		t.Error("fonte alterada passou")
	}
}
