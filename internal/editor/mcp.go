package editor

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"

	"github.com/renatoanogueira/curriculo-online-publico/internal/conteudo"
)

// MCP atende o Claude por stdio (JSON-RPC, uma mensagem por linha) com as
// mesmas regras da tela. Não há ferramenta de commit nem de publicação.
func MCP(pasta string, entrada io.Reader, saida io.Writer) error {
	ambiente := Ambiente{Pasta: pasta}
	linhas := bufio.NewScanner(entrada)
	linhas.Buffer(make([]byte, 64<<10), limite)
	enc := json.NewEncoder(saida)
	for linhas.Scan() {
		var m struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
			Params struct {
				ProtocolVersion string          `json:"protocolVersion"`
				Name            string          `json:"name"`
				Arguments       json.RawMessage `json:"arguments"`
			} `json:"params"`
		}
		resposta := map[string]any{"jsonrpc": "2.0"}
		if err := json.Unmarshal(linhas.Bytes(), &m); err != nil {
			resposta["id"], resposta["error"] = nil, map[string]any{"code": -32700, "message": "JSON inválido"}
		} else if m.ID == nil {
			continue // aviso: não se responde
		} else {
			resposta["id"] = m.ID
			switch m.Method {
			case "initialize":
				versao := m.Params.ProtocolVersion
				if versao == "" {
					versao = "2025-06-18"
				}
				resposta["result"] = map[string]any{
					"protocolVersion": versao,
					"capabilities":    map[string]any{"tools": map[string]any{}},
					"serverInfo":      map[string]any{"name": "curriculo", "version": "1"},
					"instructions":    instrucoes(ambiente),
				}
			case "ping":
				resposta["result"] = map[string]any{}
			case "tools/list":
				resposta["result"] = map[string]any{"tools": ambiente.ferramentas()}
			case "tools/call":
				texto, err := chamar(ambiente, m.Params.Name, m.Params.Arguments)
				if err != nil {
					texto = err.Error()
				}
				resposta["result"] = map[string]any{
					"content": []any{map[string]any{"type": "text", "text": texto}},
					"isError": err != nil,
				}
			default:
				resposta["error"] = map[string]any{"code": -32601, "message": "método desconhecido"}
			}
		}
		if err := enc.Encode(resposta); err != nil {
			return err
		}
	}
	return linhas.Err()
}

var secoes = []string{"links", "competencias", "experiencias", "certificacoes", "formacao", "idiomas"}

func ferramenta(nome, descricao string, obrigatorios []string, campos map[string]any) map[string]any {
	if campos == nil {
		campos = map[string]any{}
	}
	return map[string]any{"name": nome, "description": descricao, "inputSchema": map[string]any{
		"type": "object", "properties": campos, "required": append([]string{}, obrigatorios...), "additionalProperties": false,
	}}
}

var (
	campoSecao  = map[string]any{"type": "string", "enum": secoes}
	campoID     = map[string]any{"type": "string"}
	campoIdioma = map[string]any{"type": "string", "enum": conteudo.Codigos, "description": "Sem ele, pt."}
)

var ferramentas = []any{
	ferramenta("ler_curriculo", "Lê o currículo inteiro, com os três idiomas lado a lado e o id de cada bloco. O número do telefone só vem quando ele é publicado; senão, telefone.cadastrado diz se existe.", nil, nil),
	ferramenta("gravar_bloco", "Altera o bloco com o id dado, ou cria um bloco novo quando o id vem vazio ou ausente. Só os campos enviados mudam; dentro de um campo traduzível, só os idiomas enviados, e a lista de um idioma é substituída inteira. Bloco novo precisa de todos os campos obrigatórios e de todos os idiomas. O formato de cada seção está em bloco. Altere só o que o dono pediu e não invente fatos.",
		[]string{"secao", "bloco"}, map[string]any{"secao": campoSecao, "bloco": esquemaDoBloco()}),
	ferramenta("remover_bloco", "Remove um bloco, nos três idiomas.", []string{"secao", "id"},
		map[string]any{"secao": campoSecao, "id": campoID}),
	ferramenta("mover_bloco", "Muda a posição de um bloco (1 é o primeiro). Empregos ficam do mais recente para o mais antigo.", []string{"secao", "id", "posicao"},
		map[string]any{"secao": campoSecao, "id": campoID, "posicao": map[string]any{"type": "integer", "minimum": 1}}),
	ferramenta("gravar_campos", "Altera os campos fora de blocos. Só o que for enviado muda.", []string{"campos"},
		map[string]any{"campos": esquemaDosCampos()}),
}

