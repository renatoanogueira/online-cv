// Package site gera e valida a pasta publicável.
package site

import (
	"bytes"
	"errors"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/renatoanogueira/curriculo-online-publico/internal/conteudo"
	"github.com/renatoanogueira/curriculo-online-publico/internal/privacidade"
	"github.com/renatoanogueira/curriculo-online-publico/templates"
)

// Avisos recebe o que não impede a geração.
var Avisos io.Writer = os.Stderr

// ComPDF liga a geração e a conferência dos PDFs, que precisam do Chromium e do
// poppler (a imagem de contêiner tem os dois). Desligado, o botão não aparece.
var ComPDF = true

// esperados são os arquivos copiados que toda geração tem de ter, além das páginas.
var esperados = []string{"estilo.css", "pagina.js",
	"fontes/IBMPlexMono-Regular.woff2", "fontes/IBMPlexMono-SemiBold.woff2",
	"fontes/Archivo.woff2", "fontes/OFL-Archivo.txt", "fontes/OFL-IBM-Plex.txt"}

// Gerar lê o conteúdo de origem, monta o site numa pasta temporária ao lado de
// destino e só troca no fim: se algo falhar antes da troca, o destino anterior
// fica como estava. A checagem de privacidade roda antes da troca.
func Gerar(origem, destino string) error {
	return gerar(origem, destino, ComPDF)
}

func gerar(origem, destino string, comPDF bool) error {
	c, termos, err := carregar(origem)
	if err != nil {
		return err
	}
	if err := conferirConteudo(origem, c, termos); err != nil {
		return err
	}
	if info, err := os.Lstat(destino); err == nil && !info.IsDir() {
		return fmt.Errorf("%s existe e não é uma pasta", destino)
	} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}

	pai := filepath.Dir(destino)
	novo, err := os.MkdirTemp(pai, ".dist-novo-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(novo)
	if err := os.Chmod(novo, 0o755); err != nil {
		return err
	}

	if err := escrever(novo, c, comPDF); err != nil {
		return err
	}
	if comPDF {
		if err := gerarPDFs(novo, c); err != nil {
			return err
		}
		if err := conferirPDFs(novo, c); err != nil {
			return fmt.Errorf("PDF reprovado, %s não mudou:\n%w", destino, err)
		}
	}
	if err := conferirSaidas(novo, c, termos); err != nil {
		return fmt.Errorf("saída barrada, %s não mudou:\n%s", destino, strings.ReplaceAll(err.Error(), novo, destino))
	}
	return trocar(novo, destino)
}

func escrever(pasta string, c *conteudo.Conteudo, comPDF bool) error {
	modelo, err := template.ParseFS(templates.Arquivos, "index.html")
	if err != nil {
		return err
	}
	if err := os.Mkdir(filepath.Join(pasta, "fontes"), 0o755); err != nil {
		return err
	}
	// o que não é página é copiado como está
	for _, nome := range esperados {
		dados, err := templates.Arquivos.ReadFile(nome)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(pasta, nome), dados, 0o644); err != nil {
			return err
		}
	}
	for _, l := range c.Idiomas() {
		dados := montar(l)
		if endereco(l.Codigo) != "" {
			dados.Raiz = "../"
		}
		dados.Linguas = escolha(c, l.Codigo, dados.Raiz)
		if comPDF {
			dados.PDF = botaoDoPDF(l)
		}
		var pagina bytes.Buffer
		if err := modelo.Execute(&pagina, dados); err != nil {
			return err
		}
		destino := filepath.Join(pasta, endereco(l.Codigo))
		if err := os.MkdirAll(destino, 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(destino, "index.html"), pagina.Bytes(), 0o644); err != nil {
			return err
		}
	}
	return nil
}

// paginas são os index.html que a geração tem de produzir.
func paginas(c *conteudo.Conteudo) []string {
	var lista []string
	for _, l := range c.Idiomas() {
		lista = append(lista, endereco(l.Codigo)+"index.html")
	}
	return lista
}

// trocar põe novo no lugar de destino, restaurando o anterior se falhar.
func trocar(novo, destino string) error {
	reserva := novo + ".antigo"
	havia := true
	if err := os.Rename(destino, reserva); errors.Is(err, fs.ErrNotExist) {
		havia = false
	} else if err != nil {
		return err
	}
	if err := os.Rename(novo, destino); err != nil {
		if havia {
			return errors.Join(err, os.Rename(reserva, destino))
		}
		return err
	}
	return os.RemoveAll(reserva)
}

// Validar confere o conteúdo de origem e a pasta gerada.
func Validar(origem, destino string) error {
	c, termos, err := carregar(origem)
	if err != nil {
		return err
	}
	erros := errors.Join(conferirConteudo(origem, c, termos), conferirSaidas(destino, c, termos))
	if ComPDF {
		erros = errors.Join(erros, conferirPDFs(destino, c))
	}
	return erros
}

