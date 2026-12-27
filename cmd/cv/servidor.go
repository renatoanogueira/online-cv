package main

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/renatoanogueira/curriculo-online-publico/internal/aviso"
	"github.com/renatoanogueira/curriculo-online-publico/internal/editor"
)

// Os três programas do servidor, configurados pelo ambiente.

func ambiente(nome, padrao string) string {
	if v := os.Getenv(nome); v != "" {
		return v
	}
	return padrao
}

func servir() error {
	return editor.ServirRemoto(editor.Remoto{
		Ambiente: editor.Ambiente{
			Pasta:     ambiente("CV_CONTEUDO", "/dados/conteudo"),
			Historico: ambiente("CV_HISTORICO", "/dados/historico"),
			Fila:      ambiente("CV_FILA", "/fila"),
		},
		Escuta:   ambiente("CV_ESCUTA", ":8080"),
		HostSite: os.Getenv("CV_HOST"),
		Host:     os.Getenv("CV_HOST_EDITOR"),
		Usuario:  os.Getenv("CV_USUARIO"),
		Senha:    os.Getenv("CV_SENHA"),
		Chave:    os.Getenv("CV_CHAVE_MCP"),
	})
}

// gerador não usa rede: só olha a fila e gera o que foi pedido.
func gerador() error {
	fila := ambiente("CV_FILA", "/fila")
	destino := filepath.Join(ambiente("CV_PUBLICO", "/publico"), "dist")
	for {
		if err := editor.Atender(fila, destino); err != nil {
			fmt.Fprintln(os.Stderr, "gerador:", err)
		}
		time.Sleep(3 * time.Second)
	}
}

func avisar() error {
	s, err := aviso.Novo(aviso.Config{
		URL:          os.Getenv("CHAT_BOT_URL"),
		Token:        os.Getenv("CHAT_BOT_TOKEN"),
		Rotulo:       os.Getenv("CHAT_LABEL"),
		Origem:       os.Getenv("CV_ORIGEM"),
		Avisado:      ambiente("CV_AVISADO", "/estado/avisado"),
		EstadoDaFila: filepath.Join(ambiente("CV_FILA", "/fila"), "estado.json"),
	}, editor.Cliente)
	if err != nil {
		return err
	}
	go s.VigiarPublicacoes(10 * time.Second)
	escuta := ambiente("CV_ESCUTA", ":8080")
	fmt.Println("aviso em", escuta)
	return (&http.Server{Addr: escuta, Handler: s, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second}).ListenAndServe()
}