// estrito recusa campo desconhecido: um nome errado não se perde em silêncio.
func estrito(dados []byte, destino any) error {
	dec := json.NewDecoder(bytes.NewReader(dados))
	dec.DisallowUnknownFields()
	if err := dec.Decode(destino); err != nil {
		return fmt.Errorf("argumentos inválidos: %w", err)
	}
	return nil
}

type argumentos struct {
	Secao   string          `json:"secao"`
	ID      string          `json:"id"`
	Posicao int             `json:"posicao"`
	Bloco   json.RawMessage `json:"bloco"`
	Campos  json.RawMessage `json:"campos"`
	Versao  string          `json:"versao"`
	Nome    string          `json:"nome"`
	Idioma  string          `json:"idioma"`
	Fonte   string          `json:"fonte"`
	Formato string          `json:"formato"`
}

// Ambiente diz onde estão os arquivos. Histórico e Fila só existem no
// servidor; sem eles, não há ferramenta de desfazer nem de publicar.
type Ambiente struct {
	Pasta, Historico, Fila string
}

func (a Ambiente) registro(quem string) Registro { return Registro{Pasta: a.Historico, Quem: quem} }

func (a Ambiente) ferramentas() []any {
	lista := slices.Clone(ferramentas)
	fontes, descricao := []string{"gravado"}, "O currículo completo em texto corrido, na ordem em que o recrutador o lê, num idioma. Serve para conferir conteúdo, ordem e datas. Não mostra quebra de página nem espaçamento."
	if a.Fila != "" {
		fontes = append(fontes, "publicado")
		descricao += " fonte: gravado (o padrão) ou publicado (o que está no ar), para comparar e achar regressão."
		lista = append(lista, ferramenta("ver_texto_do_pdf", "O texto extraído dos PDFs completos que estão no ar, com as páginas separadas: mostra o que um sistema de recrutamento lê, inclusive palavras coladas e onde a página quebra. O extrator junta palavra quebrada no hífen do fim de linha (e-commerce pode sair ecommerce): isso não é erro do currículo. Só existe depois de uma publicação.", nil,
			map[string]any{"idioma": campoIdioma, "formato": map[string]any{"type": "string", "enum": []string{"ats", "visual"}, "description": "Sem ele, ats (para sistemas de recrutamento)."}}))
	}
	lista = append(lista, ferramenta("ver_texto", descricao, nil,
		map[string]any{"idioma": campoIdioma, "fonte": map[string]any{"type": "string", "enum": fontes}}))
	if a.Historico != "" {
		lista = append(lista,
			ferramenta("historico", "Lista as versões guardadas do currículo, da mais nova para a mais velha.", nil, nil),
			ferramenta("restaurar", "Volta o conteúdo a uma versão do histórico (não publica).", []string{"nome"},
				map[string]any{"nome": map[string]any{"type": "string"}}))
	}
	if a.Fila != "" {
		lista = append(lista,
			ferramenta("ver_mudancas", "Mostra o que mudou em relação ao que está publicado, e a versão a passar para publicar.", nil, nil),
			ferramenta("publicar", "Põe no ar o conteúdo gravado. Use só quando o dono pedir, depois de mostrar a ele o resultado de ver_mudancas; passe a versao que veio de lá.", []string{"versao"},
				map[string]any{"versao": map[string]any{"type": "string"}}),
			ferramenta("estado_publicacao", "Diz se a publicação está na fila, gerando, no ar ou se falhou.", nil, nil))
	}
	return lista
}

