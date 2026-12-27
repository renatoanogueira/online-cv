package site

import (
	"context"
	"errors"
	"fmt"
	"html/template"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/renatoanogueira/curriculo-online-publico/internal/conteudo"
	"github.com/renatoanogueira/curriculo-online-publico/templates"
)

// recorte é um conjunto de empregos que vira um PDF. Vazio em Nome: completo.
type recorte struct {
	Nome     string
	Empregos []int // posições em comum.experiencias
}

// recortes devolve os conjuntos distintos e, para cada escolha do visitante, o
// conjunto dela: porAno[x-1] para os últimos x anos e porEmpregos[n-1] para os
// últimos n empregos. A referência é a data de atualização, nunca o relógio.
// Com datas que podem ter só o ano, a comparação é por ano e inclusiva.
func recortes(comum conteudo.Comum) (lista []recorte, porAno, porEmpregos []int) {
	total := len(comum.Experiencias)
	ano := func(v string) int { a, _ := strconv.Atoi(v[:4]); return a }
	hoje := ano(comum.Atualizado)

	todos := make([]int, total)
	primeiro := hoje
	for i, e := range comum.Experiencias {
		todos[i] = i
		primeiro = min(primeiro, ano(e.Inicio))
	}
	lista = []recorte{{Empregos: todos}}
	indice := func(empregos []int, nome string) int {
		for i, r := range lista {
			if slices.Equal(r.Empregos, empregos) {
				return i
			}
		}
		lista = append(lista, recorte{Nome: nome, Empregos: empregos})
		return len(lista) - 1
	}
	for n := 1; n <= total; n++ {
		porEmpregos = append(porEmpregos, indice(todos[:n:n], fmt.Sprintf("ultimos-%d-empregos", n)))
	}
	for x := 1; x <= max(1, hoje-primeiro); x++ {
		var dentro []int
		for i, e := range comum.Experiencias {
			if e.Fim == conteudo.Atual || ano(e.Fim) >= hoje-x {
				dentro = append(dentro, i)
			}
		}
		if len(dentro) == 0 {
			dentro = []int{0} // nunca um currículo sem emprego
		}
		porAno = append(porAno, indice(dentro, fmt.Sprintf("ultimos-%d-anos", x)))
	}
	return lista, porAno, porEmpregos
}

// base é o começo do nome dos PDFs: cv-nome-sobrenome-pt.
func base(nome, idioma string) string {
	sem := strings.NewReplacer("á", "a", "à", "a", "â", "a", "ã", "a", "é", "e", "ê", "e", "í", "i", "ó", "o", "ô", "o", "õ", "o", "ú", "u", "ü", "u", "ç", "c")
	partes := strings.FieldsFunc(sem.Replace(strings.ToLower(nome)), func(r rune) bool { return r > unicode.MaxASCII || !unicode.IsLetter(r) })
	return "cv-" + strings.Join(append(partes, idioma), "-")
}

func arquivosDo(c *conteudo.Conteudo, r recorte) (visual, ats string) {
	nome := base(c.Comum.Nome, c.Codigo)
	if r.Nome != "" {
		// recortes dá o nome em português; as palavras saem no idioma
		rot := c.Textos.Rotulos
		nome += "-" + strings.NewReplacer("ultimos", rot.ArquivoUltimos, "anos", rot.ArquivoAnos,
			"empregos", rot.ArquivoEmpregos).Replace(r.Nome)
	}
	return nome + ".pdf", nome + "-ats.pdf"
}

// opcoesPDF alimenta o botão: o PDF completo e, para cada escolha, o arquivo.
type opcoesPDF struct {
	Completo         string
	Anos, Empregos   string // nomes sem .pdf, separados por vírgula
	MaxAnos, AnosIni int
	MaxEmpregos      int
}

func botaoDoPDF(c *conteudo.Conteudo) *opcoesPDF {
	lista, porAno, porEmpregos := recortes(c.Comum)
	nomes := func(indices []int) string {
		var n []string
		for _, i := range indices {
			visual, _ := arquivosDo(c, lista[i])
			n = append(n, strings.TrimSuffix(visual, ".pdf"))
		}
		return strings.Join(n, ",")
	}
	completo, _ := arquivosDo(c, lista[0])
	return &opcoesPDF{
		Completo: completo, Anos: nomes(porAno), Empregos: nomes(porEmpregos),
		MaxAnos: len(porAno), AnosIni: min(10, len(porAno)), MaxEmpregos: len(porEmpregos),
	}
}

