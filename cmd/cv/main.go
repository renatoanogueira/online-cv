// Comando cv gera e valida o site do currículo.
package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/renatoanogueira/curriculo-online-publico/internal/editor"
	"github.com/renatoanogueira/curriculo-online-publico/internal/site"
)

const (
	origem  = "conteudo"
	destino = "dist"

	portaDoEditor = 8766
)

func main() {
	if err := rodar(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "cv:", err)
		os.Exit(1)
	}
}

func rodar(args []string) error {
	uso := errors.New("uso: cv gerar [--sem-pdf] | cv validar [--sem-pdf] | cv privacidade | cv editar | cv mcp [pasta] | cv servir | cv gerador | cv aviso")
	if len(args) == 2 && args[1] == "--sem-pdf" && (args[0] == "gerar" || args[0] == "validar") {
		site.ComPDF = false
		args = args[:1]
	}
	if len(args) >= 1 && args[0] == "mcp" && len(args) <= 2 {
		// a pasta vem por argumento: o Claude abre o programa de outro lugar
		pasta := origem
		if len(args) == 2 {
			pasta = args[1]
		}
		return editor.MCP(pasta, os.Stdin, os.Stdout)
	}
	if len(args) != 1 {
		return uso
	}
	switch args[0] {
	case "servir":
		return servir()
	case "gerador":
		return gerador()
	case "aviso":
		return avisar()
	case "gerar":
		return site.Gerar(origem, destino)
	case "validar":
		return site.Validar(origem, destino)
	case "editar":
		return editor.Servir(origem, portaDoEditor)
	case "privacidade":
		// todos os arquivos da pasta atual, para o hook e o CI
		return site.Privacidade(origem, ".")
	default:
		return uso
	}
}
