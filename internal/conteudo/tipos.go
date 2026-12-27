// Package conteudo lê e valida a fonte única do currículo.
//
// comum.yaml guarda o que não se traduz; pt.yaml guarda os textos, ligados
// pelo id de cada bloco. O esquema é estrito e não tem campo de endereço.
package conteudo

import (
	"net/url"
	"strings"
)

// Conteudo é a fonte já validada.
type Conteudo struct {
	Comum  Comum
	Codigo string // idioma dos textos: pt, en ou es
	Textos Textos
	// Outros são os demais idiomas com arquivo de textos, só no de português.
	Outros []*Conteudo
}

// Codigos são os idiomas da interface; o primeiro é o obrigatório.
var Codigos = []string{"pt", "en", "es"}

// Idiomas devolve o português e depois os outros, na ordem de Codigos.
func (c *Conteudo) Idiomas() []*Conteudo {
	return append([]*Conteudo{c}, c.Outros...)
}

// Comum é o que vale para todos os idiomas.
type Comum struct {
	// Ficticio marca conteúdo de exemplo: dispensa a lista de termos proibidos.
	Ficticio bool `yaml:"ficticio,omitempty"`
	// Atualizado é a data que a página mostra, AAAA-MM-DD.
	Atualizado    string         `yaml:"atualizado"`
	Nome          string         `yaml:"nome"`
	Email         string         `yaml:"email"`
	Telefone      Telefone       `yaml:"telefone"`
	Links         []Link         `yaml:"links"`
	Competencias  []Bloco        `yaml:"competencias"`
	Experiencias  []Experiencia  `yaml:"experiencias"`
	Certificacoes []Certificacao `yaml:"certificacoes"`
	Formacao      []Formacao     `yaml:"formacao"`
	Idiomas       []Bloco        `yaml:"idiomas"`
}

// Telefone só sai nas saídas quando Publicar é verdadeiro; sem o campo, fica
// desligado.
type Telefone struct {
	Numero   string `yaml:"numero" json:"numero"`
	Publicar bool   `yaml:"publicar" json:"publicar"`
}

type Link struct {
	ID   string `yaml:"id" json:"id"`
	Nome string `yaml:"nome" json:"nome"`
	URL  string `yaml:"url" json:"url"`
}

// servicos são os que têm ícone próprio na página.
var servicos = map[string]string{
	"linkedin.com": "linkedin", "github.com": "github", "gitlab.com": "gitlab",
	"youtube.com": "youtube", "youtu.be": "youtube", "instagram.com": "instagram",
}

