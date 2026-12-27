package privacidade

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const numero = "+351 912 345 678" // fictício

func pasta(t *testing.T, nome, texto string) string {
	t.Helper()
	p, err := os.MkdirTemp("", "c")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(p) })
	if err := os.WriteFile(filepath.Join(p, nome), []byte(texto), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func isolar(t *testing.T) string {
	t.Helper()
	casa := t.TempDir()
	t.Setenv("HOME", casa)
	t.Setenv(varConteudo, "")
	t.Setenv(varArquivo, "")
	return casa
}

func TestTelefoneNasSaidas(t *testing.T) {
	saida := Regra{Telefones: true, Declarado: numero}
	for _, texto := range []string{
		"Ligue +351 912 345 678",
		"Ligue 912345678",
		"912-345-678",
		"912\u00a0345\u00a0678",
		`<a href="tel:+351912345678">`,
		"&#43;351 912 345 678",
		"<p>(11) 98765-4321</p>", // outro número
	} {
		if Verificar(pasta(t, "index.html", texto), saida) == nil {
			t.Errorf("não acusou %q", texto)
		}
	}
	for _, texto := range []string{
		"2010-2015",
		"2010-03 a 2015-02",
		"2008 2010 2012",
		"03/2015 - 05/2019",
		"10 000 000 de acessos",
		"porta 8080, versão 1.27.4",
	} {
		if err := Verificar(pasta(t, "index.html", texto), saida); err != nil {
			t.Errorf("acusou %q: %v", texto, err)
		}
	}
}

func TestTelefoneNoConteudo(t *testing.T) {
	regra := Regra{Telefones: true, Declarado: numero, NoConteudo: true}
	certo := "telefone:\n  numero: " + numero + "\n"
	if err := Verificar(pasta(t, "comum.yaml", certo), regra); err != nil {
		t.Fatal(err)
	}
	for nome, texto := range map[string]string{
		"comum.yaml repetido":   certo + "nome: 912 345 678\n",
		"mesma linha":           "telefone:\n  numero: " + numero + " # " + numero + "\n",
		"fora do campo":         "nome: " + numero + "\n",
		"outro número no campo": "telefone:\n  numero: +351 934 000 111\n",
	} {
		if Verificar(pasta(t, "comum.yaml", texto), regra) == nil {
			t.Errorf("não acusou %s", nome)
		}
	}
	if Verificar(pasta(t, "pt.yaml", "  numero: "+numero), regra) == nil {
		t.Error("não acusou o número em pt.yaml")
	}
}

func TestTermos(t *testing.T) {
	lista, err := interpretar("# fictícios\nRua Inventada\n\nAna\nJosé Falso\n")
	if err != nil {
		t.Fatal(err)
	}
	regra := Regra{Termos: lista}
	for _, texto := range []string{
		"moro na rua inventada, 1", "RUA  INVENTADA", "perfil: >\n  na Rua\n  Inventada",
		"rua-inventada", "Jose Falso", "Jose\u0301 falso", "Rua&#32;Inventada", "ana@example.com",
	} {
		err := Verificar(pasta(t, "a.txt", texto), regra)
		if err == nil {
			t.Errorf("não acusou %q", texto)
			continue
		}
		for _, p := range []string{"inventada", "falso", "ana"} {
			if strings.Contains(strings.ToLower(err.Error()), p) {
				t.Errorf("a mensagem repete o termo: %v", err)
			}
		}
	}
	if err := Verificar(pasta(t, "a.txt", "semana de banana; rua sem nome inventada"), regra); err != nil {
		t.Error(err)
	}
	if _, err := interpretar("ab\n"); err == nil {
		t.Error("esperava erro para termo curto")
	}
}

func TestCarregarTermos(t *testing.T) {
	casa := isolar(t)
	um := func(esperado int) {
		t.Helper()
		lista, err := CarregarTermos()
		if err != nil || len(lista) != esperado {
			t.Fatalf("veio %d termos e erro %v, esperava %d", len(lista), err, esperado)
		}
	}
	um(0) // sem lista

	padrao := filepath.Join(casa, ".config", "curriculo-online")
	if err := os.MkdirAll(padrao, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(padrao, "termos-proibidos.txt"), []byte("um termo\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	um(1)

	t.Setenv(varArquivo, filepath.Join(pasta(t, "l.txt", "um\ndois\ntres\nquatro\n"), "l.txt"))
	if _, err := CarregarTermos(); err == nil {
		t.Fatal("esperava erro: 'um' tem menos de 3 letras")
	}
	t.Setenv(varArquivo, filepath.Join(casa, "nao-existe"))
	if _, err := CarregarTermos(); err == nil {
		t.Fatal("esperava erro: caminho informado não existe")
	}
	t.Setenv(varArquivo, "relativo.txt")
	if _, err := CarregarTermos(); err == nil {
		t.Fatal("esperava erro: caminho relativo")
	}
	// o arquivo existe e é válido: só o lugar dele é o problema
	repo := pasta(t, "lista.txt", "um termo\n")
	t.Chdir(repo)
	aqui, _ := os.Getwd()
	t.Setenv(varArquivo, filepath.Join(aqui, "lista.txt"))
	if _, err := CarregarTermos(); err == nil {
		t.Fatal("esperava erro: lista dentro do repositório")
	}
	t.Setenv(varConteudo, "alfa\nbeta\n")
	um(2) // a variável com o conteúdo vem primeiro
	t.Setenv(varConteudo, " \n")
	t.Setenv(varArquivo, "")
	um(1) // variável vazia conta como ausente
}

// Formas de escrever que escapariam de uma leitura simples do arquivo.
func TestNaoEscapa(t *testing.T) {
	lista, err := interpretar("girafa lilás\n")
	if err != nil {
		t.Fatal(err)
	}
	r := Regra{Termos: lista, Telefones: true, Declarado: numero}
	for _, caso := range [][2]string{
		{"a.html", "girafa <b>lilás</b>"},
		{"a.txt", "?q=girafa%20lil%C3%A1s"},
		{"a.txt", "gira\u200bfa li\u00adlás"},
		{"a.yaml", `perfil: "gir\u0061fa lilás"`},
		{"a.html", "<span>912</span> <span>345</span> <span>678</span>"},
		{"a.txt", "912%20345%20678"},
		{"a.txt", "912\n345 678"},
		{"a.yaml", "perfil: >\n  912 345\n  678\n"},
		{"a.yaml", `perfil: "\u0039\u0031\u0032345678"`},
		{"a.txt", "912\u2011345·678"},
		{"a.txt", "912_345_678"},
		{"a.txt", "girafa\u200blilás"},
		{"a.txt", "girafa&#8203;lilás"},
		{"a.html", "gira<b>fa</b> lilás"},
		{"a.HTM", "girafa <i>lilás</i>"},
		{"a.json", `{"x": "gir\u0061fa lilás"}`},
		{"a.html", "<span>934</span>\n      <span>000</span>\n      <span>111</span>"},
		{"a.html", "<li><b>934</b></li> <li><b>000</b></li> <li><b>111</b></li>"},
		{"a.txt", "tel 934\n    000 111"},
		{"girafa%20lil%C3%A1s.md", "limpo"},
		{"girafa\u200blilas.md", "limpo"},
		{"girafa\u200blilas.txt", "girafa lilás"},
		{"a.txt", "(912) - 345 678"},
		{"a.html", "<p>(21) - 3456-7890</p>"},
		{"girafa-lilas.md", "limpo"},
		{"912345678.txt", "limpo"},
		{"a.docx", "PK\x03\x04\x00\x00"},
		{"a.txt", "Jos\xe9"}, // Latin-1
	} {
		dir := pasta(t, caso[0], caso[1])
		err := Verificar(dir, r)
		if err == nil {
			t.Errorf("não acusou %q em %s", caso[1], caso[0])
			continue
		}
		// o nome aleatório da pasta temporária pode conter os dígitos procurados
		if m := strings.ReplaceAll(err.Error(), dir, ""); strings.Contains(m, "girafa") || strings.Contains(m, "912345678") || strings.Contains(m, "3456") {
			t.Errorf("a mensagem repete o valor: %v", err)
		}
	}
}

func TestComentarioNoMeioDaLinha(t *testing.T) {
	if _, err := interpretar("girafa # apelido\n"); err == nil {
		t.Fatal("esperava erro")
	}
}

func TestSemPanicNemLinhaErrada(t *testing.T) {
	r := Regra{Telefones: true, Declarado: numero, NoConteudo: true}
	texto := "a: x%0A%0A%0A%0A912345000\ntelefone:\n  numero: " + numero + "\n"
	err := Verificar(pasta(t, "comum.yaml", texto), r)
	if err == nil || !strings.Contains(err.Error(), "linha 1:") || strings.Contains(err.Error(), "linha 3:") {
		t.Fatalf("esperava só a linha 1: %v", err)
	}
	ok := "a: x%0Ay&#10;z\ntelefone:\n  numero: " + numero + "\n"
	if err := Verificar(pasta(t, "comum.yaml", ok), r); err != nil {
		t.Fatal(err)
	}
}

func TestSoUmComumYAML(t *testing.T) {
	r := Regra{Telefones: true, Declarado: numero, NoConteudo: true}
	certo := "telefone:\n  numero: " + numero + "\n"
	p := pasta(t, "comum.yaml", certo)
	if err := os.WriteFile(filepath.Join(p, ".DS_Store"), []byte{0, 1}, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Verificar(p, r); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(p, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(p, "sub", "comum.yaml"), []byte(certo), 0o644); err != nil {
		t.Fatal(err)
	}
	if Verificar(p, r) == nil {
		t.Fatal("esperava erro: segundo comum.yaml")
	}
}

// cv e .DS_Store só são dispensados quando binários.
func TestExcecaoSoParaBinario(t *testing.T) {
	lista, err := interpretar("girafa lilás\n")
	if err != nil {
		t.Fatal(err)
	}
	r := Regra{Termos: lista}
	for _, nome := range []string{"cv", ".DS_Store"} {
		if err := Verificar(pasta(t, nome, "\x00\x01"), r); err != nil {
			t.Errorf("%s binário: %v", nome, err)
		}
		if Verificar(pasta(t, nome, "girafa lilás"), r) == nil {
			t.Errorf("%s de texto passou sem checar", nome)
		}
	}
}
