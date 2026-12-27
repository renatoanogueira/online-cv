package conteudo

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/renatoanogueira/curriculo-online-publico/templates"
	"go.yaml.in/yaml/v4"
)

// Carregar lê comum.yaml e um arquivo de textos por idioma (pt.yaml é
// obrigatório; en.yaml e es.yaml entram se existirem), junta os rótulos do
// programa e valida tudo.
func Carregar(pasta string) (*Conteudo, error) {
	var comum Comum
	if err := ler(filepath.Join(pasta, "comum.yaml"), &comum); err != nil {
		return nil, errors.Join(err, ler(filepath.Join(pasta, "pt.yaml"), &Textos{}))
	}
	var base *Conteudo
	for _, codigo := range Codigos {
		c := &Conteudo{Comum: comum, Codigo: codigo}
		arquivo := filepath.Join(pasta, codigo+".yaml")
		if _, err := os.Stat(arquivo); base != nil && errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err := ler(arquivo, &c.Textos); err != nil {
			return nil, err
		}
		if err := lerRotulos(codigo, &c.Textos.Rotulos); err != nil {
			return nil, err
		}
		err := validar(c)
		if err == nil && base != nil {
			err = mesmosItens(base, c)
		}
		if err != nil {
			return nil, fmt.Errorf("conteúdo inválido em %s:\n%w", pasta, err)
		}
		if base == nil {
			base = c
		} else {
			base.Outros = append(base.Outros, c)
		}
	}
	return base, nil
}

func lerRotulos(codigo string, r *Rotulos) error {
	nome := "rotulos/" + codigo + ".yaml"
	dados, err := templates.Arquivos.ReadFile(nome)
	if err != nil {
		return err
	}
	if err := yaml.Load(dados, r, yaml.WithKnownFields()); err != nil {
		return erroYAML(nome, err)
	}
	return nil
}

// mesmosItens exige, em cada bloco, tantos itens quanto no português: nenhuma
// linha se perde na tradução sem aviso.
func mesmosItens(base, c *Conteudo) error {
	var p problemas
	for id, t := range base.Textos.Experiencias {
		if len(c.Textos.Experiencias[id].Itens) != len(t.Itens) {
			p.add("%s.experiencias: um emprego tem número de itens diferente do português", c.Codigo)
		}
	}
	for id, t := range base.Textos.Experiencias {
		if t.Local != "" && c.Textos.Experiencias[id].Local == "" {
			p.add("%s.experiencias: falta o local de um emprego que o português tem", c.Codigo)
		}
	}
	for id, t := range base.Textos.Competencias {
		if len(c.Textos.Competencias[id].Itens) != len(t.Itens) {
			p.add("%s.competencias: um grupo tem número de itens diferente do português", c.Codigo)
		}
	}
	return errors.Join(p...)
}

// ler exige um único documento, sem chave repetida (padrão do Load) e sem
// campo desconhecido.
func ler(caminho string, destino any) error {
	dados, err := os.ReadFile(caminho)
	if err != nil {
		return err
	}
	if err := yaml.Load(dados, destino, yaml.WithKnownFields()); err != nil {
		return erroYAML(caminho, err)
	}
	return nil
}
