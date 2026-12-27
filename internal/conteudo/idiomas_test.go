package conteudo

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Os três jogos de rótulos do programa estão completos.
func TestRotulosDeTodosOsIdiomas(t *testing.T) {
	base, err := Carregar("testdata")
	if err != nil {
		t.Fatal(err)
	}
	for _, codigo := range Codigos {
		c := *base
		c.Codigo, c.Textos.Rotulos = codigo, Rotulos{}
		if err := lerRotulos(codigo, &c.Textos.Rotulos); err != nil {
			t.Fatal(err)
		}
		if err := validar(&c); err != nil {
			t.Error(err)
		}
	}
	c := *base
	c.Textos.Rotulos.Fechar = ""
	if err := validar(&c); err == nil || !strings.Contains(err.Error(), "pt.rotulos.fechar") {
		t.Errorf("rótulo vazio passou: %v", err)
	}
}

// Um idioma entra quando o arquivo dele existe, e não pode perder linha.
func TestSegundoIdioma(t *testing.T) {
	pt, err := os.ReadFile(filepath.Join("testdata", "pt.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	for nome, caso := range map[string]struct{ velho, novo, erro string }{
		"completo":     {"", "", ""},
		"linha a mais": {"      - Atividade fictícia\n", "      - Atividade fictícia\n      - Extra\n", "en.experiencias"},
	} {
		pasta := copiar(t, "comum.yaml", "ficticio: true", "ficticio: true")
		en := strings.Replace(string(pt), caso.velho, caso.novo, 1)
		if err := os.WriteFile(filepath.Join(pasta, "en.yaml"), []byte(en), 0o644); err != nil {
			t.Fatal(err)
		}
		c, err := Carregar(pasta)
		if caso.erro == "" {
			if err != nil || len(c.Idiomas()) != 2 || c.Idiomas()[1].Textos.Rotulos.Perfil != "Profile" {
				t.Errorf("%s: %v", nome, err)
			}
		} else if err == nil || !strings.Contains(err.Error(), caso.erro) {
			t.Errorf("%s: esperava %q, veio %v", nome, caso.erro, err)
		}
	}
}