// emJSON é o texto das respostas que são dados.
func emJSON(v any) (string, error) {
	dados, err := json.MarshalIndent(v, "", " ")
	return string(dados), err
}

// publicacao atende as ferramentas que não mexem em blocos.
func publicacao(amb Ambiente, nome string, a argumentos) (string, bool, error) {
	switch {
	case nome == "ver_texto":
		texto, err := verTexto(amb, a)
		return texto, true, err
	case nome == "ver_texto_do_pdf" && amb.Fila != "":
		texto, err := verTextoDoPDF(amb.Fila, a)
		return texto, true, err
	case nome == "historico" && amb.Historico != "":
		lista, err := Historico(amb.Historico)
		if err != nil {
			return "", true, err
		}
		texto, err := emJSON(lista[:min(30, len(lista))])
		return texto, true, err
	case nome == "restaurar" && amb.Historico != "":
		if err := Restaurar(amb.Pasta, a.Nome, amb.registro("claude")); err != nil {
			return "", true, err
		}
		return "versão restaurada no conteúdo (nada foi publicado)", true, nil
	case nome == "ver_mudancas" && amb.Fila != "":
		versao, lista, err := Mudancas(amb.Pasta, amb.Fila)
		if err != nil {
			return "", true, err
		}
		if err := ocultarTelefone(amb, lista); err != nil {
			return "", true, err
		}
		texto, err := emJSON(map[string]any{"versao": versao, "mudancas": lista})
		return texto, true, err
	case nome == "publicar" && amb.Fila != "":
		if err := Publicar(amb.Pasta, amb.Fila, a.Versao, "claude"); err != nil {
			return "", true, err
		}
		return "pedido de publicação na fila; confira com estado_publicacao", true, nil
	case nome == "estado_publicacao" && amb.Fila != "":
		e, err := LerEstado(amb.Fila)
		if err != nil {
			return "", true, err
		}
		texto, err := emJSON(e)
		return texto, true, err
	}
	return "", false, nil
}

func chamar(amb Ambiente, nome string, brutos json.RawMessage) (string, error) {
	pasta := amb.Pasta
	var a argumentos
	if len(brutos) > 0 {
		if err := estrito(brutos, &a); err != nil {
			return "", err
		}
	}
	if texto, atendida, err := publicacao(amb, nome, a); atendida {
		return texto, err
	}
	versao, err := Versao(pasta)
	if err != nil {
		return "", err
	}
	d, idiomas, err := Ler(pasta)
	if err != nil {
		return "", err
	}
	switch nome {
	case "ler_curriculo":
		dados, err := json.MarshalIndent(map[string]any{"idiomas": idiomas, "documento": paraLeitura(d)}, "", " ")
		return string(dados), err
	case "gravar_campos":
		c := struct {
			Nome       *string `json:"nome"`
			Email      *string `json:"email"`
			Atualizado *string `json:"atualizado"`
			Titulo     Texto   `json:"titulo"`
			Local      Texto   `json:"local"`
			Perfil     Texto   `json:"perfil"`
			// preenchido com o atual: o envio parcial não apaga o resto
			Telefone *conteudo.Telefone `json:"telefone"`
		}{Titulo: d.Titulo, Local: d.Local, Perfil: d.Perfil}
		// os mapas já vêm preenchidos: o envio só troca os idiomas que traz
		c.Titulo, c.Local, c.Perfil = copiaTexto(d.Titulo), copiaTexto(d.Local), copiaTexto(d.Perfil)
		telefone := d.Telefone
		c.Telefone = &telefone
		if err := estrito(a.Campos, &c); err != nil {
			return "", err
		}
		if c.Telefone != nil {
			d.Telefone = *c.Telefone
		}
		for destino, valor := range map[*string]*string{&d.Nome: c.Nome, &d.Email: c.Email, &d.Atualizado: c.Atualizado} {
			if valor != nil {
				*destino = *valor
			}
		}
		d.Titulo, d.Local, d.Perfil = c.Titulo, c.Local, c.Perfil
	case "gravar_bloco", "remover_bloco", "mover_bloco":
		if !slices.Contains(secoes, a.Secao) {
			return "", fmt.Errorf("secao tem de ser uma de %v", secoes)
		}
		if err := naSecao(&d, nome, a); err != nil {
			return "", err
		}
	default:
		return "", errors.New("ferramenta desconhecida")
	}
	avisos, err := SalvarCom(pasta, d, versao, amb.registro("claude"))
	if err != nil {
		return "", err
	}
	texto := "gravado (nada foi publicado)"
	if depois, err := Versao(pasta); err == nil && depois == versao {
		texto = "nada mudou: os valores já eram esses"
	}
	for _, aviso := range avisos {
		texto += "\nrever a tradução: " + aviso
	}
	return texto, nil
}

