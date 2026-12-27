package privacidade

import (
	"bytes"
	"errors"
	"fmt"
	"html"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"go.yaml.in/yaml/v4"
)

// Regra diz o que procurar numa pasta.
type Regra struct {
	Termos []Termo
	// Telefones liga a busca por telefone; Declarado é o de comum.yaml.
	Telefones bool
	Declarado string
	// NoConteudo aceita o número declarado uma vez, na linha "numero:" de
	// comum.yaml. Nas saídas em texto ele nunca é aceito.
	NoConteudo bool
	// NosPDF aceita o número declarado, inteiro, dentro de um PDF: é a chave
	// telefone.publicar ligada.
	NosPDF bool
	// PDF extrai o texto e os metadados de um PDF; sem ela, PDF reprova como
	// qualquer binário.
	PDF func(caminho string) (string, error)
	// Pular é uma pasta, relativa à raiz, que não se percorre.
	Pular string
}

var (
	candidato   = regexp.MustCompile(`\+?\d(?:[\p{Zs}\p{Pd}.()/·_]{0,4}\d)+`)
	linhaNumero = regexp.MustCompile(`^\s+numero:`)
	grupos      = regexp.MustCompile(`\d+`)
	ano         = regexp.MustCompile(`^(19|20)\d\d$`)
	diaOuMes    = regexp.MustCompile(`^(0?[1-9]|[12]\d|3[01])$`)
)

// Verificar percorre a pasta, menos .git, e junta todos os achados. Arquivo que
// não é texto UTF-8 é erro: o que não dá para ler não passa.
func Verificar(pasta string, r Regra) error {
	var achados []error
	err := filepath.WalkDir(pasta, func(caminho string, d fs.DirEntry, erro error) error {
		if d != nil && d.IsDir() && d.Name() == ".git" {
			return fs.SkipDir
		}
		rel, err := filepath.Rel(pasta, caminho)
		if err != nil {
			return errors.New("não foi possível percorrer a pasta")
		}
		if d != nil && d.IsDir() && r.Pular != "" && rel == r.Pular {
			return fs.SkipDir
		}
		mostrar := caminho
		if rel != "." {
			// o nome também é publicado; se ele casar, não é repetido
			noNome := map[string]bool{}
			for _, v := range porLinha(rel, false) {
				for _, a := range r.conferir(v) {
					if !noNome[a.motivo] {
						noNome[a.motivo] = true
						mostrar = "(nome omitido)"
						achados = append(achados, fmt.Errorf("nome de arquivo ou pasta: %s", a.motivo))
					}
				}
			}
		}
		// os erros do sistema citam o caminho; aqui só sai o que passou acima
		if erro != nil {
			return fmt.Errorf("%s: não foi possível ler", mostrar)
		}
		if d.IsDir() {
			return nil
		}
		dados, err := os.ReadFile(caminho)
		if err != nil {
			return fmt.Errorf("%s: não foi possível ler", mostrar)
		}
		ext := filepath.Ext(caminho)
		doPDF := false
		if ext == ".pdf" && r.PDF != nil {
			texto, err := r.PDF(caminho)
			if err != nil {
				achados = append(achados, fmt.Errorf("%s: não foi possível ler o PDF", mostrar))
				return nil
			}
			dados, ext, doPDF = []byte(texto), ".txt", true
		}
		if !utf8.Valid(dados) || bytes.IndexByte(dados, 0) >= 0 {
			// dispensados só quando binários: o lixo do Finder e o programa
			// compilado na raiz, ambos fora do git
			if d.Name() == ".DS_Store" || rel == "cv" || BinarioAceito(dados) {
				return nil
			}
			achados = append(achados, fmt.Errorf("%s: não é texto UTF-8, a checagem não sabe ler", mostrar))
			return nil
		}
		// só o comum.yaml da raiz pode ter o número declarado
		comum := r.NoConteudo && rel == "comum.yaml"
		visto := map[achado]bool{}
		for _, v := range vistas(ext, string(dados), comum) {
			v.numeroLivre = doPDF && r.NosPDF
			for _, a := range r.conferir(v) {
				if !visto[a] {
					visto[a] = true
					achados = append(achados, fmt.Errorf("%s: linha %d: %s", mostrar, a.linha, a.motivo))
				}
			}
		}
		return nil
	})
	return errors.Join(append(achados, err)...)
}

// vista é uma leitura do arquivo: o texto como está, sem marcação ou um valor
// já decodificado do YAML.
type vista struct {
	linhas []string
	base   int // linha do arquivo da primeira linha, menos 1
	// permitirNumero aceita o número declarado numa linha "numero:".
	permitirNumero bool
	// numeroLivre aceita o número declarado em qualquer lugar do PDF.
	numeroLivre bool
}

type achado struct {
	linha  int
	motivo string
}

var (
	percentual = regexp.MustCompile(`(%[0-9A-Fa-f]{2})+`)
	marcacao   = regexp.MustCompile(`<[^<>]*>`)
)

