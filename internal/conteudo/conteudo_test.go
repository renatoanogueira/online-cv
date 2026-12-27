package conteudo

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// copiar devolve uma cópia do testdata com uma troca de texto num arquivo.
func copiar(t *testing.T, arquivo, velho, novo string) string {
	t.Helper()
	// nome neutro: o de t.TempDir() leva o nome do subteste, que aparece no erro
	// e faria a comparação da mensagem passar sozinha
	pasta, err := os.MkdirTemp("", "c")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(pasta) })
	for _, nome := range []string{"comum.yaml", "pt.yaml"} {
		dados, err := os.ReadFile(filepath.Join("testdata", nome))
		if err != nil {
			t.Fatal(err)
		}
		texto := string(dados)
		if nome == arquivo {
			if !strings.Contains(texto, velho) {
				t.Fatalf("%s não contém %q", nome, velho)
			}
			texto = strings.Replace(texto, velho, novo, 1)
		}
		if err := os.WriteFile(filepath.Join(pasta, nome), []byte(texto), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return pasta
}

func TestCarregar(t *testing.T) {
	c, err := Carregar("testdata")
	if err != nil {
		t.Fatal(err)
	}
	// sem aspas, têm de chegar como o texto escrito
	for _, caso := range [][2]string{
		{c.Comum.Experiencias[1].Inicio, "2010"},
		{c.Comum.Experiencias[0].Inicio, "2015-03"},
		{c.Comum.Telefone.Numero, "+000 000 000 000"},
		{c.Comum.Atualizado, "2026-12-24"},
	} {
		if caso[0] != caso[1] {
			t.Errorf("veio %q, esperava %q", caso[0], caso[1])
		}
	}
	if c.Comum.Telefone.Publicar {
		t.Error("a publicação do telefone tem de começar desligada")
	}
}

func TestNumeroSemEspacosContinuaTexto(t *testing.T) {
	c, err := Carregar(copiar(t, "comum.yaml", "+000 000 000 000", "+000000000"))
	if err != nil {
		t.Fatal(err)
	}
	if c.Comum.Telefone.Numero != "+000000000" {
		t.Fatalf("veio %q", c.Comum.Telefone.Numero)
	}
}

func TestCarregarFalha(t *testing.T) {
	const c, p = "comum.yaml", "pt.yaml"
	casos := []struct{ nome, arquivo, velho, novo, erro string }{
		{"endereco na raiz", c, "nome: Pessoa", "endereco: Rua X\nnome: Pessoa", "linha 4: campo desconhecido"},
		{"morada num bloco", c, "empresa: Empresa B", "empresa: Empresa B\n    morada: Rua X", "campo desconhecido"},
		{"campo no telefone", c, "  numero:", "  outro: 1\n  numero:", "campo desconhecido"},
		{"endereco nos textos", p, "local: Cidade", "endereco: Rua X\nlocal: Cidade", "campo desconhecido"},
		{"morada num texto", p, "cargo: Cargo B", "cargo: Cargo B\n    morada: Rua X", "campo desconhecido"},
		{"chave repetida", c, "email:", "nome: Outra\nemail:", "chave repetida"},
		{"segundo documento", p, "titulo:", "titulo: X\n---\ntitulo:", "único documento"},
		{"sem nome", c, "nome: Pessoa Exemplo", "nome: ''", "comum.nome"},
		{"id repetido", c, "id: empresa-a", "id: empresa-b", "experiencias[1]: id repetido"},
		{"bloco sem texto", c, "  - id: portugues", "  - id: portugues\n  - id: ingles", "falta o texto do bloco comum.idiomas[1]"},
		{"texto sem bloco", p, "  cert:\n", "  sobra:\n    nome: X\n  cert:\n", "pt.certificacoes: 1 texto(s) sem bloco"},
		{"data malformada", c, "inicio: 2015-03", "inicio: 03/2015", "AAAA"},
		{"mes invalido", c, "inicio: 2015-03", "inicio: 2015-13", "AAAA"},
		{"fim antes do inicio", c, "fim: 2015-02", "fim: 2009-12", "antes do início"},
		{"link sem https", c, "https://example.com", "javascript:alert(1)", "use um endereço https"},
		{"publicar sem numero", c, "numero: +000 000 000 000", "publicar: true", "telefone.numero"},
		{"item vazio", p, "- Item fictício", "- ''", "itens[0]"},
		{"fim ausente", c, "    fim: atual\n", "", "experiencias[0].fim: obrigatório"},
		{"posicao apos repetido", c, "  - id: portugues", "  - id: portugues\n  - id: portugues\n  - id: ingles", "bloco comum.idiomas[2]"},
		{"email com parametro", c, "pessoa@example.com", "x?bcc=y@example.com", "comum.email"},
		{"data de atualizacao", c, "atualizado: 2026-12-24", "atualizado: 2026-02-30", "comum.atualizado"},
		{"tecnologia vazia", c, "    fim: 2015-02\n", "    fim: 2015-02\n    tecnologias: ['']\n", "experiencias[1].tecnologias[0]"},
		{"sem experiencia", c, "experiencias:\n  - id: empresa-b\n    empresa: Empresa B\n    inicio: 2015-03\n    fim: atual\n    tecnologias: [FerramentaUm, FerramentaDois]\n  - id: empresa-a\n    empresa: Empresa A\n    inicio: 2010\n    fim: 2015-02\n", "", "ao menos um emprego"},
		{"experiencia sem itens", p, "    itens:\n      - Atividade fictícia\n", "", "experiencias[0].itens: obrigatório"},
		{"competencia sem itens", p, "    itens:\n      - Item fictício\n", "", "competencias[0].itens: obrigatório"},
		{"telefone curto", c, "+000 000 000 000", "12345", "ao menos 9 dígitos"},
		{"ficticio com email real", c, "pessoa@example.com", "pessoa@dominio.pt", "comum.ficticio"},
	}
	for _, caso := range casos {
		t.Run(caso.nome, func(t *testing.T) {
			_, err := Carregar(copiar(t, caso.arquivo, caso.velho, caso.novo))
			if err == nil {
				t.Fatal("esperava erro")
			}
			if !strings.Contains(err.Error(), caso.erro) {
				t.Fatalf("erro sem %q: %v", caso.erro, err)
			}
		})
	}
}

func TestMesmoAnoComMesDeUmLadoSo(t *testing.T) {
	if _, err := Carregar(copiar(t, "comum.yaml", "fim: 2015-02", "fim: 2010")); err != nil {
		t.Fatal(err)
	}
}

// Nenhum valor do arquivo pode aparecer na mensagem, que vai para o log do CI.
func TestErroNaoRepeteValor(t *testing.T) {
	const s = "912345678"
	casos := []struct{ nome, arquivo, velho, novo string }{
		{"campo desconhecido", "comum.yaml", "nome: Pessoa", s + ": x\nnome: Pessoa"},
		{"chave repetida", "comum.yaml", "email:", "x" + s + ": a\nx" + s + ": b\nemail:"},
		{"subcampo errado", "comum.yaml", "  numero:", "  " + s + ":"},
		{"tipo errado", "comum.yaml", "telefone:\n  numero: +000 000 000 000", "telefone: " + s},
		{"sintaxe", "comum.yaml", "nome: Pessoa Exemplo", "nome: \"" + s},
		{"sintaxe 2", "comum.yaml", "nome: Pessoa Exemplo", "nome: [" + s + ": : :"},
		{"alias inexistente", "comum.yaml", "nome: Pessoa Exemplo", "nome: *x" + s},
		{"data", "comum.yaml", "inicio: 2015-03", "inicio: " + s},
		{"url", "comum.yaml", "https://example.com", "http://" + s},
		{"telefone", "comum.yaml", "+000 000 000 000", "tel " + s},
		{"id", "comum.yaml", "id: nuvem", "id: tel-" + s},
		{"id em slug", "comum.yaml", "  - id: portugues", "  - id: girafa-lilas\n  - id: portugues"},
		{"texto sem bloco", "pt.yaml", "  cert:\n", "  girafa-lilas:\n    nome: X\n  cert:\n"},
		{"chave nos textos", "pt.yaml", "  cert:\n", "  t" + s + ":\n    nome: X\n  cert:\n"},
	}
	for _, caso := range casos {
		t.Run(caso.nome, func(t *testing.T) {
			_, err := Carregar(copiar(t, caso.arquivo, caso.velho, caso.novo))
			if err == nil {
				t.Fatal("esperava erro")
			}
			// o caminho do arquivo não conta
			if strings.Contains(err.Error(), "91234") || strings.Contains(err.Error(), "girafa") {
				t.Fatalf("a mensagem repete o valor: %v", err)
			}
		})
	}
}