// Icone diz qual ícone o link usa, pelo domínio do endereço. Vazio: serviço
// sem ícone próprio, e a página mostra o nome.
func (l Link) Icone() string {
	u, err := url.Parse(l.URL)
	if err != nil {
		return ""
	}
	return servicos[strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")]
}

// Bloco é um item cujo conteúdo é todo texto traduzível.
type Bloco struct {
	ID string `yaml:"id"`
}

// Datas em AAAA ou AAAA-MM. No emprego, fim é obrigatório: data ou "atual".
// Atual é o valor de fim do emprego em curso.
const Atual = "atual"

type Experiencia struct {
	ID      string `yaml:"id"`
	Empresa string `yaml:"empresa"`
	Inicio  string `yaml:"inicio"`
	Fim     string `yaml:"fim"`
	// Tecnologias não se traduzem; opcionais.
	Tecnologias []string `yaml:"tecnologias,omitempty"`
}

type Certificacao struct {
	ID      string `yaml:"id"`
	Emissor string `yaml:"emissor,omitempty"`
	Data    string `yaml:"data,omitempty"`
}

type Formacao struct {
	ID          string `yaml:"id"`
	Instituicao string `yaml:"instituicao"`
	Inicio      string `yaml:"inicio"`
	Fim         string `yaml:"fim,omitempty"`
}

// Textos é o conteúdo de um idioma.
type Textos struct {
	Titulo        string                       `yaml:"titulo"`
	Local         string                       `yaml:"local"`
	Perfil        string                       `yaml:"perfil"`
	Rotulos       Rotulos                      `yaml:"-"` // do programa: templates/rotulos
	Competencias  map[string]TextoCompetencia  `yaml:"competencias"`
	Experiencias  map[string]TextoExperiencia  `yaml:"experiencias"`
	Certificacoes map[string]TextoCertificacao `yaml:"certificacoes"`
	Formacao      map[string]TextoFormacao     `yaml:"formacao"`
	Idiomas       map[string]TextoIdioma       `yaml:"idiomas"`
}

// Rotulos são os textos da interface; todos são obrigatórios. Moram no
// programa (templates/rotulos), não no conteúdo que o dono edita.
type Rotulos struct {
	Perfil        string `yaml:"perfil"`
	Competencias  string `yaml:"competencias"`
	Experiencia   string `yaml:"experiencia"`
	Certificacoes string `yaml:"certificacoes"`
	Formacao      string `yaml:"formacao"`
	Idiomas       string `yaml:"idiomas"`
	Atual         string `yaml:"atual"`
	Contato       string `yaml:"contato"`
	Atualizado    string `yaml:"atualizado"`
	Periodo       string `yaml:"periodo"` // lidos por leitor de tela antes das datas
	Emissao       string `yaml:"emissao"`
	LinhaDoTempo  string `yaml:"linha_do_tempo"`
	AtivarClaro   string `yaml:"ativar_claro"` // nome do botão de tema
	AtivarEscuro  string `yaml:"ativar_escuro"`
	// MostrarTelefone é o texto do botão que revela o número.
	MostrarTelefone string `yaml:"mostrar_telefone"`
	// Secoes nomeia o índice lateral.
	Secoes string `yaml:"secoes"`
	// Pedido de atualização: botão, janela e o e-mail que ela prepara.
	PedirAtualizacao string `yaml:"pedir_atualizacao"`
	PedidoExplica    string `yaml:"pedido_explica"`
	PedidoDados      string `yaml:"pedido_dados"` // para que servem o nome e o e-mail
	PedidoEmail      string `yaml:"pedido_email"`
	PedidoEnviar     string `yaml:"pedido_enviar"`
	Fechar           string `yaml:"fechar"`
	PedidoNome       string `yaml:"pedido_nome"`
	PedidoSemEnvio   string `yaml:"pedido_sem_envio"`
	PedidoEnviado    string `yaml:"pedido_enviado"`
	// Janelas de baixar o PDF e de compartilhar.
	BaixarPDF    string `yaml:"baixar_pdf"`
	PDFFormato   string `yaml:"pdf_formato"`
	PDFVisual    string `yaml:"pdf_visual"`
	PDFSistemas  string `yaml:"pdf_sistemas"`
	PDFIncluir   string `yaml:"pdf_incluir"`
	PDFAnos      string `yaml:"pdf_anos"`
	PDFEmpregos  string `yaml:"pdf_empregos"`
	PDFCompleto  string `yaml:"pdf_completo"`
	PDFBaixar    string `yaml:"pdf_baixar"`
	Compartilhar string `yaml:"compartilhar"`
	CopiarLink   string `yaml:"copiar_link"`
	LinkCopiado  string `yaml:"link_copiado"`
	CopiaFalhou  string `yaml:"copia_falhou"`
	Email        string `yaml:"email"`
	Idioma       string `yaml:"idioma"` // nome da escolha de idioma
	// Palavras dos nomes dos PDFs recortados.
	ArquivoUltimos  string   `yaml:"arquivo_ultimos"`
	ArquivoAnos     string   `yaml:"arquivo_anos"`
	ArquivoEmpregos string   `yaml:"arquivo_empregos"`
	Meses           []string `yaml:"meses"` // abreviados, de janeiro a dezembro
}

type TextoCompetencia struct {
	Nome  string   `yaml:"nome"`
	Itens []string `yaml:"itens"`
}

type TextoExperiencia struct {
	Cargo string   `yaml:"cargo"`
	Local string   `yaml:"local,omitempty"`
	Itens []string `yaml:"itens"`
}

type TextoCertificacao struct {
	Nome string `yaml:"nome"`
}

type TextoFormacao struct {
	Curso string `yaml:"curso"`
}

type TextoIdioma struct {
	Nome  string `yaml:"nome"`
	Nivel string `yaml:"nivel"`
}
