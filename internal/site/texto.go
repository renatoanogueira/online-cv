package site

import (
	"bytes"
	"fmt"
	"html"
	"html/template"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/renatoanogueira/curriculo-online-publico/internal/conteudo"
	"github.com/renatoanogueira/curriculo-online-publico/templates"
)

var (
	cabeca   = regexp.MustCompile(`(?s)<head>.*?</head>`)
	etiqueta = regexp.MustCompile(`<[^>]*>`)
)

// Texto é o currículo completo de um idioma em texto corrido, a partir do
// mesmo modelo do PDF para sistemas de recrutamento. Não precisa de Chromium.
func Texto(origem, idioma string) (string, error) {
	base, err := conteudo.Carregar(origem)
	if err != nil {
		return "", err
	}
	t, err := template.New("ats.html").Funcs(funcoesPDF).ParseFS(templates.Arquivos, "ats.html")
	if err != nil {
		return "", err
	}
	for _, c := range base.Idiomas() {
		if c.Codigo != idioma {
			continue
		}
		lista, _, _ := recortes(c.Comum)
		var saida bytes.Buffer
		if err := t.Execute(&saida, dadosDo(c, lista[0])); err != nil {
			return "", err
		}
		return semMarcas(saida.String()), nil
	}
	return "", fmt.Errorf("não há conteúdo no idioma %q", idioma)
}

// semMarcas só tira as marcas do modelo: o que veio do conteúdo está escapado.
func semMarcas(pagina string) string {
	s := cabeca.ReplaceAllString(pagina, "")
	s = strings.ReplaceAll(s, "<li>", "- ")
	s = html.UnescapeString(etiqueta.ReplaceAllString(s, ""))
	var linhas []string
	for _, l := range strings.Split(s, "\n") {
		if l = strings.Join(strings.Fields(l), " "); l != "" {
			linhas = append(linhas, l)
		}
	}
	return strings.Join(linhas, "\n")
}

// TextosDosPDFs extrai o texto dos PDFs completos já gerados: idioma, depois
// "visual" ou "ats". As páginas vêm separadas por uma linha que diz o número.
func TextosDosPDFs(origem, destino string) (map[string]map[string]string, error) {
	base, err := conteudo.Carregar(origem)
	if err != nil {
		return nil, err
	}
	textos := map[string]map[string]string{}
	for _, c := range base.Idiomas() {
		lista, _, _ := recortes(c.Comum)
		visual, ats := arquivosDo(c, lista[0])
		textos[c.Codigo] = map[string]string{}
		for formato, nome := range map[string]string{"visual": visual, "ats": ats} {
			saida, err := executar("pdftotext", "-enc", "UTF-8", filepath.Join(destino, nome), "-")
			if err != nil {
				return nil, err
			}
			textos[c.Codigo][formato] = comPaginas(string(saida))
		}
	}
	return textos, nil
}

// comPaginas troca o caractere de fim de página por um título legível.
func comPaginas(texto string) string {
	var saida strings.Builder
	for i, p := range strings.Split(strings.TrimRight(texto, "\f\n"), "\f") {
		fmt.Fprintf(&saida, "--- página %d ---\n%s\n", i+1, strings.TrimSpace(p))
	}
	return saida.String()
}
