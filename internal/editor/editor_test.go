package editor

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/renatoanogueira/curriculo-online-publico/internal/conteudo"
)

// pasta copia o exemplo fictício e acrescenta um segundo idioma.
func pasta(t *testing.T) string {
	t.Helper()
	d := t.TempDir()
	for _, nome := range []string{"comum.yaml", "pt.yaml"} {
		dados, err := os.ReadFile(filepath.Join("..", "conteudo", "testdata", nome))
		if err != nil {
			t.Fatal(err)
		}
		destinos := []string{nome}
		if nome == "pt.yaml" {
			destinos = append(destinos, "en.yaml")
		}
		for _, destino := range destinos {
			if err := os.WriteFile(filepath.Join(d, destino), dados, 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	return d
}

func ler(t *testing.T, de string) Documento {
	t.Helper()
	d, _, err := Ler(de)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func versao(t *testing.T, de string) string {
	t.Helper()
	v, err := Versao(de)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func ambos(valor string) Texto  { return Texto{"pt": valor, "en": valor} }
func linhas(v ...string) Linhas { return Linhas{"pt": v, "en": v} }

func TestSalvarSemMudarNaoEscreve(t *testing.T) {
	de := pasta(t)
	antes := versao(t, de)
	if _, err := Salvar(de, ler(t, de), antes); err != nil {
		t.Fatal(err)
	}
	if versao(t, de) != antes {
		t.Error("regravou sem mudança")
	}
}

// A primeira gravação não perde nem troca nada do documento.
func TestIdaEVolta(t *testing.T) {
	de := pasta(t)
	d := ler(t, de)
	d.Nome = "Outra Pessoa"
	if _, err := Salvar(de, d, ""); err != nil {
		t.Fatal(err)
	}
	volta := ler(t, de)
	d.Atualizado = volta.Atualizado
	a, _ := json.Marshal(d)
	b, _ := json.Marshal(volta)
	if !bytes.Equal(a, b) {
		t.Errorf("mudou na volta:\n%s\n%s", a, b)
	}
}

func TestAdicionarAlterarReordenarRemover(t *testing.T) {
	de := pasta(t)
	d := ler(t, de)
	d.Links = append(d.Links, conteudo.Link{Nome: "Blog Novo", URL: "https://example.com/blog"})
	d.Competencias = append(d.Competencias, Competencia{Nome: ambos("Grupo Novo"), Itens: linhas("Um", " ", "Dois")})
	d.Experiencias = append([]Experiencia{{Empresa: "Empresa Nova", Inicio: "2020", Fim: "atual", Cargo: ambos("Cargo"), Local: ambos(""), Itens: linhas("Fez algo")}}, d.Experiencias...)
	d.Certificacoes = append(d.Certificacoes, Certificacao{Nome: ambos("Selo Novo")})
	d.Formacao = append(d.Formacao, Formacao{Instituicao: "Escola Nova", Inicio: "2000", Curso: ambos("Curso Novo")})
	d.Idiomas = append(d.Idiomas, Idioma{Nome: ambos("Italiano"), Nivel: ambos("A1")})
	d.Perfil = Texto{"pt": "Perfil mudado.", "en": d.Perfil["en"]}
	avisos, err := Salvar(de, d, versao(t, de))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(avisos, []string{"perfil: o português mudou e o EN não"}) {
		t.Errorf("avisos: %q", avisos)
	}
	d = ler(t, de)
	if d.Experiencias[0].ID != "empresa-nova" || d.Links[len(d.Links)-1].ID != "blog-novo" {
		t.Errorf("ids: %q %q", d.Experiencias[0].ID, d.Links[len(d.Links)-1].ID)
	}
	if got := d.Competencias[len(d.Competencias)-1].Itens["pt"]; len(got) != 2 {
		t.Errorf("linha vazia ficou: %q", got)
	}
	ultimo := d.Competencias[len(d.Competencias)-1].ID
	d.Competencias[0], d.Competencias[len(d.Competencias)-1] = d.Competencias[len(d.Competencias)-1], d.Competencias[0]
	d.Links, d.Certificacoes, d.Formacao, d.Idiomas = d.Links[:len(d.Links)-1], d.Certificacoes[:len(d.Certificacoes)-1], nil, nil
	d.Experiencias = d.Experiencias[1:]
	if _, err := Salvar(de, d, versao(t, de)); err != nil {
		t.Fatal(err)
	}
	d = ler(t, de)
	if d.Competencias[0].ID != ultimo || len(d.Formacao) != 0 || d.Experiencias[0].ID == "empresa-nova" {
		t.Errorf("reordenar ou remover falhou: %+v", d.Competencias[0])
	}
}

// Documento reprovado não toca nos arquivos.
func TestErroNaoGrava(t *testing.T) {
	de := pasta(t)
	antes := versao(t, de)
	for nome, estragar := range map[string]func(*Documento){
		"nome vazio":        func(d *Documento) { d.Nome = "" },
		"data errada":       func(d *Documento) { d.Experiencias[0].Inicio = "ontem" },
		"linha só no pt":    func(d *Documento) { d.Experiencias[0].Itens["pt"] = append(d.Experiencias[0].Itens["pt"], "Extra") },
		"fora de ordem":     func(d *Documento) { d.Experiencias[0], d.Experiencias[1] = d.Experiencias[1], d.Experiencias[0] },
		"telefone no texto": func(d *Documento) { d.Perfil = ambos("Ligue 912 345 678") },
		"link sem https":    func(d *Documento) { d.Links[0].URL = "javascript:alert(1)" },
	} {
		d := ler(t, de)
		estragar(&d)
		if _, err := Salvar(de, d, antes); err == nil {
			t.Errorf("%s: gravou", nome)
		}
		if versao(t, de) != antes {
			t.Fatalf("%s: os arquivos mudaram", nome)
		}
	}
}

func TestVersaoVelhaERecusada(t *testing.T) {
	de := pasta(t)
	velha, d := versao(t, de), ler(t, de)
	d.Nome = "Primeira"
	if _, err := Salvar(de, d, velha); err != nil {
		t.Fatal(err)
	}
	d.Nome = "Segunda"
	if _, err := Salvar(de, d, velha); !errors.Is(err, ErrMudou) {
		t.Errorf("aceitou versão velha: %v", err)
	}
}

func TestServidorSoAtendeATela(t *testing.T) {
	de := pasta(t)
	s := novoServidor(de, filepath.Join(t.TempDir(), "dist"), 8766)
	pedir := func(metodo, caminho, host, origem, token string, corpo []byte) *httptest.ResponseRecorder {
		r := httptest.NewRequest(metodo, caminho, bytes.NewReader(corpo))
		r.Host = host
		if origem != "" {
			r.Header.Set("Origin", origem)
		}
		r.Header.Set("X-Token", token)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w
	}
	const h = "127.0.0.1:8766"
	for nome, w := range map[string]*httptest.ResponseRecorder{
		"outro host":   pedir("GET", "/", "atacante.example:8766", "", "", nil),
		"outra origem": pedir("GET", "/api/documento", h, "https://atacante.example", s.token, nil),
		"sem token":    pedir("GET", "/api/documento", h, "", "", nil),
		"token errado": pedir("PUT", "/api/documento", h, "", "x", []byte("{}")),
	} {
		if w.Code != http.StatusForbidden {
			t.Errorf("%s: %d", nome, w.Code)
		}
	}
	if w := pedir("GET", "/", h, "", "", nil); w.Code != 200 || !strings.Contains(w.Body.String(), s.token) {
		t.Error("a tela não veio com o token")
	}
	w := pedir("GET", "/api/documento", h, "http://"+h, s.token, nil)
	var p pedido
	if err := json.Unmarshal(w.Body.Bytes(), &p); err != nil || w.Code != 200 {
		t.Fatal(w.Code, err)
	}
	p.Documento.Nome = "Pela Tela"
	corpo, _ := json.Marshal(p)
	if w := pedir("PUT", "/api/documento", h, "http://"+h, s.token, corpo); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if ler(t, de).Nome != "Pela Tela" {
		t.Error("não gravou")
	}
	if w := pedir("PUT", "/api/documento", h, "", s.token, corpo); w.Code != http.StatusConflict {
		t.Error("versão velha:", w.Code)
	}
	if w := pedir("PUT", "/api/documento", h, "", s.token, bytes.Repeat([]byte("a"), limite+10)); w.Code != http.StatusBadRequest {
		t.Error("corpo grande:", w.Code)
	}
	if w := pedir("POST", "/api/previa", h, "", s.token, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := pedir("GET", "/previa/", h, "", "", nil); w.Code != 200 || !strings.Contains(w.Body.String(), "Pela Tela") {
		t.Error("a prévia não mostra o que foi salvo:", w.Code)
	}
}

func TestMCP(t *testing.T) {
	de := pasta(t)
	chamada := func(nome, args string) string {
		return `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"` + nome + `","arguments":` + args + `}}`
	}
	entrada := strings.Join([]string{
		`{"jsonrpc":"2.0","id":0,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		chamada("ler_curriculo", `{}`),
		chamada("gravar_bloco", `{"secao":"experiencias","bloco":{"empresa":"Do Claude","inicio":"2012","fim":"2012","cargo":{"pt":"C","en":"C"},"itens":{"pt":["x"],"en":["x"]}}}`),
		chamada("gravar_campos", `{"campos":{"titulo":{"en":"New title"}}}`),
		chamada("mover_bloco", `{"secao":"competencias","id":"nao-existe","posicao":1}`),
		chamada("gravar_bloco", `{"secao":"experiencias","bloco":{"empreza":"errado"}}`),
		chamada("remover_bloco", `{"secao":"experiencias","id":"do-claude"}`),
	}, "\n")
	var saida bytes.Buffer
	if err := MCP(de, strings.NewReader(entrada), &saida); err != nil {
		t.Fatal(err)
	}
	respostas := strings.Split(strings.TrimSpace(saida.String()), "\n")
	if len(respostas) != 8 {
		t.Fatalf("%d respostas:\n%s", len(respostas), saida.String())
	}
	if strings.Contains(respostas[2], "000 000") {
		t.Error("o telefone foi para a conversa")
	}
	for i, erro := range map[int]bool{3: false, 4: false, 5: true, 6: true, 7: false} {
		if strings.Contains(respostas[i], `"isError":true`) != erro {
			t.Errorf("resposta %d: %s", i, respostas[i])
		}
	}
	d := ler(t, de)
	if d.Titulo["en"] != "New title" || d.Titulo["pt"] == "New title" || d.Telefone.Numero == "" {
		t.Errorf("campos: %+v", d.Titulo)
	}
}

// Gravações ao mesmo tempo com a mesma versão: só uma passa, e o conteúdo
// continua legível.
func TestGravacoesSimultaneas(t *testing.T) {
	de := pasta(t)
	for rodada := range 10 {
		v, d := versao(t, de), ler(t, de)
		resultados := make(chan error, 2)
		for _, nome := range []string{"Um", "Dois"} {
			copia := d
			copia.Nome = fmt.Sprintf("%s %d", nome, rodada)
			go func() {
				_, err := Salvar(de, copia, v)
				resultados <- err
			}()
		}
		a, b := <-resultados, <-resultados
		if (a == nil) == (b == nil) || !(errors.Is(a, ErrMudou) || errors.Is(b, ErrMudou)) {
			t.Fatalf("rodada %d: %v / %v", rodada, a, b)
		}
		ler(t, de)
	}
}

func TestIdiomaDesconhecido(t *testing.T) {
	de := pasta(t)
	d := ler(t, de)
	d.Titulo = Texto{"pt": d.Titulo["pt"], "en": d.Titulo["en"], "EN": "Lost"}
	if _, err := Salvar(de, d, ""); err == nil {
		t.Error("aceitou idioma que não existe")
	}
}
