// Package editor lê o conteúdo num documento só, com os três idiomas lado a
// lado, e grava de volta nos YAML. A tela (cv editar) e o MCP (cv mcp) usam as
// mesmas funções, então valem as mesmas regras.
package editor

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strings"
	"syscall"
	"time"
	"unicode"

	"go.yaml.in/yaml/v4"

	"github.com/renatoanogueira/curriculo-online-publico/internal/conteudo"
	"github.com/renatoanogueira/curriculo-online-publico/internal/site"
)

// Texto é um campo traduzível: idioma -> valor.
type Texto map[string]string

// Linhas é uma lista traduzível: idioma -> itens.
type Linhas map[string][]string

// Documento é o currículo inteiro, como a tela e o MCP o veem.
type Documento struct {
	Ficticio   bool              `json:"ficticio,omitempty"`
	Atualizado string            `json:"atualizado"`
	Nome       string            `json:"nome"`
	Email      string            `json:"email"`
	Telefone   conteudo.Telefone `json:"telefone"`
	Links      []conteudo.Link   `json:"links"`
	Titulo     Texto             `json:"titulo"`
	Local      Texto             `json:"local"`
	Perfil     Texto             `json:"perfil"`

	Competencias  []Competencia  `json:"competencias"`
	Experiencias  []Experiencia  `json:"experiencias"`
	Certificacoes []Certificacao `json:"certificacoes"`
	Formacao      []Formacao     `json:"formacao"`
	Idiomas       []Idioma       `json:"idiomas"`
}

type Competencia struct {
	ID    string `json:"id"`
	Nome  Texto  `json:"nome"`
	Itens Linhas `json:"itens"`
}

type Experiencia struct {
	ID          string   `json:"id"`
	Empresa     string   `json:"empresa"`
	Inicio      string   `json:"inicio"`
	Fim         string   `json:"fim"`
	Tecnologias []string `json:"tecnologias"`
	Cargo       Texto    `json:"cargo"`
	Local       Texto    `json:"local"`
	Itens       Linhas   `json:"itens"`
}

type Certificacao struct {
	ID      string `json:"id"`
	Emissor string `json:"emissor"`
	Data    string `json:"data"`
	Nome    Texto  `json:"nome"`
}

type Formacao struct {
	ID          string `json:"id"`
	Instituicao string `json:"instituicao"`
	Inicio      string `json:"inicio"`
	Fim         string `json:"fim"`
	Curso       Texto  `json:"curso"`
}

type Idioma struct {
	ID    string `json:"id"`
	Nome  Texto  `json:"nome"`
	Nivel Texto  `json:"nivel"`
}

func codigos(c *conteudo.Conteudo) []string {
	var l []string
	for _, i := range c.Idiomas() {
		l = append(l, i.Codigo)
	}
	return l
}

