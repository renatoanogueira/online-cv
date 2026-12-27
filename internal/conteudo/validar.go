package conteudo

import (
	"errors"
	"fmt"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
)

var (
	formatoData     = regexp.MustCompile(`^\d{4}(-(0[1-9]|1[0-2]))?$`)
	formatoTelefone = regexp.MustCompile(`^\+?[0-9 ()-]+$`)
	formatoEmail    = regexp.MustCompile(`^[^\s@?&%<>"]+@[^\s@?&%<>"]+$`)
)

type problemas []error

func (p *problemas) add(formato string, args ...any) {
	*p = append(*p, fmt.Errorf(formato, args...))
}

func (p *problemas) obrigatorio(onde, valor string) {
	if strings.TrimSpace(valor) == "" {
		p.add("%s: obrigatório", onde)
	}
}

func (p *problemas) itens(onde string, itens []string) {
	for i, item := range itens {
		p.obrigatorio(fmt.Sprintf("%s.itens[%d]", onde, i), item)
	}
}

// periodo confere as datas. Se um dos lados só tem o ano, compara só o ano.
func (p *problemas) periodo(onde, inicio, fim string) {
	if !formatoData.MatchString(inicio) {
		p.add("%s.inicio: use AAAA ou AAAA-MM", onde)
		return
	}
	if fim == "" {
		return
	}
	if !formatoData.MatchString(fim) {
		p.add("%s.fim: use AAAA ou AAAA-MM", onde)
		return
	}
	n := min(len(inicio), len(fim))
	if fim[:n] < inicio[:n] {
		p.add("%s: fim antes do início", onde)
	}
}

// ids exige ids preenchidos e únicos dentro da seção. Devolve um por bloco, na
// ordem do arquivo, vazio onde o id não vale, para a posição não mudar.
func ids[T any](p *problemas, secao string, blocos []T, id func(T) string) []string {
	var lista []string
	for i, b := range blocos {
		v := id(b)
		switch {
		case strings.TrimSpace(v) == "":
			p.add("comum.%s[%d].id: obrigatório", secao, i)
			v = ""
		case slices.Contains(lista, v):
			p.add("comum.%s: id repetido", bloco(secao, i))
			v = ""
		}
		lista = append(lista, v)
	}
	return lista
}

// ligar confere que cada bloco tem texto e que não sobra texto sem bloco. Os
// blocos vêm na ordem de comum.yaml.
func ligar[T any](p *problemas, idioma, secao string, blocos []string, textos map[string]T, conferir func(onde string, t T)) {
	for i, id := range blocos {
		if id == "" {
			continue
		}
		t, ok := textos[id]
		if !ok {
			p.add("%s.%s: falta o texto do bloco comum.%s", idioma, secao, bloco(secao, i))
			continue
		}
		conferir(idioma+"."+bloco(secao, i), t)
	}
	sobras := 0
	for id := range maps.Keys(textos) {
		if !slices.Contains(blocos, id) {
			sobras++
		}
	}
	if sobras > 0 {
		p.add("%s.%s: %d texto(s) sem bloco em comum.yaml", idioma, secao, sobras)
	}
}

