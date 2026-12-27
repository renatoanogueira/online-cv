package site

import (
	"html/template"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/renatoanogueira/curriculo-online-publico/internal/conteudo"
	"github.com/renatoanogueira/curriculo-online-publico/templates"
)

// textos junta todas as strings de um valor, menos os campos pedidos.
func textos(v reflect.Value, fora map[string]bool, lista []string) []string {
	switch v.Kind() {
	case reflect.String:
		if v.String() != "" {
			lista = append(lista, v.String())
		}
	case reflect.Struct:
		for i := range v.NumField() {
			if !fora[v.Type().Field(i).Name] {
				lista = textos(v.Field(i), fora, lista)
			}
		}
	case reflect.Slice:
		for i := range v.Len() {
			lista = textos(v.Index(i), fora, lista)
		}
	case reflect.Map:
		for _, k := range v.MapKeys() {
			lista = textos(v.MapIndex(k), fora, lista)
		}
	}
	return lista
}

func gerarPagina(t *testing.T, de string) string {
	t.Helper()
	destino := filepath.Join(t.TempDir(), "dist")
	if err := Gerar(de, destino); err != nil {
		t.Fatal(err)
	}
	return ler(t, destino)
}

// Tudo o que está na fonte aparece na página, menos o que é controle, o
// telefone e os meses (que aparecem dentro das datas).
func TestPaginaTemTodoOConteudo(t *testing.T) {
	c, err := conteudo.Carregar(origem)
	if err != nil {
		t.Fatal(err)
	}
	// com o botão do PDF, mas sem imprimir: assim os rótulos da janela entram
	ComPDF = true
	defer func() { ComPDF = false }()
	destino := t.TempDir()
	if err := escrever(destino, c, ComPDF); err != nil {
		t.Fatal(err)
	}
	dados, err := os.ReadFile(filepath.Join(destino, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	pagina := string(dados)
	fora := map[string]bool{"ID": true, "Telefone": true, "Atualizado": false, "Inicio": true, "Fim": true, "Data": true, "Meses": true, "MostrarTelefone": true}
	esperados := textos(reflect.ValueOf(c.Textos), fora, nil)
	fora["Atualizado"] = true // em comum.yaml é uma data, conferida abaixo
	esperados = textos(reflect.ValueOf(c.Comum), fora, esperados)
	esperados = append(esperados,
		"mar. 2015", "2010", "fev. 2015", "2020", "2005", "2009", "24 dez. 2026",
		`datetime="2015-03"`, `datetime="2026-12-24"`)
	for _, texto := range esperados {
		if !strings.Contains(pagina, texto) && !strings.Contains(pagina, template.HTMLEscapeString(texto)) {
			t.Errorf("a página não mostra %q", texto)
		}
	}
	if strings.Contains(pagina, "000 000") {
		t.Error("o telefone saiu na página")
	}
}

// Só com o obrigatório, não sobra título vazio nem separador solto.
func TestPaginaMinima(t *testing.T) {
	de := t.TempDir()
	comum := `ficticio: true
atualizado: 2026-12-24
nome: Pessoa Exemplo
email: pessoa@example.com
experiencias:
  - id: unica
    empresa: Empresa
    inicio: 2010
    fim: atual
`
	pt := `titulo: Titulo
local: Cidade
perfil: Perfil.
experiencias:
  unica:
    cargo: Cargo
    itens: [Atividade]
`
	for nome, texto := range map[string]string{"comum.yaml": comum, "pt.yaml": pt} {
		if err := os.WriteFile(filepath.Join(de, nome), []byte(texto), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	pagina := gerarPagina(t, de)
	for _, sobra := range []string{`id="competencias"`, `id="certificacoes"`, `id="formacao"`, `id="idiomas"`, "Empresa ·", `datetime=""`} {
		if strings.Contains(pagina, sobra) {
			t.Errorf("sobrou %q", sobra)
		}
	}
}

func TestPaginaEscapaHTML(t *testing.T) {
	de := copiar(t, "pt.yaml", "titulo: Engenharia de Exemplo", `titulo: "<script>alert(1)</script>"`)
	if strings.Contains(gerarPagina(t, de), "<script>") {
		t.Fatal("HTML de um campo saiu sem escapar")
	}
}

// Trechos inteiros, para um texto não valer pelo mesmo texto em outro lugar.
func TestPaginaTrechos(t *testing.T) {
	pagina := gerarPagina(t, origem)
	ordem := []string{
		`<link rel="stylesheet" href="estilo.css">`,
		"<h1>Pessoa Exemplo</h1>",
		`<p class="titulo">Engenharia de Exemplo</p>`,
		"<h3>Cargo B</h3>",
		`<time datetime="2015-03">mar. 2015</time> – Atual</p>`,
		`<li class="selo">FerramentaUm</li>`,
		"<h3>Cargo A</h3>",
		`<time datetime="2010">2010</time> – <time datetime="2015-02">fev. 2015</time></p>`,
		`<time datetime="2020">2020</time>`,
		`<time datetime="2005">2005</time> – <time datetime="2009">2009</time>`,
	}
	resto := pagina
	for _, trecho := range ordem {
		_, depois, achou := strings.Cut(resto, trecho)
		if !achou {
			t.Fatalf("falta ou está fora de ordem: %q", trecho)
		}
		resto = depois
	}
}

// Nome terminado em número, seguido de um ano, não pode parecer telefone.
func TestNomeComNumeroAntesDaData(t *testing.T) {
	for _, troca := range [][3]string{
		{"pt.yaml", "cargo: Cargo A", "cargo: Auditor ISO 27001"},
		{"pt.yaml", "curso: Curso Exemplo", "curso: Auditor ISO 27001"},
		{"pt.yaml", "nome: Certificação Exemplo", "nome: CCNA 200-301"},
	} {
		de := copiar(t, troca[0], troca[1], troca[2])
		caminho := filepath.Join(de, "comum.yaml")
		dados, err := os.ReadFile(caminho)
		if err != nil {
			t.Fatal(err)
		}
		// sem emissor, a data fica logo depois do nome
		if err := os.WriteFile(caminho, []byte(strings.Replace(string(dados), "    emissor: Emissor Exemplo\n", "", 1)), 0o644); err != nil {
			t.Fatal(err)
		}
		gerarPagina(t, de)
	}
}

// Formação sem fim e certificação sem data não deixam sobra.
func TestPaginaSemOpcionais(t *testing.T) {
	de := copiar(t, "comum.yaml", "    fim: 2009\n", "")
	caminho := filepath.Join(de, "comum.yaml")
	dados, err := os.ReadFile(caminho)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(caminho, []byte(strings.Replace(string(dados), "    data: 2020\n", "", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	pagina := gerarPagina(t, de)
	if !strings.Contains(pagina, `<time datetime="2005">2005</time></span>`) {
		t.Error("formação sem fim deve mostrar só o início")
	}
	if strings.Contains(pagina, `datetime=""`) || strings.Contains(pagina, "Emissão") {
		t.Error("sobrou data vazia ou rótulo sem data")
	}
}

// Período seguido de descrição que começa com número não pode virar telefone.
func TestNumeroDepoisDoPeriodo(t *testing.T) {
	gerarPagina(t, copiar(t, "pt.yaml", "- Outra atividade fictícia", "- 150 000 acessos por dia"))
}

// Emprego que começa e termina na mesma data mostra a data uma vez só.
func TestPaginaPeriodoDeUmaDataSo(t *testing.T) {
	c := &conteudo.Conteudo{
		Comum: conteudo.Comum{Atualizado: "2026", Experiencias: []conteudo.Experiencia{{ID: "a", Inicio: "2017", Fim: "2017"}}},
	}
	modelo, err := template.ParseFS(templates.Arquivos, "index.html")
	if err != nil {
		t.Fatal(err)
	}
	var saida strings.Builder
	if err := modelo.Execute(&saida, montar(c)); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(saida.String(), `<time datetime="2017">2017</time></p>`) {
		t.Error("o período não é só a data, uma vez")
	}
}
