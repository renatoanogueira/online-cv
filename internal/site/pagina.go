package site

import (
	"slices"
	"strconv"
	"strings"

	"github.com/renatoanogueira/curriculo-online-publico/internal/conteudo"
)

// pagina é só o que o modelo mostra. O telefone só entra codificado, e só com
// a chave ligada.
type pagina struct {
	Lang                               string   // atributo lang da página
	Raiz                               string   // caminho até a raiz do site: "" ou "../"
	Linguas                            []lingua // vazio com um idioma só
	Nome, Titulo, Local, Email, Perfil string
	Telefone                           string // codificado; vazio: sem botão
	Rotulos                            conteudo.Rotulos
	Links                              []conteudo.Link
	Competencias                       []conteudo.TextoCompetencia
	Experiencias                       []emprego
	Certificacoes                      []certificacao
	Formacao                           []curso
	Idiomas                            []conteudo.TextoIdioma
	Atualizado                         data
	Eixo                               []marca
	PDF                                *opcoesPDF // nil: sem PDF, sem botão
}

// linguas diz, para cada idioma, o lang da página, a sigla e o nome dele.
var linguas = map[string]lingua{
	"pt": {Lang: "pt-BR", Sigla: "PT", Nome: "Português"},
	"en": {Lang: "en", Sigla: "EN", Nome: "English"},
	"es": {Lang: "es", Sigla: "ES", Nome: "Español"},
}

// lingua é um item da escolha de idioma.
type lingua struct {
	Lang, Sigla, Nome, Href string
	Atual                   bool
}

// endereco é a pasta da página de um idioma: o português fica na raiz.
func endereco(codigo string) string {
	if codigo == conteudo.Codigos[0] {
		return ""
	}
	return codigo + "/"
}

// escolha monta os links de um idioma para os demais.
func escolha(base *conteudo.Conteudo, atual, raiz string) []lingua {
	if len(base.Outros) == 0 {
		return nil
	}
	var lista []lingua
	for _, c := range base.Idiomas() {
		l := linguas[c.Codigo]
		l.Atual = c.Codigo == atual
		l.Href = raiz + endereco(c.Codigo)
		if l.Href == "" {
			l.Href = "./"
		}
		lista = append(lista, l)
	}
	return lista
}

// data leva o texto exibido e o valor de máquina de <time>.
type data struct{ Valor, Texto string }

type emprego struct {
	Cargo, Empresa, Local string
	Itens, Tecnologias    []string
	Inicio, Fim           data // Fim.Valor vazio: emprego atual
	Barra                 barra
}

type certificacao struct {
	Nome, Emissor string
	Data          data
}

type curso struct {
	Curso, Instituicao string
	Inicio, Fim        data
}

// montar junta os fatos e os textos, na ordem de comum.yaml. O conteúdo já
// chega validado.
func montar(c *conteudo.Conteudo) pagina {
	comum, pt := c.Comum, c.Textos
	quando := func(v string) data {
		if v == "" {
			return data{}
		}
		partes := strings.Split(v, "-")
		texto := partes[0]
		if len(partes) > 1 {
			mes, _ := strconv.Atoi(partes[1])
			texto = pt.Rotulos.Meses[mes-1] + " " + texto
		}
		if len(partes) > 2 {
			dia, _ := strconv.Atoi(partes[2])
			texto = strconv.Itoa(dia) + " " + texto
		}
		return data{Valor: v, Texto: texto}
	}
	p := pagina{
		Lang: linguas[c.Codigo].Lang,
		Nome: comum.Nome, Titulo: pt.Titulo, Local: pt.Local, Email: comum.Email,
		Perfil: pt.Perfil, Rotulos: pt.Rotulos, Links: comum.Links,
		Atualizado: quando(comum.Atualizado),
	}
	for _, b := range comum.Competencias {
		p.Competencias = append(p.Competencias, pt.Competencias[b.ID])
	}
	for _, e := range comum.Experiencias {
		t := pt.Experiencias[e.ID]
		fim := data{Texto: pt.Rotulos.Atual}
		if e.Fim != conteudo.Atual {
			fim = quando(e.Fim)
		}
		p.Experiencias = append(p.Experiencias, emprego{
			Cargo: t.Cargo, Empresa: e.Empresa, Local: t.Local, Itens: t.Itens, Tecnologias: e.Tecnologias,
			Inicio: quando(e.Inicio), Fim: fim,
		})
	}
	for _, x := range comum.Certificacoes {
		p.Certificacoes = append(p.Certificacoes, certificacao{
			Nome: pt.Certificacoes[x.ID].Nome, Emissor: x.Emissor, Data: quando(x.Data),
		})
	}
	for _, f := range comum.Formacao {
		p.Formacao = append(p.Formacao, curso{
			Curso: pt.Formacao[f.ID].Curso, Instituicao: f.Instituicao,
			Inicio: quando(f.Inicio), Fim: quando(f.Fim),
		})
	}
	for _, b := range comum.Idiomas {
		p.Idiomas = append(p.Idiomas, pt.Idiomas[b.ID])
	}
	if comum.Telefone.Publicar {
		p.Telefone = codificar(comum.Telefone.Numero)
	}
	p.Eixo = linhaDoTempo(comum, p.Experiencias)
	return p
}

// codificar escreve o número de trás para frente e com letras no lugar dos
// dígitos, para não ir em texto no HTML; pagina.js desfaz no clique. Não é
// segredo: só atrapalha a coleta simples.
func codificar(numero string) string {
	fora := map[rune]rune{'+': 'p', ' ': '_', '(': 'x', ')': 'y', '-': 'z'}
	r := []rune(numero)
	slices.Reverse(r)
	for i, c := range r {
		if c >= '0' && c <= '9' {
			r[i] = 'a' + c - '0'
		} else {
			r[i] = fora[c]
		}
	}
	return string(r)
}