func copiaTexto(t Texto) Texto {
	c := Texto{}
	for k, v := range t {
		c[k] = v
	}
	return c
}

func naSecao(d *Documento, operacao string, a argumentos) error {
	switch a.Secao {
	case "links":
		return mexer(&d.Links, operacao, a, func(x *conteudo.Link) string { return x.ID }, nil)
	case "competencias":
		return mexer(&d.Competencias, operacao, a, func(x *Competencia) string { return x.ID }, nil)
	case "experiencias":
		return mexer(&d.Experiencias, operacao, a, func(x *Experiencia) string { return x.ID }, lugar)
	case "certificacoes":
		return mexer(&d.Certificacoes, operacao, a, func(x *Certificacao) string { return x.ID }, nil)
	case "formacao":
		return mexer(&d.Formacao, operacao, a, func(x *Formacao) string { return x.ID }, nil)
	default:
		return mexer(&d.Idiomas, operacao, a, func(x *Idioma) string { return x.ID }, nil)
	}
}

// lugar é onde entra um emprego novo: antes do primeiro que terminou antes.
func lugar(lista []Experiencia, novo Experiencia) int {
	for i := range lista {
		if ordem([]Experiencia{novo, lista[i]}) == nil {
			return i
		}
	}
	return len(lista)
}

func mexer[T any](lista *[]T, operacao string, a argumentos, id func(*T) string, onde func([]T, T) int) error {
	procurar := a.ID
	if operacao == "gravar_bloco" {
		var so struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(a.Bloco, &so); err != nil {
			return errors.New("bloco tem de ser um objeto")
		}
		procurar = so.ID
	}
	i := slices.IndexFunc(*lista, func(x T) bool { return procurar != "" && id(&x) == procurar })
	if i < 0 && (operacao != "gravar_bloco" || procurar != "") {
		return fmt.Errorf("não há bloco %q em %s", procurar, a.Secao)
	}
	if operacao == "mover_bloco" && a.Posicao < 1 {
		return errors.New("posicao é obrigatória, a partir de 1")
	}
	switch operacao {
	case "gravar_bloco":
		var x T
		if i >= 0 {
			x = (*lista)[i]
		}
		if err := estrito(a.Bloco, &x); err != nil {
			return err
		}
		switch {
		case i >= 0:
			(*lista)[i] = x
		case onde != nil:
			*lista = slices.Insert(*lista, onde(*lista, x), x)
		default:
			*lista = append(*lista, x)
		}
	case "remover_bloco":
		*lista = slices.Delete(*lista, i, i+1)
	case "mover_bloco":
		x := (*lista)[i]
		*lista = slices.Delete(*lista, i, i+1)
		*lista = slices.Insert(*lista, max(0, min(a.Posicao-1, len(*lista))), x)
	}
	return nil
}
