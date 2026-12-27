// Package privacidade barra termos proibidos e telefones nos arquivos. As
// mensagens nunca repetem o que foi achado.
package privacidade

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

const (
	varConteudo = "CV_TERMOS"
	varArquivo  = "CV_TERMOS_ARQUIVO"
)

// Termo é uma linha da lista, já normalizada em palavras.
type Termo struct {
	Numero   int // posição na lista, para a mensagem
	palavras []string
}

// CarregarTermos lê a lista, que fica fora do repositório: o conteúdo na
// variável CV_TERMOS (segredo do CI), o arquivo de CV_TERMOS_ARQUIVO ou o
// arquivo padrão. Sem lista devolve nil e nenhum erro.
func CarregarTermos() ([]Termo, error) {
	if texto := os.Getenv(varConteudo); strings.TrimSpace(texto) != "" {
		return interpretar(texto)
	}
	caminho, pedido := os.Getenv(varArquivo), true
	if caminho == "" {
		casa, err := os.UserHomeDir()
		if err != nil {
			return nil, nil
		}
		caminho, pedido = filepath.Join(casa, ".config", "curriculo-online", "termos-proibidos.txt"), false
	}
	if err := foraDoRepositorio(caminho); err != nil {
		return nil, err
	}
	dados, err := os.ReadFile(caminho)
	if !pedido && errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("lista de termos: %w", err)
	}
	return interpretar(string(dados))
}

func foraDoRepositorio(caminho string) error {
	if !filepath.IsAbs(caminho) {
		return fmt.Errorf("%s: use um caminho absoluto", varArquivo)
	}
	aqui, err := os.Getwd()
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(aqui, caminho)
	if err == nil && filepath.IsLocal(rel) {
		return errors.New("a lista de termos não pode ficar dentro do repositório")
	}
	return nil
}

// interpretar lê um termo por linha; linha vazia e comentário (#) são ignorados.
func interpretar(texto string) ([]Termo, error) {
	var termos []Termo
	for i, l := range strings.Split(texto, "\n") {
		l = strings.TrimSpace(l)
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		if strings.Contains(l, "#") {
			return nil, fmt.Errorf("lista de termos, linha %d: comentário só em linha própria", i+1)
		}
		p := palavras(l)
		if len([]rune(strings.Join(p, ""))) < 3 {
			return nil, fmt.Errorf("lista de termos, linha %d: termo com menos de 3 letras ou números", i+1)
		}
		termos = append(termos, Termo{Numero: len(termos) + 1, palavras: p})
	}
	return termos, nil
}

var semAcento = strings.NewReplacer(
	"á", "a", "à", "a", "â", "a", "ã", "a", "ä", "a",
	"é", "e", "è", "e", "ê", "e", "ë", "e",
	"í", "i", "ì", "i", "î", "i", "ï", "i",
	"ó", "o", "ò", "o", "ô", "o", "õ", "o", "ö", "o",
	"ú", "u", "ù", "u", "û", "u", "ü", "u",
	"ç", "c", "ñ", "n",
)

// palavras separa em palavras sem caixa, acento nem pontuação. As marcas
// combinantes (texto em forma decomposta) são descartadas.
func palavras(s string) []string {
	s = strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Mn, r) {
			return -1
		}
		return r
	}, semAcento.Replace(strings.ToLower(s)))
	return strings.FieldsFunc(s, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}