// Ler devolve o documento e os idiomas que têm arquivo.
func Ler(pasta string) (Documento, []string, error) {
	c, err := conteudo.Carregar(pasta)
	if err != nil {
		return Documento{}, nil, err
	}
	m := c.Comum
	d := Documento{
		Ficticio: m.Ficticio, Atualizado: m.Atualizado, Nome: m.Nome, Email: m.Email, Telefone: m.Telefone,
		Links: m.Links, Titulo: Texto{}, Local: Texto{}, Perfil: Texto{},
	}
	for _, b := range m.Competencias {
		d.Competencias = append(d.Competencias, Competencia{ID: b.ID, Nome: Texto{}, Itens: Linhas{}})
	}
	for _, e := range m.Experiencias {
		d.Experiencias = append(d.Experiencias, Experiencia{
			ID: e.ID, Empresa: e.Empresa, Inicio: e.Inicio, Fim: e.Fim, Tecnologias: e.Tecnologias,
			Cargo: Texto{}, Local: Texto{}, Itens: Linhas{},
		})
	}
	for _, x := range m.Certificacoes {
		d.Certificacoes = append(d.Certificacoes, Certificacao{ID: x.ID, Emissor: x.Emissor, Data: x.Data, Nome: Texto{}})
	}
	for _, f := range m.Formacao {
		d.Formacao = append(d.Formacao, Formacao{ID: f.ID, Instituicao: f.Instituicao, Inicio: f.Inicio, Fim: f.Fim, Curso: Texto{}})
	}
	for _, b := range m.Idiomas {
		d.Idiomas = append(d.Idiomas, Idioma{ID: b.ID, Nome: Texto{}, Nivel: Texto{}})
	}
	for _, l := range c.Idiomas() {
		cod, t := l.Codigo, l.Textos
		d.Titulo[cod], d.Local[cod], d.Perfil[cod] = t.Titulo, t.Local, t.Perfil
		for i := range d.Competencias {
			x := &d.Competencias[i]
			x.Nome[cod], x.Itens[cod] = t.Competencias[x.ID].Nome, t.Competencias[x.ID].Itens
		}
		for i := range d.Experiencias {
			x := &d.Experiencias[i]
			o := t.Experiencias[x.ID]
			x.Cargo[cod], x.Local[cod], x.Itens[cod] = o.Cargo, o.Local, o.Itens
		}
		for i := range d.Certificacoes {
			x := &d.Certificacoes[i]
			x.Nome[cod] = t.Certificacoes[x.ID].Nome
		}
		for i := range d.Formacao {
			x := &d.Formacao[i]
			x.Curso[cod] = t.Formacao[x.ID].Curso
		}
		for i := range d.Idiomas {
			x := &d.Idiomas[i]
			x.Nome[cod], x.Nivel[cod] = t.Idiomas[x.ID].Nome, t.Idiomas[x.ID].Nivel
		}
	}
	return d, codigos(c), nil
}

// Versao identifica o que está em disco: quem grava por cima de uma leitura
// velha é recusado.
func Versao(pasta string) (string, error) {
	soma := sha256.New()
	for _, nome := range append([]string{"comum"}, conteudo.Codigos...) {
		dados, err := os.ReadFile(filepath.Join(pasta, nome+".yaml"))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
		fmt.Fprintf(soma, "%s %d\n", nome, len(dados))
		soma.Write(dados)
	}
	return hex.EncodeToString(soma.Sum(nil)), nil
}

// ErrMudou diz que os arquivos mudaram depois da leitura.
var ErrMudou = errors.New("o conteúdo mudou desde que foi aberto (outra gravação): recarregue antes de salvar")

// novoID dá um id aos blocos novos e nunca muda o dos que já existem.
func novoID(usados map[string]bool, base string) string {
	sem := strings.NewReplacer("á", "a", "à", "a", "â", "a", "ã", "a", "é", "e", "ê", "e", "í", "i", "ó", "o", "ô", "o", "õ", "o", "ú", "u", "ü", "u", "ç", "c", "ñ", "n")
	partes := strings.FieldsFunc(sem.Replace(strings.ToLower(base)), func(r rune) bool {
		return r > unicode.MaxASCII || (!unicode.IsLetter(r) && !unicode.IsDigit(r))
	})
	id := strings.Join(partes[:min(3, len(partes))], "-")
	if id == "" {
		id = "bloco"
	}
	livre := id
	for n := 2; usados[livre]; n++ {
		livre = fmt.Sprintf("%s-%d", id, n)
	}
	usados[livre] = true
	return livre
}

