package editor

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"github.com/renatoanogueira/curriculo-online-publico/internal/conteudo"
	"github.com/renatoanogueira/curriculo-online-publico/internal/site"
)

// O que o MCP diz a quem revisa o currículo só por ele.

// instrucoes vai no initialize; sem fila (MCP local) não há publicação.
func instrucoes(amb Ambiente) string {
	texto := "Currículo em três idiomas (pt, en, es). Para revisar: ler_curriculo traz os dados por campo, e ver_texto, o currículo como o recrutador lê. " +
		"Ao alterar, mantenha os três idiomas dizendo o mesmo. Não invente fatos, números nem datas: o que faltar, pergunte ao dono. " +
		"Altere só o que ele pediu. Depois de gravar, confira com ver_texto."
	if amb.Fila == "" {
		return texto
	}
	return texto + " Gravar não publica. Ordem: gravar, ver_texto, ver_mudancas, mostrar ao dono e esperar o OK, publicar, " +
		"estado_publicacao até \"no ar\" e conferir com ver_texto_do_pdf. Para achar regressão, compare ver_texto com fonte publicado e gravado."
}

type telefoneLido struct {
	Numero     string `json:"numero,omitempty"`
	Publicar   bool   `json:"publicar"`
	Cadastrado bool   `json:"cadastrado"`
}

// paraLeitura mostra o número só quando ele já é público. Nunca põe um texto
// no lugar do número: quem lê poderia gravá-lo de volta.
func paraLeitura(d Documento) any {
	t := telefoneLido{Publicar: d.Telefone.Publicar, Cadastrado: d.Telefone.Numero != ""}
	if t.Publicar {
		t.Numero = d.Telefone.Numero
	}
	// o campo de fora, menos fundo, vale no lugar do que está em Documento
	return struct {
		Documento
		Telefone telefoneLido `json:"telefone"`
	}{d, t}
}

// ocultarTelefone deixa passar só número que é público: o de antes pelo que
// está no ar, o de depois pelo que está gravado.
func ocultarTelefone(amb Ambiente, lista []Mudanca) error {
	gravado, _, err := Ler(amb.Pasta)
	if err != nil {
		return err
	}
	publicado := filepath.Join(amb.Fila, "publicado")
	var noAr Documento
	if _, err := os.Stat(publicado); err == nil {
		if noAr, _, err = Ler(publicado); err != nil {
			return err
		}
	}
	for i := range lista {
		if !strings.HasPrefix(lista[i].Onde, "telefone / numero") {
			continue
		}
		if !noAr.Telefone.Publicar && lista[i].Antes != "" {
			lista[i].Antes = "(oculto)"
		}
		if !gravado.Telefone.Publicar {
			lista[i].Depois = "(mudou)"
		}
	}
	return nil
}

func idiomaPedido(codigo string) (string, error) {
	if codigo == "" {
		return conteudo.Codigos[0], nil
	}
	if !slices.Contains(conteudo.Codigos, codigo) {
		return "", fmt.Errorf("idioma desconhecido %q: use %s", codigo, strings.Join(conteudo.Codigos, ", "))
	}
	return codigo, nil
}

func verTexto(amb Ambiente, a argumentos) (string, error) {
	idioma, err := idiomaPedido(a.Idioma)
	if err != nil {
		return "", err
	}
	pasta := amb.Pasta
	switch {
	case a.Fonte == "" || a.Fonte == "gravado":
	case a.Fonte == "publicado" && amb.Fila != "":
		pasta = filepath.Join(amb.Fila, "publicado")
		if _, err := os.Stat(pasta); errors.Is(err, fs.ErrNotExist) {
			return "", errors.New("ainda não há publicação registrada")
		}
	default:
		return "", fmt.Errorf("fonte desconhecida %q", a.Fonte)
	}
	return site.Texto(pasta, idioma)
}

// textosDosPDFs é o que o gerador deixa na fila, que não é pública.
type textosDosPDFs struct {
	Versao string                       `json:"versao"`
	Textos map[string]map[string]string `json:"textos"` // idioma -> formato
}

const arquivoDosTextos = "textos.json"

func verTextoDoPDF(fila string, a argumentos) (string, error) {
	idioma, err := idiomaPedido(a.Idioma)
	if err != nil {
		return "", err
	}
	formato := a.Formato
	if formato == "" {
		formato = "ats"
	}
	if formato != "ats" && formato != "visual" {
		return "", fmt.Errorf("formato %q: use ats ou visual", formato)
	}
	semTexto := errors.New("o texto dos PDFs ainda não está disponível: ele é guardado a cada publicação")
	dados, err := os.ReadFile(filepath.Join(fila, arquivoDosTextos))
	if errors.Is(err, fs.ErrNotExist) {
		return "", semTexto
	} else if err != nil {
		return "", err
	}
	var t textosDosPDFs
	if err := json.Unmarshal(dados, &t); err != nil {
		return "", err
	}
	texto, ok := t.Textos[idioma][formato]
	if !ok {
		return "", semTexto
	}
	return fmt.Sprintf("versao publicada: %s\n\n%s", t.Versao, texto), nil
}

