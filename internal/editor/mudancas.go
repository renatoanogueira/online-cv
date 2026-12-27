package editor

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// Mudanca é um valor que difere entre o que está no ar e o que está gravado.
type Mudanca struct {
	Onde   string `json:"onde"`
	Antes  string `json:"antes"`
	Depois string `json:"depois"`
}

// mudancas compara dois documentos campo a campo. Blocos são casados pelo id,
// então mudar a ordem aparece como ordem, e não como tudo diferente.
func mudancas(antes, depois Documento) ([]Mudanca, error) {
	planos := func(d Documento) (map[string]string, error) {
		dados, err := json.Marshal(d)
		if err != nil {
			return nil, err
		}
		var v any
		if err := json.Unmarshal(dados, &v); err != nil {
			return nil, err
		}
		m := map[string]string{}
		achatar("", v, m)
		return m, nil
	}
	a, err := planos(antes)
	if err != nil {
		return nil, err
	}
	b, err := planos(depois)
	if err != nil {
		return nil, err
	}
	var onde []string
	for k := range a {
		if a[k] != b[k] {
			onde = append(onde, k)
		}
	}
	for k := range b {
		if _, ok := a[k]; !ok && b[k] != "" {
			onde = append(onde, k)
		}
	}
	slices.Sort(onde)
	lista := []Mudanca{}
	for _, k := range onde {
		lista = append(lista, Mudanca{Onde: k, Antes: a[k], Depois: b[k]})
	}
	return lista, nil
}

// achatar escreve cada valor com o seu caminho.
func achatar(caminho string, v any, m map[string]string) {
	junta := func(parte string) string {
		return strings.TrimPrefix(caminho+" / "+parte, " / ")
	}
	switch x := v.(type) {
	case map[string]any:
		for k, filho := range x {
			if k != "id" {
				achatar(junta(k), filho, m)
			}
		}
	case []any:
		var ids, textos []string
		for _, filho := range x {
			if bloco, ok := filho.(map[string]any); ok {
				if id, ok := bloco["id"].(string); ok {
					ids = append(ids, id)
					achatar(junta(id), bloco, m)
					continue
				}
			}
			textos = append(textos, fmt.Sprint(filho))
		}
		if len(ids) > 0 {
			m[junta("ordem")] = strings.Join(ids, ", ")
		} else {
			m[caminho] = strings.Join(textos, "\n")
		}
	case nil:
	default:
		m[caminho] = fmt.Sprint(x)
	}
}