// Privacidade procura os termos proibidos em todos os arquivos da pasta.
func Privacidade(origem, pasta string) error {
	_, termos, err := carregar(origem)
	if err != nil {
		return err
	}
	// dist é saída: quem a confere é validar
	return privacidade.Verificar(pasta, privacidade.Regra{Termos: termos, Pular: "dist"})
}

// carregar lê o conteúdo e a lista de termos. A lista só pode faltar quando o
// conteúdo é fictício.
func carregar(origem string) (*conteudo.Conteudo, []privacidade.Termo, error) {
	c, err := conteudo.Carregar(origem)
	if err != nil {
		return nil, nil, err
	}
	termos, err := privacidade.CarregarTermos()
	if err != nil {
		return nil, nil, err
	}
	if len(termos) == 0 {
		if !c.Comum.Ficticio {
			return nil, nil, errors.New("falta a lista de termos proibidos: defina CV_TERMOS (conteúdo) ou CV_TERMOS_ARQUIVO (caminho), ou crie ~/.config/curriculo-online/termos-proibidos.txt")
		}
		fmt.Fprintln(Avisos, "aviso: sem lista de termos proibidos (aceito só porque o conteúdo é fictício)")
	}
	return c, termos, nil
}

func conferirConteudo(origem string, c *conteudo.Conteudo, termos []privacidade.Termo) error {
	return privacidade.Verificar(origem, privacidade.Regra{
		Termos: termos, Telefones: true, Declarado: c.Comum.Telefone.Numero, NoConteudo: true,
	})
}

// legiveis são as saídas que a checagem sabe ler como texto.
var legiveis = []string{".html", ".json", ".md", ".txt", ".css", ".js", ".svg", ".xml", ".pdf", ""}

func conferirSaidas(pasta string, c *conteudo.Conteudo, termos []privacidade.Termo) error {
	if err := conferirArquivos(pasta, paginas(c)); err != nil {
		return err
	}
	err := filepath.WalkDir(pasta, func(caminho string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if filepath.Ext(caminho) == ".woff2" {
			dados, err := os.ReadFile(caminho)
			if err != nil || !privacidade.BinarioAceito(dados) {
				return fmt.Errorf("%s: fonte que não está na lista das aceitas", caminho)
			}
			return nil
		}
		if ext := filepath.Ext(caminho); !slices.Contains(legiveis, ext) || (ext == "" && d.Name() != "_headers") {
			return fmt.Errorf("%s: a checagem de privacidade não sabe ler este tipo de arquivo", caminho)
		}
		return nil
	})
	if err != nil {
		return err
	}
	return errors.Join(privacidade.Verificar(pasta, privacidade.Regra{
		Termos: termos, Telefones: true, Declarado: c.Comum.Telefone.Numero, PDF: textoDoPDF,
		NosPDF: c.Comum.Telefone.Publicar,
	}), conferirBotao(pasta, paginas(c), c.Comum.Telefone))
}

// conferirBotao é a exceção do telefone: o número codificado só pode estar uma
// vez em cada página, no botão, e só com a chave ligada.
func conferirBotao(pasta string, paginas []string, t conteudo.Telefone) error {
	if t.Numero == "" {
		return nil
	}
	codigo := codificar(t.Numero)
	return filepath.WalkDir(pasta, func(caminho string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		dados, err := os.ReadFile(caminho)
		if err != nil {
			return err
		}
		aceitas := 0
		if rel, err := filepath.Rel(pasta, caminho); err == nil && t.Publicar && slices.Contains(paginas, filepath.ToSlash(rel)) {
			aceitas = bytes.Count(dados, []byte(`data-t="`+template.HTMLEscapeString(codigo)+`"`))
			aceitas = min(aceitas, 1)
		}
		escrito := bytes.Count(dados, []byte(codigo)) + bytes.Count(dados, []byte(template.HTMLEscapeString(codigo)))
		if template.HTMLEscapeString(codigo) == codigo {
			escrito /= 2
		}
		if escrito > aceitas {
			return fmt.Errorf("%s: telefone codificado fora do botão", caminho)
		}
		return nil
	})
}

// conferirArquivos exige todos os arquivos esperados, não vazios.
func conferirArquivos(pasta string, paginas []string) error {
	var erros []error
	for _, nome := range slices.Concat(paginas, esperados) {
		caminho := filepath.Join(pasta, nome)
		info, err := os.Stat(caminho)
		switch {
		case err != nil:
			erros = append(erros, fmt.Errorf("falta %s: %w", caminho, err))
		case !info.Mode().IsRegular() || info.Size() == 0:
			erros = append(erros, fmt.Errorf("%s está vazio ou não é um arquivo", caminho))
		}
	}
	return errors.Join(erros...)
}

// Conferir valida o conteúdo como a geração faz, sem gerar nada.
func Conferir(origem string) error {
	c, termos, err := carregar(origem)
	if err != nil {
		return err
	}
	return conferirConteudo(origem, c, termos)
}

// Previa gera o site sem os PDFs, para ver uma edição.
func Previa(origem, destino string) error {
	return gerar(origem, destino, false)
}