func completarIDs(d *Documento) {
	preencher := func(ids []*string, nomes []string) {
		usados := map[string]bool{}
		for _, id := range ids {
			usados[*id] = true
		}
		for i, id := range ids {
			if *id == "" {
				*id = novoID(usados, nomes[i])
			}
		}
	}
	var ids []*string
	var nomes []string
	junta := func(id *string, nome string) { ids, nomes = append(ids, id), append(nomes, nome) }
	fim := func() { preencher(ids, nomes); ids, nomes = nil, nil }
	for i := range d.Links {
		junta(&d.Links[i].ID, d.Links[i].Nome)
	}
	fim()
	for i := range d.Competencias {
		junta(&d.Competencias[i].ID, d.Competencias[i].Nome["pt"])
	}
	fim()
	for i := range d.Experiencias {
		junta(&d.Experiencias[i].ID, d.Experiencias[i].Empresa)
	}
	fim()
	for i := range d.Certificacoes {
		junta(&d.Certificacoes[i].ID, d.Certificacoes[i].Nome["pt"])
	}
	fim()
	for i := range d.Formacao {
		junta(&d.Formacao[i].ID, d.Formacao[i].Curso["pt"])
	}
	fim()
	for i := range d.Idiomas {
		junta(&d.Idiomas[i].ID, d.Idiomas[i].Nome["pt"])
	}
	fim()
}

// limpo tira espaços das pontas e linhas vazias.
func limpo(itens []string) []string {
	var l []string
	for _, i := range itens {
		if i = strings.TrimSpace(i); i != "" {
			l = append(l, i)
		}
	}
	return l
}

// ordem exige o emprego mais recente primeiro: os recortes dos PDFs contam com
// isso.
func ordem(lista []Experiencia) error {
	fim := func(e Experiencia) string {
		if e.Fim == conteudo.Atual {
			return "9999"
		}
		if len(e.Fim) >= 4 {
			return e.Fim[:4]
		}
		return e.Fim
	}
	for i := 1; i < len(lista); i++ {
		if fim(lista[i]) > fim(lista[i-1]) {
			return fmt.Errorf("empregos fora de ordem: %q terminou depois de %q e tem de vir antes (o mais recente primeiro)", lista[i].Empresa, lista[i-1].Empresa)
		}
	}
	return nil
}

// mapa monta um mapa YAML na ordem de comum.yaml.
func mapa[T any](ids []string, valores []T) (*yaml.Node, error) {
	n := &yaml.Node{Kind: yaml.MappingNode}
	for i, id := range ids {
		var chave, valor yaml.Node
		chave.SetString(id)
		dados, err := yaml.Dump(valores[i])
		if err != nil {
			return nil, err
		}
		if err := yaml.Load(dados, &valor); err != nil {
			return nil, err
		}
		if valor.Kind == yaml.DocumentNode {
			valor = *valor.Content[0]
		}
		n.Content = append(n.Content, &chave, &valor)
	}
	return n, nil
}

type arquivoTextos struct {
	Titulo        string     `yaml:"titulo"`
	Local         string     `yaml:"local"`
	Perfil        string     `yaml:"perfil"`
	Competencias  *yaml.Node `yaml:"competencias"`
	Experiencias  *yaml.Node `yaml:"experiencias"`
	Certificacoes *yaml.Node `yaml:"certificacoes"`
	Formacao      *yaml.Node `yaml:"formacao"`
	Idiomas       *yaml.Node `yaml:"idiomas"`
}

func comumDe(d Documento) conteudo.Comum {
	c := conteudo.Comum{
		Ficticio: d.Ficticio, Atualizado: d.Atualizado, Nome: d.Nome, Email: d.Email, Telefone: d.Telefone, Links: d.Links,
	}
	for _, x := range d.Competencias {
		c.Competencias = append(c.Competencias, conteudo.Bloco{ID: x.ID})
	}
	for _, x := range d.Experiencias {
		c.Experiencias = append(c.Experiencias, conteudo.Experiencia{
			ID: x.ID, Empresa: x.Empresa, Inicio: x.Inicio, Fim: x.Fim, Tecnologias: limpo(x.Tecnologias),
		})
	}
	for _, x := range d.Certificacoes {
		c.Certificacoes = append(c.Certificacoes, conteudo.Certificacao{ID: x.ID, Emissor: x.Emissor, Data: x.Data})
	}
	for _, x := range d.Formacao {
		c.Formacao = append(c.Formacao, conteudo.Formacao{ID: x.ID, Instituicao: x.Instituicao, Inicio: x.Inicio, Fim: x.Fim})
	}
	for _, x := range d.Idiomas {
		c.Idiomas = append(c.Idiomas, conteudo.Bloco{ID: x.ID})
	}
	return c
}

