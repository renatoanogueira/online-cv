package site

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const origem = "../conteudo/testdata"

// TestMain isola a lista verdadeira: os testes nunca a leem.
func TestMain(m *testing.M) {
	ComPDF = false // o PDF é conferido no contêiner, por cv validar
	casa, err := os.MkdirTemp("", "casa")
	if err != nil {
		panic(err)
	}
	os.Setenv("HOME", casa)
	os.Unsetenv("CV_TERMOS")
	os.Unsetenv("CV_TERMOS_ARQUIVO")
	Avisos = io.Discard
	codigo := m.Run()
	os.RemoveAll(casa)
	os.Exit(codigo)
}

func TestGerarEValidar(t *testing.T) {
	raiz := t.TempDir()
	destino := filepath.Join(raiz, "dist")
	// duas vezes: a segunda substitui a primeira e não deixa sobras
	for range 2 {
		if err := Gerar(origem, destino); err != nil {
			t.Fatal(err)
		}
	}
	if err := Validar(origem, destino); err != nil {
		t.Fatal(err)
	}
	itens, err := os.ReadDir(raiz)
	if err != nil {
		t.Fatal(err)
	}
	if len(itens) != 1 {
		t.Fatalf("sobraram pastas temporárias: %v", itens)
	}
}

func TestGerarRemoveArquivoAntigo(t *testing.T) {
	destino := filepath.Join(t.TempDir(), "dist")
	if err := Gerar(origem, destino); err != nil {
		t.Fatal(err)
	}
	antigo := filepath.Join(destino, "antigo.txt")
	if err := os.WriteFile(antigo, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Gerar(origem, destino); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(antigo); !os.IsNotExist(err) {
		t.Fatal("arquivo antigo continuou em dist")
	}
}

func TestGerarNaoApagaArquivo(t *testing.T) {
	destino := filepath.Join(t.TempDir(), "dist")
	if err := os.WriteFile(destino, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if Gerar(origem, destino) == nil {
		t.Fatal("esperava erro: destino é um arquivo")
	}
}

func TestValidarFalha(t *testing.T) {
	casos := map[string]func(t *testing.T, pasta string){
		"pasta inexistente": func(t *testing.T, pasta string) {},
		"arquivo ausente": func(t *testing.T, pasta string) {
			if err := os.Mkdir(pasta, 0o755); err != nil {
				t.Fatal(err)
			}
		},
		"arquivo vazio": func(t *testing.T, pasta string) {
			if err := os.Mkdir(pasta, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(pasta, "index.html"), nil, 0o644); err != nil {
				t.Fatal(err)
			}
		},
	}
	for nome, preparar := range casos {
		t.Run(nome, func(t *testing.T) {
			pasta := filepath.Join(t.TempDir(), "dist")
			preparar(t, pasta)
			if conferirArquivos(pasta, []string{"index.html"}) == nil {
				t.Fatal("esperava erro")
			}
		})
	}
}

func ler(t *testing.T, destino string) string {
	t.Helper()
	dados, err := os.ReadFile(filepath.Join(destino, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	return string(dados)
}

func TestConteudoInvalidoMantemAnterior(t *testing.T) {
	destino := filepath.Join(t.TempDir(), "dist")
	if err := Gerar(origem, destino); err != nil {
		t.Fatal(err)
	}
	antes := ler(t, destino)
	if !strings.Contains(antes, "Pessoa Exemplo") {
		t.Fatal("a página não usa o conteúdo")
	}
	if Gerar(t.TempDir(), destino) == nil {
		t.Fatal("esperava erro: origem sem conteúdo")
	}
	if ler(t, destino) != antes {
		t.Fatal("o destino mudou")
	}
}

func TestTrocarRestauraAnterior(t *testing.T) {
	raiz := t.TempDir()
	destino := filepath.Join(raiz, "dist")
	if err := Gerar(origem, destino); err != nil {
		t.Fatal(err)
	}
	antes := ler(t, destino)
	if trocar(filepath.Join(raiz, "nao-existe"), destino) == nil {
		t.Fatal("esperava erro")
	}
	if ler(t, destino) != antes {
		t.Fatal("o destino anterior não foi restaurado")
	}
}

// copiar devolve uma cópia do conteúdo de teste com uma troca num arquivo.
func copiar(t *testing.T, arquivo, velho, novo string) string {
	t.Helper()
	pasta := filepath.Join(t.TempDir(), "conteudo")
	if err := os.CopyFS(pasta, os.DirFS(origem)); err != nil {
		t.Fatal(err)
	}
	caminho := filepath.Join(pasta, arquivo)
	dados, err := os.ReadFile(caminho)
	if err != nil || !strings.Contains(string(dados), velho) {
		t.Fatalf("%s sem %q: %v", arquivo, velho, err)
	}
	if err := os.WriteFile(caminho, []byte(strings.Replace(string(dados), velho, novo, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	return pasta
}

// A página não mostra o telefone, então a checagem das saídas é provada
// plantando o número num arquivo gerado, com a chave desligada e ligada.
func TestNumeroNasSaidas(t *testing.T) {
	ligada := copiar(t, "comum.yaml", "+000 000 000 000", "+000 000 000 000\n  publicar: true")
	for _, de := range []string{origem, ligada} {
		destino := filepath.Join(t.TempDir(), "dist")
		if err := Gerar(de, destino); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(ler(t, destino), "000 000") {
			t.Fatal("o número saiu na página")
		}
		if err := os.WriteFile(filepath.Join(destino, "cv.md"), []byte("tel. 000000000000"), 0o644); err != nil {
			t.Fatal(err)
		}
		if Validar(de, destino) == nil {
			t.Fatal("esperava erro: número na saída")
		}
	}
}

// Número que chega à página por um campo mostrado barra antes da troca.
func TestGeracaoBarradaAntesDaTroca(t *testing.T) {
	destino := filepath.Join(t.TempDir(), "dist")
	if err := Gerar(origem, destino); err != nil {
		t.Fatal(err)
	}
	antes := ler(t, destino)
	ruim := copiar(t, "pt.yaml", "titulo: Engenharia de Exemplo", "titulo: Ligue 912 345 678")
	if Gerar(ruim, destino) == nil {
		t.Fatal("esperava erro: telefone no título")
	}
	// direto nas saídas, sem a checagem do conteúdo
	t.Setenv("CV_TERMOS", "engenharia de exemplo")
	if Gerar(origem, destino) == nil {
		t.Fatal("esperava erro: termo proibido")
	}
	if ler(t, destino) != antes {
		t.Fatal("o destino mudou")
	}
}

func TestSaidaQueNaoSabeLer(t *testing.T) {
	destino := filepath.Join(t.TempDir(), "dist")
	if err := Gerar(origem, destino); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(destino, "cv.pdf"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if Validar(origem, destino) == nil {
		t.Fatal("esperava erro para PDF")
	}
}

func TestListaObrigatoriaNoConteudoReal(t *testing.T) {
	real := copiar(t, "comum.yaml", "ficticio: true\n", "")
	destino := filepath.Join(t.TempDir(), "dist")
	err := Gerar(real, destino)
	if err == nil || !strings.Contains(err.Error(), "falta a lista") {
		t.Fatalf("esperava falta de lista, veio %v", err)
	}
	t.Setenv("CV_TERMOS", "nome inventado")
	if err := Gerar(real, destino); err != nil {
		t.Fatal(err)
	}
}

// Comentário não vai para a página: só a checagem do conteúdo o pega.
func TestTelefoneEmComentario(t *testing.T) {
	ruim := copiar(t, "pt.yaml", "perfil: Perfil fictício", "# ligar 912 345 678\nperfil: Perfil fictício")
	destino := filepath.Join(t.TempDir(), "dist")
	if Gerar(ruim, destino) == nil {
		t.Fatal("esperava erro: telefone no perfil")
	}
}
