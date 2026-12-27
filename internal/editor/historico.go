package editor

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"time"
)

// Registro diz onde guardar a versão anterior a cada gravação, e quem gravou.
// Sem pasta, não há histórico: no computador do dono quem desfaz é o git.
type Registro struct {
	Pasta, Quem string
}

// Entrada é uma versão guardada: o conteúdo como era antes de uma gravação.
type Entrada struct {
	Nome   string `json:"nome"`
	Quando string `json:"quando"`
	Quem   string `json:"quem"`
}

const formatoEntrada = "20060102-150405.000000000"

var nomeDeEntrada = regexp.MustCompile(`^(\d{8}-\d{6}\.\d{9})-(tela|claude)$`)

func (r Registro) guardar(pasta string) error {
	if r.Pasta == "" {
		return nil
	}
	destino := filepath.Join(r.Pasta, time.Now().UTC().Format(formatoEntrada)+"-"+r.Quem)
	return copiarConteudo(pasta, destino)
}

// copiarConteudo copia os arquivos .yaml para uma pasta que ainda não existe;
// ela só aparece completa.
func copiarConteudo(origem, destino string) error {
	if err := os.MkdirAll(filepath.Dir(destino), 0o755); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(filepath.Dir(destino), ".copia-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	arquivos, err := filepath.Glob(filepath.Join(origem, "*.yaml"))
	if err != nil {
		return err
	}
	for _, a := range arquivos {
		dados, err := os.ReadFile(a)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(tmp, filepath.Base(a)), dados, 0o644); err != nil {
			return err
		}
	}
	if err := os.Chmod(tmp, 0o755); err != nil {
		return err
	}
	return os.Rename(tmp, destino)
}

// Historico lista as versões guardadas, da mais nova para a mais velha.
func Historico(pasta string) ([]Entrada, error) {
	itens, err := os.ReadDir(pasta)
	if os.IsNotExist(err) {
		return []Entrada{}, nil
	} else if err != nil {
		return nil, err
	}
	lista := []Entrada{}
	for _, i := range itens {
		m := nomeDeEntrada.FindStringSubmatch(i.Name())
		if m == nil {
			continue
		}
		quando, err := time.Parse(formatoEntrada, m[1])
		if err != nil {
			continue
		}
		lista = append(lista, Entrada{Nome: i.Name(), Quando: quando.Format(time.RFC3339), Quem: m[2]})
	}
	slices.Reverse(lista)
	return lista, nil
}

// Restaurar volta o conteúdo a uma versão guardada. A versão de agora também
// vai para o histórico, então restaurar se desfaz.
func Restaurar(pasta, nome string, registro Registro) error {
	if !nomeDeEntrada.MatchString(nome) {
		return fmt.Errorf("não há a versão %q no histórico", nome)
	}
	antiga := filepath.Join(registro.Pasta, nome)
	d, _, err := Ler(antiga)
	if err != nil {
		return fmt.Errorf("não há a versão %q no histórico: %w", nome, err)
	}
	versao, err := Versao(pasta)
	if err != nil {
		return err
	}
	d.Atualizado = "" // o que volta leva a data de hoje, não a antiga
	_, err = SalvarCom(pasta, d, versao, registro)
	return err
}