// dadosDo é a página só com os empregos do recorte. No PDF o telefone vai
// escrito, se a chave estiver ligada (dono, 25/12); na página segue oculto.
func dadosDo(c *conteudo.Conteudo, r recorte) pagina {
	p := montar(c)
	p.Telefone = ""
	if c.Comum.Telefone.Publicar {
		p.Telefone = c.Comum.Telefone.Numero
	}
	var dentro []emprego
	for _, i := range r.Empregos {
		dentro = append(dentro, p.Experiencias[i])
	}
	p.Experiencias = dentro
	return p
}

var funcoesPDF = template.FuncMap{
	"junta":        func(itens []string) string { return strings.Join(itens, ", ") },
	"semProtocolo": func(u string) string { return strings.TrimPrefix(u, "https://") },
}

// modelosPDF são os dois formatos, na ordem de arquivosDo.
var modelosPDF = []string{"impressao", "ats"}

// gerarPDFs imprime cada recorte nos dois formatos. Os HTML de impressão ficam
// numa pasta temporária, fora do site.
func gerarPDFs(pasta string, base *conteudo.Conteudo) error {
	trabalho, err := os.MkdirTemp("", "cv-pdf-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(trabalho)
	if err := os.Mkdir(filepath.Join(trabalho, "fontes"), 0o755); err != nil {
		return err
	}
	copiar := []string{"impressao.css", "ats.css", "fontes/Archivo.woff2", "fontes/IBMPlexMono-Regular.woff2"}
	for _, nome := range copiar {
		dados, err := templates.Arquivos.ReadFile(nome)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(trabalho, nome), dados, 0o644); err != nil {
			return err
		}
	}
	lista, _, _ := recortes(base.Comum)
	for m, modelo := range modelosPDF {
		t, err := template.New(modelo+".html").Funcs(funcoesPDF).ParseFS(templates.Arquivos, modelo+".html")
		if err != nil {
			return err
		}
		for _, c := range base.Idiomas() {
			for _, r := range lista {
				var html strings.Builder
				if err := t.Execute(&html, dadosDo(c, r)); err != nil {
					return err
				}
				origem := filepath.Join(trabalho, modelo+".html")
				if err := os.WriteFile(origem, []byte(html.String()), 0o644); err != nil {
					return err
				}
				visual, ats := arquivosDo(c, r)
				nome := []string{visual, ats}[m]
				if err := imprimir(origem, filepath.Join(pasta, nome), trabalho); err != nil {
					return fmt.Errorf("%s: %w", nome, err)
				}
			}
		}
	}
	return nil
}

// executar roda um programa com limite de tempo e devolve a saída.
func executar(nome string, args ...string) ([]byte, error) {
	ctx, cancelar := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancelar()
	comando := exec.CommandContext(ctx, nome, args...)
	// ambiente mínimo: a lista de termos (CV_TERMOS) não passa para fora
	comando.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME"), "LANG=C.UTF-8"}
	comando.WaitDelay = 5 * time.Second
	saida, err := comando.Output()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Base(nome), err)
	}
	return saida, nil
}

// imprimir converte um HTML local em PDF com o Chromium. Sem a caixa de areia
// dele: o contêiner roda sem rede e sem capacidades, e a página é nossa.
func imprimir(html, pdf, trabalho string) error {
	chromium := os.Getenv("CV_CHROMIUM")
	if chromium == "" {
		chromium = "chromium"
	}
	_, err := executar(chromium, "--headless=new", "--no-sandbox", "--disable-gpu", "--disable-dev-shm-usage",
		"--user-data-dir="+filepath.Join(trabalho, "perfil"), "--no-pdf-header-footer",
		"--print-to-pdf="+pdf, "file://"+html)
	if err != nil {
		return fmt.Errorf("sem PDF (gere no contêiner ou use --sem-pdf): %w", err)
	}
	info, err := os.Stat(pdf)
	if err != nil || info.Size() == 0 {
		return errors.New("o Chromium não escreveu o PDF")
	}
	return nil
}