func validar(c *Conteudo) error {
	var p problemas
	comum, pt := c.Comum, c.Textos
	i := c.Codigo // começo das mensagens

	p.obrigatorio("comum.nome", comum.Nome)
	p.obrigatorio("comum.email", comum.Email)
	if comum.Email != "" && !formatoEmail.MatchString(comum.Email) {
		p.add("comum.email: endereço inválido")
	}
	if _, err := time.Parse(time.DateOnly, comum.Atualizado); err != nil {
		p.add("comum.atualizado: use AAAA-MM-DD")
	}
	if n := comum.Telefone.Numero; n != "" && (!formatoTelefone.MatchString(n) || len(soDigitos(n)) < 9) {
		p.add("comum.telefone.numero: use ao menos 9 dígitos, com +, espaços, parênteses ou hífens")
	}
	if comum.Telefone.Publicar {
		p.obrigatorio("comum.telefone.numero", comum.Telefone.Numero)
	}
	if comum.Ficticio && !strings.HasSuffix(comum.Email, "@example.com") {
		p.add("comum.ficticio: só vale com e-mail @example.com; tire a marca no conteúdo real")
	}

	ids(&p, "links", comum.Links, func(l Link) string { return l.ID })
	for i, l := range comum.Links {
		onde := "comum." + bloco("links", i)
		p.obrigatorio(onde+".nome", l.Nome)
		if u, err := url.Parse(l.URL); err != nil || u.Scheme != "https" || u.Host == "" {
			p.add("%s.url: use um endereço https", onde)
		}
	}

	p.obrigatorio(i+".titulo", pt.Titulo)
	p.obrigatorio(i+".local", pt.Local)
	p.obrigatorio(i+".perfil", pt.Perfil)
	r := pt.Rotulos
	p.obrigatorio(i+".rotulos.perfil", r.Perfil)
	p.obrigatorio(i+".rotulos.competencias", r.Competencias)
	p.obrigatorio(i+".rotulos.experiencia", r.Experiencia)
	p.obrigatorio(i+".rotulos.certificacoes", r.Certificacoes)
	p.obrigatorio(i+".rotulos.formacao", r.Formacao)
	p.obrigatorio(i+".rotulos.idiomas", r.Idiomas)
	p.obrigatorio(i+".rotulos.atual", r.Atual)
	p.obrigatorio(i+".rotulos.contato", r.Contato)
	p.obrigatorio(i+".rotulos.atualizado", r.Atualizado)
	p.obrigatorio(i+".rotulos.periodo", r.Periodo)
	p.obrigatorio(i+".rotulos.emissao", r.Emissao)
	p.obrigatorio(i+".rotulos.linha_do_tempo", r.LinhaDoTempo)
	p.obrigatorio(i+".rotulos.ativar_claro", r.AtivarClaro)
	p.obrigatorio(i+".rotulos.ativar_escuro", r.AtivarEscuro)
	p.obrigatorio(i+".rotulos.mostrar_telefone", r.MostrarTelefone)
	p.obrigatorio(i+".rotulos.secoes", r.Secoes)
	p.obrigatorio(i+".rotulos.pedir_atualizacao", r.PedirAtualizacao)
	p.obrigatorio(i+".rotulos.pedido_explica", r.PedidoExplica)
	p.obrigatorio(i+".rotulos.pedido_dados", r.PedidoDados)
	p.obrigatorio(i+".rotulos.pedido_email", r.PedidoEmail)
	p.obrigatorio(i+".rotulos.pedido_enviar", r.PedidoEnviar)
	p.obrigatorio(i+".rotulos.fechar", r.Fechar)
	p.obrigatorio(i+".rotulos.pedido_nome", r.PedidoNome)
	p.obrigatorio(i+".rotulos.pedido_sem_envio", r.PedidoSemEnvio)
	p.obrigatorio(i+".rotulos.pedido_enviado", r.PedidoEnviado)
	p.obrigatorio(i+".rotulos.baixar_pdf", r.BaixarPDF)
	p.obrigatorio(i+".rotulos.pdf_formato", r.PDFFormato)
	p.obrigatorio(i+".rotulos.pdf_visual", r.PDFVisual)
	p.obrigatorio(i+".rotulos.pdf_sistemas", r.PDFSistemas)
	p.obrigatorio(i+".rotulos.pdf_incluir", r.PDFIncluir)
	p.obrigatorio(i+".rotulos.pdf_anos", r.PDFAnos)
	p.obrigatorio(i+".rotulos.pdf_empregos", r.PDFEmpregos)
	p.obrigatorio(i+".rotulos.pdf_completo", r.PDFCompleto)
	p.obrigatorio(i+".rotulos.pdf_baixar", r.PDFBaixar)
	p.obrigatorio(i+".rotulos.compartilhar", r.Compartilhar)
	p.obrigatorio(i+".rotulos.copiar_link", r.CopiarLink)
	p.obrigatorio(i+".rotulos.link_copiado", r.LinkCopiado)
	p.obrigatorio(i+".rotulos.copia_falhou", r.CopiaFalhou)
	p.obrigatorio(i+".rotulos.email", r.Email)
	p.obrigatorio(i+".rotulos.idioma", r.Idioma)
	p.obrigatorio(i+".rotulos.arquivo_ultimos", r.ArquivoUltimos)
	p.obrigatorio(i+".rotulos.arquivo_anos", r.ArquivoAnos)
	p.obrigatorio(i+".rotulos.arquivo_empregos", r.ArquivoEmpregos)
	if len(r.Meses) != 12 {
		p.add("%s.rotulos.meses: são 12, de janeiro a dezembro", i)
	}
	for j, m := range r.Meses {
		p.obrigatorio(fmt.Sprintf("%s.rotulos.meses[%d]", c.Codigo, j), m)
	}

	blocoID := func(b Bloco) string { return b.ID }

	ligar(&p, i, "competencias", ids(&p, "competencias", comum.Competencias, blocoID), pt.Competencias,
		func(onde string, t TextoCompetencia) {
			p.obrigatorio(onde+".nome", t.Nome)
			if len(t.Itens) == 0 {
				p.add("%s.itens: obrigatório", onde)
			}
			p.itens(onde, t.Itens)
		})

	if len(comum.Experiencias) == 0 {
		p.add("comum.experiencias: obrigatório ao menos um emprego")
	}
	for i, e := range comum.Experiencias {
		onde := "comum." + bloco("experiencias", i)
		p.obrigatorio(onde+".empresa", e.Empresa)
		fim := e.Fim
		switch fim {
		case "":
			p.add("%s.fim: obrigatório (data ou %q)", onde, Atual)
		case Atual:
			fim = ""
		}
		p.periodo(onde, e.Inicio, fim)
		for j, nome := range e.Tecnologias {
			p.obrigatorio(fmt.Sprintf("%s.tecnologias[%d]", onde, j), nome)
		}
	}
	ligar(&p, i, "experiencias", ids(&p, "experiencias", comum.Experiencias, func(e Experiencia) string { return e.ID }), pt.Experiencias,
		func(onde string, t TextoExperiencia) {
			p.obrigatorio(onde+".cargo", t.Cargo)
			if len(t.Itens) == 0 {
				p.add("%s.itens: obrigatório", onde)
			}
			p.itens(onde, t.Itens)
		})

	for i, x := range comum.Certificacoes {
		if x.Data != "" && !formatoData.MatchString(x.Data) {
			p.add("comum.%s.data: use AAAA ou AAAA-MM", bloco("certificacoes", i))
		}
	}
	ligar(&p, i, "certificacoes", ids(&p, "certificacoes", comum.Certificacoes, func(x Certificacao) string { return x.ID }), pt.Certificacoes,
		func(onde string, t TextoCertificacao) { p.obrigatorio(onde+".nome", t.Nome) })

	for i, f := range comum.Formacao {
		onde := "comum." + bloco("formacao", i)
		p.obrigatorio(onde+".instituicao", f.Instituicao)
		p.periodo(onde, f.Inicio, f.Fim)
	}
	ligar(&p, i, "formacao", ids(&p, "formacao", comum.Formacao, func(f Formacao) string { return f.ID }), pt.Formacao,
		func(onde string, t TextoFormacao) { p.obrigatorio(onde+".curso", t.Curso) })

	ligar(&p, i, "idiomas", ids(&p, "idiomas", comum.Idiomas, blocoID), pt.Idiomas,
		func(onde string, t TextoIdioma) {
			p.obrigatorio(onde+".nome", t.Nome)
			p.obrigatorio(onde+".nivel", t.Nivel)
		})

	return errors.Join(p...)
}

func soDigitos(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, s)
}
