package conteudo

import (
	"errors"
	"fmt"
	"strings"

	"go.yaml.in/yaml/v4"
)

// As mensagens daqui vão para o log do CI: levam arquivo, linha e campo, nunca
// o valor. Por isso o texto da biblioteca, que cita o arquivo, não é repassado.
func erroYAML(caminho string, err error) error {
	var varios *yaml.LoadErrors
	if errors.As(err, &varios) {
		var lista []error
		for _, e := range varios.Errors {
			lista = append(lista, linha(caminho, e))
		}
		return errors.Join(lista...)
	}
	var um *yaml.LoadError
	if errors.As(err, &um) {
		return linha(caminho, um)
	}
	return fmt.Errorf("%s: YAML inválido", caminho)
}

func linha(caminho string, e *yaml.LoadError) error {
	motivo := "YAML inválido"
	switch {
	case strings.Contains(e.Message, "single document"):
		return fmt.Errorf("%s: o arquivo precisa ter um único documento", caminho)
	case strings.Contains(e.Message, "not found in type"):
		motivo = "campo desconhecido"
	case strings.Contains(e.Message, "already defined"):
		motivo = "chave repetida"
	case strings.Contains(e.Message, "cannot construct"):
		motivo = "tipo de valor errado"
	}
	return fmt.Errorf("%s: linha %d: %s", caminho, e.Mark.Line, motivo)
}

// bloco identifica pela posição: o id é um valor do arquivo.
func bloco(secao string, i int) string {
	return fmt.Sprintf("%s[%d]", secao, i)
}
