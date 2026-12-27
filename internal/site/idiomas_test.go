package site

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Cada idioma tem a sua página, com lang, rótulos e caminhos próprios, e a
// escolha liga umas às outras.
func TestPaginaPorIdioma(t *testing.T) {
	de := copiar(t, "comum.yaml", "ficticio: true", "ficticio: true")
	pt, err := os.ReadFile(filepath.Join(de, "pt.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, codigo := range []string{"en", "es"} {
		if err := os.WriteFile(filepath.Join(de, codigo+".yaml"), pt, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	destino := filepath.Join(t.TempDir(), "dist")
	if err := Gerar(de, destino); err != nil {
		t.Fatal(err)
	}
	for arquivo, esperado := range map[string][]string{
		"index.html":    {`<html lang="pt-BR">`, `href="estilo.css"`, `href="en/"`, `href="es/"`, "Linha do tempo"},
		"en/index.html": {`<html lang="en">`, `href="../estilo.css"`, `src="../pagina.js"`, `href="../"`, `href="../es/"`, "Timeline"},
		"es/index.html": {`<html lang="es">`, `href="../en/"`, "Línea de tiempo"},
	} {
		dados, err := os.ReadFile(filepath.Join(destino, arquivo))
		if err != nil {
			t.Fatal(err)
		}
		for _, texto := range esperado {
			if !strings.Contains(string(dados), texto) {
				t.Errorf("%s: falta %q", arquivo, texto)
			}
		}
		if arquivo != "index.html" && strings.Contains(string(dados), "Linha do tempo") {
			t.Errorf("%s: rótulo em português", arquivo)
		}
	}
	if err := Validar(de, destino); err != nil {
		t.Error(err)
	}
}