// guardarTextos troca o texto dos PDFs pelo da publicação que acabou de sair.
// O antigo sai antes: melhor nenhum texto que o de outra versão.
func guardarTextos(fila, versao, conteudoDir, destino string) error {
	final := filepath.Join(fila, arquivoDosTextos)
	if err := os.Remove(final); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if !site.ComPDF {
		return nil
	}
	textos, err := site.TextosDosPDFs(conteudoDir, destino)
	if err != nil {
		return err
	}
	dados, err := json.Marshal(textosDosPDFs{Versao: versao, Textos: textos})
	if err != nil {
		return err
	}
	tmp := filepath.Join(fila, ".textos-novo")
	if err := os.WriteFile(tmp, dados, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, final)
}

// Os esquemas saem das próprias structs, para não ficarem para trás.

var dicas = map[string]string{
	"id":          "vazio ou ausente cria um bloco novo",
	"inicio":      "AAAA ou AAAA-MM",
	"fim":         "AAAA ou AAAA-MM; obrigatório no emprego, onde aceita \"atual\"; opcional na formação",
	"data":        "AAAA ou AAAA-MM; opcional",
	"emissor":     "opcional",
	"url":         "endereço https",
	"tecnologias": "não se traduzem; opcional",
	"itens":       "ao menos um; o mesmo número de itens em todos os idiomas, então acrescente nos três juntos",
	"local":       "opcional",
	"nivel":       "A1 a C2, ou Nativo (em inglês, Native)",
	"atualizado":  "AAAA-MM-DD; sem enviar, vira a data de hoje quando algo muda",
}

func porIdioma(valor map[string]any) map[string]any {
	campos := map[string]any{}
	for _, c := range conteudo.Codigos {
		campos[c] = valor
	}
	return map[string]any{"type": "object", "properties": campos, "additionalProperties": false}
}

func esquema(t reflect.Type) map[string]any {
	texto := map[string]any{"type": "string"}
	lista := map[string]any{"type": "array", "items": texto}
	switch {
	case t == reflect.TypeFor[Texto]():
		return porIdioma(texto)
	case t == reflect.TypeFor[Linhas]():
		return porIdioma(lista)
	case t.Kind() == reflect.Slice:
		return map[string]any{"type": "array", "items": texto}
	case t.Kind() == reflect.Bool:
		return map[string]any{"type": "boolean"}
	case t.Kind() == reflect.Struct:
		campos := map[string]any{}
		for i := range t.NumField() {
			nome, _, _ := strings.Cut(t.Field(i).Tag.Get("json"), ",")
			c := esquema(t.Field(i).Type)
			if d := dicas[nome]; d != "" {
				c["description"] = d
			}
			campos[nome] = c
		}
		return map[string]any{"type": "object", "properties": campos, "additionalProperties": false}
	default:
		return map[string]any{"type": "string"}
	}
}

// tiposDasSecoes segue a ordem de secoes.
var tiposDasSecoes = []reflect.Type{
	reflect.TypeFor[conteudo.Link](), reflect.TypeFor[Competencia](), reflect.TypeFor[Experiencia](),
	reflect.TypeFor[Certificacao](), reflect.TypeFor[Formacao](), reflect.TypeFor[Idioma](),
}

// esquemaDoBloco dá um formato por seção. Nenhum campo é obrigatório no
// esquema porque a alteração é parcial.
func esquemaDoBloco() map[string]any {
	var variantes []any
	for i, t := range tiposDasSecoes {
		v := esquema(t)
		v["title"] = secoes[i]
		variantes = append(variantes, v)
	}
	return map[string]any{"type": "object", "description": "Os campos do bloco, conforme a secao.", "anyOf": variantes}
}

func esquemaDosCampos() map[string]any {
	texto := func(nome string) map[string]any {
		c := map[string]any{"type": "string"}
		if d := dicas[nome]; d != "" {
			c["description"] = d
		}
		return c
	}
	traduzivel := porIdioma(map[string]any{"type": "string"})
	telefone := esquema(reflect.TypeFor[conteudo.Telefone]())
	telefone["description"] = "publicar decide se o número aparece na página e nos PDFs: só mude a pedido do dono"
	return map[string]any{"type": "object", "additionalProperties": false, "properties": map[string]any{
		"nome": texto("nome"), "email": texto("email"), "atualizado": texto("atualizado"),
		"titulo": traduzivel, "local": traduzivel, "perfil": traduzivel, "telefone": telefone,
	}}
}
