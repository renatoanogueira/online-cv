package site

import (
	"math"
	"strconv"

	"github.com/renatoanogueira/curriculo-online-publico/internal/conteudo"
)

// barra é a posição de um emprego no gráfico, em porcentagem da largura.
type barra struct{ X, Largura string }

// marca é um ano escrito no eixo.
type marca struct {
	X   string
	Ano int
}

// larguraMinima, em anos, mantém visível um emprego de um ano só.
const larguraMinima = 0.5

// momento converte AAAA ou AAAA-MM em anos. Só com o ano, vale o começo dele;
// com o mês, o começo ou o fim do mês.
func momento(v string, fimDoMes bool) float64 {
	ano, _ := strconv.Atoi(v[:4])
	if len(v) < 7 {
		return float64(ano)
	}
	mes, _ := strconv.Atoi(v[5:7])
	if !fimDoMes {
		mes--
	}
	return float64(ano) + float64(mes)/12
}

// linhaDoTempo preenche a barra de cada emprego e devolve os anos do eixo. O
// gráfico vai do primeiro emprego até o ano seguinte ao da atualização; o
// emprego atual termina na data de atualização, nunca no relógio.
func linhaDoTempo(comum conteudo.Comum, empregos []emprego) []marca {
	if len(empregos) == 0 {
		return nil
	}
	hoje := momento(comum.Atualizado, true)
	ano := int(momento(comum.Atualizado[:4], false))
	primeiro, ultimo := ano, ano+1
	for _, e := range comum.Experiencias {
		primeiro = min(primeiro, int(momento(e.Inicio, false)))
		if e.Fim != conteudo.Atual {
			ultimo = max(ultimo, int(math.Ceil(momento(e.Fim, true))))
		}
	}
	total := float64(ultimo - primeiro)
	pct := func(anos float64) float64 { return math.Max(0, math.Min(100, anos/total*100)) }
	texto := func(v float64) string { return strconv.FormatFloat(v, 'f', 1, 64) }

	for i, e := range comum.Experiencias {
		inicio, fim := momento(e.Inicio, false), hoje
		if e.Fim != conteudo.Atual {
			fim = momento(e.Fim, true)
		}
		largura := pct(math.Max(fim-inicio, larguraMinima))
		x := math.Min(pct(inicio-float64(primeiro)), 100-largura)
		empregos[i].Barra = barra{X: texto(x), Largura: texto(largura)}
	}

	passo := max(1, (ultimo-primeiro+3)/4)
	var eixo []marca
	for ano := primeiro; ano < ultimo; ano += passo {
		eixo = append(eixo, marca{X: texto(pct(float64(ano - primeiro))), Ano: ano})
	}
	return eixo
}