func textosDe(d Documento, cod string) (arquivoTextos, error) {
	a := arquivoTextos{Titulo: d.Titulo[cod], Local: d.Local[cod], Perfil: d.Perfil[cod]}
	var ids [5][]string
	var competencias []conteudo.TextoCompetencia
	var experiencias []conteudo.TextoExperiencia
	var certificacoes []conteudo.TextoCertificacao
	var formacao []conteudo.TextoFormacao
	var idiomas []conteudo.TextoIdioma
	for _, x := range d.Competencias {
		ids[0] = append(ids[0], x.ID)
		competencias = append(competencias, conteudo.TextoCompetencia{Nome: x.Nome[cod], Itens: limpo(x.Itens[cod])})
	}
	for _, x := range d.Experiencias {
		ids[1] = append(ids[1], x.ID)
		experiencias = append(experiencias, conteudo.TextoExperiencia{Cargo: x.Cargo[cod], Local: x.Local[cod], Itens: limpo(x.Itens[cod])})
	}
	for _, x := range d.Certificacoes {
		ids[2] = append(ids[2], x.ID)
		certificacoes = append(certificacoes, conteudo.TextoCertificacao{Nome: x.Nome[cod]})
	}
	for _, x := range d.Formacao {
		ids[3] = append(ids[3], x.ID)
		formacao = append(formacao, conteudo.TextoFormacao{Curso: x.Curso[cod]})
	}
	for _, x := range d.Idiomas {
		ids[4] = append(ids[4], x.ID)
		idiomas = append(idiomas, conteudo.TextoIdioma{Nome: x.Nome[cod], Nivel: x.Nivel[cod]})
	}
	var e [5]error
	a.Competencias, e[0] = mapa(ids[0], competencias)
	a.Experiencias, e[1] = mapa(ids[1], experiencias)
	a.Certificacoes, e[2] = mapa(ids[2], certificacoes)
	a.Formacao, e[3] = mapa(ids[3], formacao)
	a.Idiomas, e[4] = mapa(ids[4], idiomas)
	return a, errors.Join(e[:]...)
}

var cabecalhos = map[string]string{
	"comum.yaml": "# Fatos que não se traduzem. Editado por cv editar ou cv mcp.\n",
	"pt.yaml":    "# Textos em português do Brasil.\n",
	"en.yaml":    "# Texts in English.\n",
	"es.yaml":    "# Textos en español.\n",
}

// travar impede que a tela e o MCP, que são processos diferentes, gravem ao
// mesmo tempo. A trava é a própria pasta: não depende do ambiente de cada
// processo nem de como o caminho foi escrito.
func travar(pasta string) (func(), error) {
	f, err := os.Open(pasta)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		f.Close()
		return nil, err
	}
	return func() { f.Close() }, nil // fechar solta a trava
}

