package editor

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/renatoanogueira/curriculo-online-publico/internal/site"
)

// A publicação passa por uma pasta (a fila), porque quem gera não tem rede:
//
//	fila/pedido/     pedido.json e, em conteudo/, a cópia da versão revisada
//	fila/gerando/    a mesma, enquanto o gerador trabalha
//	fila/publicado/  o conteúdo que está no ar
//	fila/textos.json o texto dos PDFs completos que estão no ar
//	fila/estado.json como foi a última publicação

// Estado é o que a tela e o Claude mostram sobre a publicação.
type Estado struct {
	Situacao string `json:"situacao"` // nunca, na fila, gerando, no ar, falhou
	Versao   string `json:"versao,omitempty"`
	Quem     string `json:"quem,omitempty"`
	Quando   string `json:"quando,omitempty"`
	Erro     string `json:"erro,omitempty"`
	Aviso    string `json:"aviso,omitempty"` // publicou, mas algo ficou faltando
}

type autor struct {
	Versao string `json:"versao"`
	Quem   string `json:"quem"`
}

// o pedido.json fica fora de conteudo/, que é o que a checagem de privacidade
// varre: o hash da versão pode parecer um telefone
const (
	arquivoDoPedido = "pedido.json"
	pastaDoPedido   = "conteudo"
)

// LerEstado diz em que pé está a publicação.
func LerEstado(fila string) (Estado, error) {
	for _, etapa := range []struct{ pasta, situacao string }{{"pedido", "na fila"}, {"gerando", "gerando"}} {
		if a, err := lerAutor(filepath.Join(fila, etapa.pasta)); err == nil {
			return Estado{Situacao: etapa.situacao, Versao: a.Versao, Quem: a.Quem}, nil
		}
	}
	dados, err := os.ReadFile(filepath.Join(fila, "estado.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return Estado{Situacao: "nunca"}, nil
	} else if err != nil {
		return Estado{}, err
	}
	var e Estado
	return e, json.Unmarshal(dados, &e)
}

func lerAutor(pasta string) (autor, error) {
	var a autor
	dados, err := os.ReadFile(filepath.Join(pasta, arquivoDoPedido))
	if err != nil {
		return a, err
	}
	return a, json.Unmarshal(dados, &a)
}

// Mudancas diz o que será diferente se publicar agora, e a versão a que isso
// se refere: é ela que Publicar pede.
func Mudancas(pasta, fila string) (string, []Mudanca, error) {
	versao, err := Versao(pasta)
	if err != nil {
		return "", nil, err
	}
	depois, _, err := Ler(pasta)
	if err != nil {
		return "", nil, err
	}
	var antes Documento
	publicado := filepath.Join(fila, "publicado")
	if _, err := os.Stat(publicado); err == nil {
		if antes, _, err = Ler(publicado); err != nil {
			return "", nil, err
		}
	}
	lista, err := mudancas(antes, depois)
	return versao, lista, err
}

// Publicar põe na fila a versão revisada. Recusa se o conteúdo mudou depois
// que ela foi vista.
func Publicar(pasta, fila, versao, quem string) error {
	destravar, err := travar(pasta)
	if err != nil {
		return err
	}
	defer destravar()
	atual, err := Versao(pasta)
	if err != nil {
		return err
	}
	if versao != atual {
		return ErrMudou
	}
	e, err := LerEstado(fila)
	if err != nil {
		return err
	}
	if e.Situacao == "na fila" || e.Situacao == "gerando" {
		return errors.New("já há uma publicação em andamento")
	}
	tmp := filepath.Join(fila, ".pedido-novo")
	if err := os.RemoveAll(tmp); err != nil {
		return err
	}
	if err := copiarConteudo(pasta, filepath.Join(tmp, pastaDoPedido)); err != nil {
		return err
	}
	dados, err := json.Marshal(autor{Versao: versao, Quem: quem})
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(tmp, arquivoDoPedido), dados, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(fila, "pedido"))
}

// extrairTextos é trocada no teste, para simular a falha.
var extrairTextos = guardarTextos

// Atender gera o que estiver na fila. Sem pedido, não faz nada. Falha na
// geração fica no estado, e o que está no ar não muda.
func Atender(fila, destino string) error {
	gerando := filepath.Join(fila, "gerando")
	// uma sobra de um gerador interrompido é refeita
	if _, err := os.Stat(gerando); errors.Is(err, fs.ErrNotExist) {
		if err := os.Rename(filepath.Join(fila, "pedido"), gerando); errors.Is(err, fs.ErrNotExist) {
			return nil
		} else if err != nil {
			return err
		}
	}
	a, err := lerAutor(gerando)
	if err != nil {
		return errors.Join(err, os.RemoveAll(gerando))
	}
	e := Estado{Situacao: "no ar", Versao: a.Versao, Quem: a.Quem}
	conteudo := filepath.Join(gerando, pastaDoPedido)
	falha := site.Gerar(conteudo, destino)
	if falha == nil {
		if err := guardarPublicado(conteudo, filepath.Join(fila, "publicado")); err != nil {
			falha = fmt.Errorf("o site novo está no ar, mas não consegui registrar o que foi publicado: %w", err)
			// o texto guardado é da versão anterior
			if err := os.Remove(filepath.Join(fila, arquivoDosTextos)); err != nil && !errors.Is(err, fs.ErrNotExist) {
				falha = errors.Join(falha, err)
			}
		}
	}
	// sem o texto, a publicação vale do mesmo jeito: só a revisão fica sem ele
	var semTextos error
	if falha == nil {
		if semTextos = extrairTextos(fila, a.Versao, conteudo, destino); semTextos != nil {
			e.Aviso = "publicado, mas sem o texto dos PDFs para revisão: " + semTextos.Error()
		}
	}
	if falha != nil {
		e.Situacao, e.Erro = "falhou", falha.Error()
	}
	e.Quando = time.Now().UTC().Format(time.RFC3339)
	dados, err := json.Marshal(e)
	if err != nil {
		return err
	}
	tmp := filepath.Join(fila, ".estado-novo")
	if err := os.WriteFile(tmp, dados, 0o644); err != nil {
		return err
	}
	// o estado primeiro: enquanto "gerando" existir, é ele que vale
	if err := os.Rename(tmp, filepath.Join(fila, "estado.json")); err != nil {
		return err
	}
	if err := os.RemoveAll(gerando); err != nil {
		return err
	}
	if falha != nil {
		return fmt.Errorf("publicação falhou: %w", falha)
	}
	if semTextos != nil {
		return fmt.Errorf("publicado, mas sem o texto dos PDFs para revisão: %w", semTextos)
	}
	return nil
}

// guardarPublicado troca a cópia do que está no ar, sem deixar um intervalo
// longo sem ela.
func guardarPublicado(conteudo, publicado string) error {
	novo := publicado + ".novo"
	if err := os.RemoveAll(novo); err != nil {
		return err
	}
	if err := copiarConteudo(conteudo, novo); err != nil {
		return err
	}
	if err := os.RemoveAll(publicado); err != nil {
		return err
	}
	return os.Rename(novo, publicado)
}