// limpar desfaz entidades e %xx e troca os caracteres invisíveis.
func limpar(s, invisivel string) string {
	// sequências inteiras: letra acentuada vem em mais de um %xx
	s = percentual.ReplaceAllStringFunc(html.UnescapeString(s), func(c string) string {
		if d, err := url.PathUnescape(c); err == nil {
			return d
		}
		return c
	})
	var b strings.Builder
	for _, r := range s {
		if unicode.Is(unicode.Cf, r) {
			b.WriteString(invisivel)
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// porLinha lê o texto linha a linha. Um invisível pode estar no meio de uma
// palavra ou no lugar do espaço, então valem as duas leituras.
func porLinha(texto string, permitirNumero bool) []vista {
	var lista []vista
	for _, invisivel := range []string{"", " "} {
		linhas := strings.Split(texto, "\n")
		for i := range linhas {
			linhas[i] = limpar(linhas[i], invisivel)
		}
		lista = append(lista, vista{linhas: linhas, permitirNumero: permitirNumero})
	}
	return lista
}

func vistas(ext, texto string, comum bool) []vista {
	lista := porLinha(texto, comum)
	switch strings.ToLower(ext) {
	case ".html", ".htm", ".svg", ".xml", ".md":
		// a marcação pode separar palavras ou cortar uma ao meio
		for _, no := range []string{" ", ""} {
			sem := marcacao.ReplaceAllStringFunc(texto, func(m string) string {
				return no + strings.Repeat("\n", strings.Count(m, "\n"))
			})
			lista = append(lista, porLinha(sem, false)...)
		}
	case ".yaml", ".yml", ".json":
		// escapes e blocos dobrados só aparecem depois de decodificados; se o
		// arquivo não for válido, ficam só as leituras do texto
		var documentos []yaml.Node
		if yaml.Load([]byte(texto), &documentos, yaml.WithAllDocuments()) == nil {
			for i := range documentos {
				lista = valores(&documentos[i], "", comum, lista)
			}
		}
	}
	return lista
}

// valores junta cada valor escalar. O de telefone.numero em comum.yaml fica de
// fora: ele é conferido pela linha.
func valores(n *yaml.Node, caminho string, pularNumero bool, lista []vista) []vista {
	if n.Kind == yaml.ScalarNode {
		if !pularNumero || caminho != ".telefone.numero" {
			for _, invisivel := range []string{"", " "} {
				lista = append(lista, vista{linhas: []string{limpar(n.Value, invisivel)}, base: n.Line - 1})
			}
		}
		return lista
	}
	for i, filho := range n.Content {
		sub := caminho
		if n.Kind == yaml.MappingNode && i%2 == 1 {
			sub = caminho + "." + n.Content[i-1].Value
		}
		lista = valores(filho, sub, pularNumero, lista)
	}
	return lista
}

func (r Regra) conferir(v vista) []achado {
	achados := termos(v, r.Termos)
	if !r.Telefones {
		return achados
	}
	// Um texto só, com um espaço no lugar de cada sequência de brancos, para
	// pegar número quebrado em linhas indentadas. inicios diz onde cada linha
	// começa nele.
	var b strings.Builder
	inicios := make([]int, len(v.linhas))
	for i, l := range v.linhas {
		if campos := strings.Fields(l); len(campos) > 0 {
			if b.Len() > 0 {
				b.WriteByte(' ')
			}
			inicios[i] = b.Len()
			b.WriteString(strings.Join(campos, " "))
		} else {
			inicios[i] = b.Len()
		}
	}
	texto := b.String()
	usado := false // o número declarado já apareceu no lugar dele
	for _, pos := range candidato.FindAllStringIndex(texto, -1) {
		c := texto[pos[0]:pos[1]]
		motivo := telefone(c, r.Declarado)
		if motivo == "" {
			continue
		}
		if v.numeroLivre && digitos(c) == digitos(r.Declarado) {
			continue
		}
		// a última linha que começa até onde o trecho começa
		n := sort.Search(len(inicios), func(i int) bool { return inicios[i] > pos[0] }) - 1
		if v.permitirNumero && !usado && linhaNumero.MatchString(v.linhas[n]) && digitos(c) == digitos(r.Declarado) {
			usado = true
			continue
		}
		achados = append(achados, achado{v.base + n + 1, motivo})
	}
	return achados
}

// termos acha cada termo como sequência de palavras, mesmo quebrada em linhas.
func termos(v vista, lista []Termo) []achado {
	if len(lista) == 0 {
		return nil
	}
	var texto []string
	var onde []int
	for i, l := range v.linhas {
		for _, p := range palavras(l) {
			texto = append(texto, p)
			onde = append(onde, v.base+i+1)
		}
	}
	var achados []achado
	for _, t := range lista {
		for i := 0; i+len(t.palavras) <= len(texto); i++ {
			if slices.Equal(texto[i:i+len(t.palavras)], t.palavras) {
				achados = append(achados, achado{onde[i], fmt.Sprintf("termo proibido nº %d da lista", t.Numero)})
			}
		}
	}
	return achados
}

func digitos(s string) string {
	return strings.Join(grupos.FindAllString(s, -1), "")
}

// telefone diz por que o trecho é um telefone, ou devolve vazio.
func telefone(trecho, declarado string) string {
	d, alvo := digitos(trecho), digitos(declarado)
	// os últimos 8 dígitos pegam o número com ou sem código do país
	if len(alvo) >= 8 && strings.Contains(d, alvo[len(alvo)-8:]) {
		return "telefone declarado fora do lugar"
	}
	if len(d) < 9 || datas(trecho) {
		return ""
	}
	return "número que parece telefone"
}

// datas diz se o trecho é só de anos, meses e dias, como "03/2015 - 05/2019".
func datas(trecho string) bool {
	temAno := false
	for _, g := range grupos.FindAllString(trecho, -1) {
		switch {
		case ano.MatchString(g):
			temAno = true
		case !diaOuMes.MatchString(g):
			return false
		}
	}
	return temAno
}