// conferirIdiomas recusa texto num idioma que não tem arquivo: seria
// descartado em silêncio.
func conferirIdiomas(d Documento, idiomas []string) error {
	var achar func(v reflect.Value) error
	achar = func(v reflect.Value) error {
		switch v.Kind() {
		case reflect.Map:
			for _, k := range v.MapKeys() {
				if !slices.Contains(idiomas, k.String()) {
					return fmt.Errorf("idioma desconhecido %q: use %s", k.String(), strings.Join(idiomas, ", "))
				}
			}
		case reflect.Struct:
			for i := range v.NumField() {
				if err := achar(v.Field(i)); err != nil {
					return err
				}
			}
		case reflect.Slice:
			for i := range v.Len() {
				if err := achar(v.Index(i)); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return achar(reflect.ValueOf(d))
}

// pendentes diz o que mudou em português sem mudar nos outros idiomas.
func pendentes(antes, depois Documento, idiomas []string) []string {
	var lista []string
	ver := func(onde string, a, b any) {
		va, vb := reflect.ValueOf(a), reflect.ValueOf(b)
		valor := func(v reflect.Value, cod string) any {
			x := v.MapIndex(reflect.ValueOf(cod))
			if !x.IsValid() {
				return nil
			}
			return x.Interface()
		}
		if reflect.DeepEqual(valor(va, "pt"), valor(vb, "pt")) {
			return
		}
		for _, cod := range idiomas {
			if cod != "pt" && reflect.DeepEqual(valor(va, cod), valor(vb, cod)) {
				lista = append(lista, fmt.Sprintf("%s: o português mudou e o %s não", onde, strings.ToUpper(cod)))
			}
		}
	}
	ver("título", antes.Titulo, depois.Titulo)
	ver("local", antes.Local, depois.Local)
	ver("perfil", antes.Perfil, depois.Perfil)
	porID := map[string]Experiencia{}
	for _, x := range antes.Experiencias {
		porID[x.ID] = x
	}
	for _, x := range depois.Experiencias {
		if a, ok := porID[x.ID]; ok {
			ver(x.Empresa+" (cargo)", a.Cargo, x.Cargo)
			ver(x.Empresa+" (itens)", a.Itens, x.Itens)
			ver(x.Empresa+" (local)", a.Local, x.Local)
		}
	}
	grupos := map[string]Competencia{}
	for _, x := range antes.Competencias {
		grupos[x.ID] = x
	}
	for _, x := range depois.Competencias {
		if a, ok := grupos[x.ID]; ok {
			ver("competência "+x.Nome["pt"], a.Nome, x.Nome)
			ver("competência "+x.Nome["pt"]+" (itens)", a.Itens, x.Itens)
		}
	}
	certificacoes := map[string]Texto{}
	for _, x := range antes.Certificacoes {
		certificacoes[x.ID] = x.Nome
	}
	for _, x := range depois.Certificacoes {
		if a, ok := certificacoes[x.ID]; ok {
			ver("certificação "+x.Nome["pt"], a, x.Nome)
		}
	}
	cursos := map[string]Texto{}
	for _, x := range antes.Formacao {
		cursos[x.ID] = x.Curso
	}
	for _, x := range depois.Formacao {
		if a, ok := cursos[x.ID]; ok {
			ver("formação "+x.Curso["pt"], a, x.Curso)
		}
	}
	linguas := map[string]Idioma{}
	for _, x := range antes.Idiomas {
		linguas[x.ID] = x
	}
	for _, x := range depois.Idiomas {
		if a, ok := linguas[x.ID]; ok {
			ver("idioma "+x.Nome["pt"], a.Nome, x.Nome)
			ver("nível de "+x.Nome["pt"], a.Nivel, x.Nivel)
		}
	}
	sort.Strings(lista)
	return slices.Compact(lista)
}

// Salvar valida o documento numa pasta temporária, com as mesmas regras da
// geração, e só então troca os arquivos. Devolve as traduções que ficaram para
// trás. versao vazia não confere se houve outra gravação no meio.
func Salvar(pasta string, d Documento, versao string) ([]string, error) {
	return SalvarCom(pasta, d, versao, Registro{})
}

// SalvarCom é o Salvar que também guarda a versão anterior no histórico.
func SalvarCom(pasta string, d Documento, versao string, registro Registro) ([]string, error) {
	destravar, err := travar(pasta)
	if err != nil {
		return nil, err
	}
	defer destravar()
	if versao != "" {
		atual, err := Versao(pasta)
		if err != nil {
			return nil, err
		}
		if atual != versao {
			return nil, ErrMudou
		}
	}
	antes, idiomas, err := Ler(pasta)
	if err != nil {
		return nil, err
	}
	if err := conferirIdiomas(d, idiomas); err != nil {
		return nil, err
	}
	completarIDs(&d)
	d.Ficticio = antes.Ficticio
	if err := ordem(d.Experiencias); err != nil {
		return nil, err
	}
	// mudou alguma coisa e a data não: passa a ser a de hoje
	mesmo, err := iguais(antes, d, idiomas)
	if err != nil {
		return nil, err
	}
	if mesmo && (d.Atualizado == antes.Atualizado || d.Atualizado == "") {
		return nil, nil
	}
	if d.Atualizado == antes.Atualizado || d.Atualizado == "" {
		d.Atualizado = time.Now().Format(time.DateOnly)
	}

	arquivos, err := serializar(d, idiomas)
	if err != nil {
		return nil, err
	}
	tmp, err := os.MkdirTemp("", "cv-editar-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	for nome, dados := range arquivos {
		if err := os.WriteFile(filepath.Join(tmp, nome), dados, 0o644); err != nil {
			return nil, err
		}
	}
	if err := site.Conferir(tmp); err != nil {
		return nil, errors.New(strings.ReplaceAll(err.Error(), tmp, pasta))
	}
	if err := registro.guardar(pasta); err != nil {
		return nil, fmt.Errorf("não consegui guardar a versão anterior, nada foi gravado: %w", err)
	}
	if err := trocar(pasta, arquivos); err != nil {
		return nil, err
	}
	return pendentes(antes, d, idiomas), nil
}

func serializar(d Documento, idiomas []string) (map[string][]byte, error) {
	arquivos := map[string][]byte{}
	grava := func(nome string, v any) error {
		dados, err := yaml.Dump(v, yaml.WithIndent(2), yaml.WithLineWidth(-1))
		arquivos[nome] = append([]byte(cabecalhos[nome]), dados...)
		return err
	}
	if err := grava("comum.yaml", comumDe(d)); err != nil {
		return nil, err
	}
	for _, cod := range idiomas {
		t, err := textosDe(d, cod)
		if err != nil {
			return nil, err
		}
		if err := grava(cod+".yaml", t); err != nil {
			return nil, err
		}
	}
	return arquivos, nil
}

// iguais compara pelo que seria gravado, sem a data.
func iguais(a, b Documento, idiomas []string) (bool, error) {
	a.Atualizado, b.Atualizado = "", ""
	x, err := serializar(a, idiomas)
	if err != nil {
		return false, err
	}
	y, err := serializar(b, idiomas)
	return reflect.DeepEqual(x, y), err
}

// trocar substitui os arquivos um a um e desfaz tudo se algum falhar.
func trocar(pasta string, arquivos map[string][]byte) (err error) {
	antigos := map[string][]byte{}
	for nome := range arquivos {
		dados, err := os.ReadFile(filepath.Join(pasta, nome))
		if err != nil {
			return err
		}
		antigos[nome] = dados
	}
	escrever := func(nome string, dados []byte) error {
		novo, err := os.CreateTemp(pasta, "."+nome+".*.novo")
		if err != nil {
			return err
		}
		defer os.Remove(novo.Name()) // não sobra nada se algo falhar
		_, err = novo.Write(dados)
		if err := errors.Join(err, novo.Chmod(0o644), novo.Close()); err != nil {
			return err
		}
		return os.Rename(novo.Name(), filepath.Join(pasta, nome))
	}
	var feitos []string
	for nome, dados := range arquivos {
		if err := escrever(nome, dados); err != nil {
			for _, f := range feitos {
				err = errors.Join(err, escrever(f, antigos[f]))
			}
			return err
		}
		feitos = append(feitos, nome)
	}
	return nil
}
