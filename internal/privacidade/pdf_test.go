package privacidade

import (
	"os"
	"path/filepath"
	"testing"
)

// O número declarado só passa dentro de PDF, e só com NosPDF.
func TestNumeroDeclaradoSoNoPDF(t *testing.T) {
	// montado em partes: este arquivo também é checado
	numero := "+000 " + "123 456 " + "789"
	for nome, caso := range map[string]struct {
		arquivo, texto string
		nosPDF, ok     bool
	}{
		"no PDF, ligada":    {"cv.pdf", numero, true, true},
		"no PDF, desligada": {"cv.pdf", numero, false, false},
		"outro número":      {"cv.pdf", "+000 " + "999 888 " + "777", true, false},
		"fora do PDF":       {"cv.md", numero, true, false},
	} {
		pasta := t.TempDir()
		if err := os.WriteFile(filepath.Join(pasta, caso.arquivo), []byte(caso.texto), 0o644); err != nil {
			t.Fatal(err)
		}
		err := Verificar(pasta, Regra{Telefones: true, Declarado: numero, NosPDF: caso.nosPDF,
			PDF: func(c string) (string, error) { d, err := os.ReadFile(c); return string(d), err }})
		if (err == nil) != caso.ok {
			t.Errorf("%s: %v", nome, err)
		}
	}
}