// textoDoPDF junta o texto, os metadados escritos e os links. As datas de
// criação ficam de fora: têm dígitos que pareceriam telefone.
func textoDoPDF(caminho string) (string, error) {
	texto, err := executar("pdftotext", "-enc", "UTF-8", "-nopgbrk", caminho, "-")
	if err != nil {
		return "", err
	}
	if len(strings.TrimSpace(string(texto))) == 0 {
		return "", errors.New("PDF sem texto")
	}
	info, err := executar("pdfinfo", "-enc", "UTF-8", caminho)
	if err != nil {
		return "", err
	}
	junto := []string{string(texto)}
	for _, linha := range strings.Split(string(info), "\n") {
		campo, valor, _ := strings.Cut(linha, ":")
		if slices.Contains([]string{"Title", "Subject", "Keywords", "Author", "Creator", "Producer"}, campo) {
			junto = append(junto, strings.TrimSpace(valor))
		}
	}
	for _, opcao := range []string{"-meta", "-url"} {
		saida, err := executar("pdfinfo", "-enc", "UTF-8", opcao, caminho)
		if err != nil {
			return "", err
		}
		junto = append(junto, string(saida))
	}
	return strings.Join(junto, "\n"), nil
}

// semEspacos compara texto de PDF, onde a quebra de linha é livre. O hífen
// também sai: o pdftotext junta a palavra quebrada nele ("Hyper-V" vira
// "HyperV").
func semEspacos(s string) string {
	return strings.ReplaceAll(strings.Join(strings.Fields(s), ""), "-", "")
}

// trechos são os textos que o PDF de um recorte tem de trazer, na ordem.
func trechos(p pagina) []string {
	t := []string{p.Nome, p.Titulo, p.Local, p.Telefone, p.Email}
	for _, l := range p.Links {
		t = append(t, strings.TrimPrefix(l.URL, "https://"))
	}
	t = append(t, p.Rotulos.Perfil, p.Perfil, p.Rotulos.Experiencia)
	for _, e := range p.Experiencias {
		t = append(t, e.Cargo, e.Inicio.Texto)
		if e.Inicio.Valor != e.Fim.Valor {
			t = append(t, e.Fim.Texto)
		}
		t = append(t, e.Empresa, e.Local)
		t = append(t, e.Itens...)
		t = append(t, e.Tecnologias...)
	}
	for _, c := range p.Competencias {
		t = append(t, c.Nome)
		t = append(t, c.Itens...)
	}
	for _, c := range p.Certificacoes {
		t = append(t, c.Nome, c.Emissor, c.Data.Texto)
	}
	for _, f := range p.Formacao {
		t = append(t, f.Curso, f.Instituicao, f.Inicio.Texto, f.Fim.Texto)
	}
	for _, i := range p.Idiomas {
		t = append(t, i.Nome, i.Nivel)
	}
	return append(t, p.Atualizado.Texto)
}

// emOrdem diz o primeiro trecho que falta ou está fora de ordem.
func emOrdem(texto string, lista []string) (int, bool) {
	resto := semEspacos(texto)
	for i, t := range lista {
		alvo := semEspacos(t)
		pos := strings.Index(resto, alvo)
		if pos < 0 {
			return i, false
		}
		resto = resto[pos+len(alvo):]
	}
	return 0, true
}

// conferirPDFs exige todos os PDFs, com o conteúdo do recorte em ordem e sem
// os itens dos empregos que ficaram de fora.
func conferirPDFs(pasta string, base *conteudo.Conteudo) error {
	var erros []error
	for _, c := range base.Idiomas() {
		erros = append(erros, conferirPDFsDe(pasta, c))
	}
	return errors.Join(erros...)
}

func conferirPDFsDe(pasta string, c *conteudo.Conteudo) error {
	lista, _, _ := recortes(c.Comum)
	todos := montar(c).Experiencias
	var erros []error
	for _, r := range lista {
		dados := dadosDo(c, r)
		visual, ats := arquivosDo(c, r)
		for _, nome := range []string{visual, ats} {
			texto, err := textoDoPDF(filepath.Join(pasta, nome))
			if err != nil {
				erros = append(erros, fmt.Errorf("%s: %w", nome, err))
				continue
			}
			if i, ok := emOrdem(texto, trechos(dados)); !ok {
				erros = append(erros, fmt.Errorf("%s: falta ou está fora de ordem o trecho nº %d", nome, i+1))
			}
			junto := semEspacos(texto)
			for i, e := range todos {
				if !slices.Contains(r.Empregos, i) && len(e.Itens) > 0 && strings.Contains(junto, semEspacos(e.Itens[0])) {
					erros = append(erros, fmt.Errorf("%s: traz um emprego fora do recorte", nome))
				}
			}
		}
	}
	return errors.Join(erros...)
}
