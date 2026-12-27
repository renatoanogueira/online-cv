package editor

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/renatoanogueira/curriculo-online-publico/internal/site"
)

func comChave(chave string) func(*http.Request) {
	return func(r *http.Request) {
		r.Header.Set("Authorization", "Bearer "+chave)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Accept", "application/json, text/event-stream")
	}
}

func amb(t *testing.T) Ambiente {
	t.Helper()
	base := t.TempDir()
	a := Ambiente{Pasta: pasta(t), Historico: filepath.Join(base, "historico"), Fila: filepath.Join(base, "fila")}
	if err := os.Mkdir(a.Fila, 0o755); err != nil {
		t.Fatal(err)
	}
	return a
}

func chamarOK(t *testing.T, a Ambiente, nome, args string) string {
	t.Helper()
	texto, err := chamar(a, nome, json.RawMessage(args))
	if err != nil {
		t.Fatalf("%s %s: %v", nome, args, err)
	}
	return texto
}

func TestTelefoneSoVemQuandoPublicado(t *testing.T) {
	a := amb(t)
	numero := ler(t, a.Pasta).Telefone.Numero
	oculto := chamarOK(t, a, "ler_curriculo", `{}`)
	if strings.Contains(oculto, numero) || !strings.Contains(oculto, `"cadastrado": true`) {
		t.Error("oculto:", oculto)
	}
	if strings.Contains(chamarOK(t, a, "ver_texto", `{}`), numero) {
		t.Error("o texto trouxe o número oculto")
	}
	// envio parcial: liga sem apagar o número
	chamarOK(t, a, "gravar_campos", `{"campos":{"telefone":{"publicar":true}}}`)
	if d := ler(t, a.Pasta).Telefone; d.Numero != numero || !d.Publicar {
		t.Fatalf("telefone: %+v", d)
	}
	for _, nome := range []string{"ler_curriculo", "ver_texto"} {
		if !strings.Contains(chamarOK(t, a, nome, `{}`), numero) {
			t.Error(nome, "sem o número publicado")
		}
	}
	// nulo não apaga
	chamarOK(t, a, "gravar_campos", `{"campos":{"telefone":null}}`)
	if ler(t, a.Pasta).Telefone.Numero != numero {
		t.Error("nulo apagou o número")
	}
}

func TestVerTexto(t *testing.T) {
	a := amb(t)
	d := ler(t, a.Pasta)
	texto := chamarOK(t, a, "ver_texto", `{"idioma":"en"}`)
	resto := texto
	for _, trecho := range []string{d.Nome, d.Perfil["en"], d.Experiencias[0].Itens["en"][0], d.Experiencias[1].Empresa, d.Formacao[0].Instituicao} {
		_, depois, ok := strings.Cut(resto, trecho)
		if !ok {
			t.Fatalf("falta ou está fora de ordem %q em:\n%s", trecho, texto)
		}
		resto = depois
	}
	if strings.Contains(texto, "<") || strings.Contains(texto, "&#") {
		t.Error("sobrou marcação:", texto)
	}
	for _, args := range []string{`{"idioma":"fr"}`, `{"fonte":"outra"}`, `{"fonte":"publicado"}`} {
		if _, err := chamar(a, "ver_texto", json.RawMessage(args)); err == nil {
			t.Error("aceitou", args)
		}
	}
	if _, err := chamar(a, "ver_texto_do_pdf", json.RawMessage(`{}`)); err == nil || !strings.Contains(err.Error(), "ainda não") {
		t.Error("sem publicação:", err)
	}
}

func TestRegressaoEntrePublicadoEGravado(t *testing.T) {
	antes := site.ComPDF
	site.ComPDF = false
	defer func() { site.ComPDF = antes }()
	a := amb(t)
	versao, _, err := Mudancas(a.Pasta, a.Fila)
	if err != nil {
		t.Fatal(err)
	}
	if err := Publicar(a.Pasta, a.Fila, versao, "claude"); err != nil {
		t.Fatal(err)
	}
	if err := Atender(a.Fila, filepath.Join(t.TempDir(), "dist")); err != nil {
		t.Fatal(err)
	}
	chamarOK(t, a, "gravar_campos", `{"campos":{"perfil":{"pt":"Perfil novo."}}}`)
	if strings.Contains(chamarOK(t, a, "ver_texto", `{"fonte":"publicado"}`), "Perfil novo.") {
		t.Error("o publicado mudou sem publicar")
	}
	if !strings.Contains(chamarOK(t, a, "ver_texto", `{"fonte":"gravado"}`), "Perfil novo.") {
		t.Error("o gravado não mostra a mudança")
	}
}

// Cada campo que um bloco aceita está no esquema da sua seção.
func TestEsquemaDoBlocoSegueAsStructs(t *testing.T) {
	variantes := esquemaDoBloco()["anyOf"].([]any)
	if len(variantes) != len(secoes) {
		t.Fatal("uma variante por seção:", len(variantes))
	}
	for i, v := range variantes {
		campos := v.(map[string]any)["properties"].(map[string]any)
		tipo := tiposDasSecoes[i]
		for j := range tipo.NumField() {
			nome, _, _ := strings.Cut(tipo.Field(j).Tag.Get("json"), ",")
			if _, ok := campos[nome]; !ok {
				t.Errorf("%s: falta %q", secoes[i], nome)
			}
		}
	}
	link := variantes[0].(map[string]any)["properties"].(map[string]any)["nome"]
	if !reflect.DeepEqual(link, map[string]any{"type": "string"}) {
		t.Error("o nome do link não é traduzível:", link)
	}
}

func TestInstrucoesNosDoisMCP(t *testing.T) {
	var saida strings.Builder
	if err := MCP(pasta(t), strings.NewReader(`{"jsonrpc":"2.0","id":0,"method":"initialize","params":{}}`), &saida); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(saida.String(), "ver_texto") || strings.Contains(saida.String(), "publicar,") {
		t.Error("local:", saida.String())
	}
	s, c := remoto(t)
	inicio := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}`
	_, corpo := pedir(t, s, "POST", "/mcp", inicio, comChave(c.Chave))
	if !strings.Contains(corpo, "ver_texto_do_pdf") {
		t.Error("remoto:", corpo)
	}
}

// ver_mudancas só mostra número que é público: o de antes pelo que está no ar,
// o de depois pelo que está gravado.
func TestMudancasNaoVazamTelefone(t *testing.T) {
	antes := site.ComPDF
	site.ComPDF = false
	defer func() { site.ComPDF = antes }()
	const velho, novo = "+000 111 111 111", "+000 222 222 222"
	for _, noAr := range []bool{false, true} {
		for _, gravado := range []bool{false, true} {
			a := amb(t)
			gravar := func(numero string, publicar bool) {
				chamarOK(t, a, "gravar_campos", fmt.Sprintf(`{"campos":{"telefone":{"numero":%q,"publicar":%t}}}`, numero, publicar))
			}
			gravar(velho, noAr)
			versao, _, err := Mudancas(a.Pasta, a.Fila)
			if err != nil {
				t.Fatal(err)
			}
			if err := Publicar(a.Pasta, a.Fila, versao, "claude"); err != nil {
				t.Fatal(err)
			}
			if err := Atender(a.Fila, filepath.Join(t.TempDir(), "dist")); err != nil {
				t.Fatal(err)
			}
			gravar(novo, gravado)
			texto := chamarOK(t, a, "ver_mudancas", `{}`)
			if strings.Contains(texto, velho) != noAr || strings.Contains(texto, novo) != gravado {
				t.Errorf("no ar %t, gravado %t: %s", noAr, gravado, texto)
			}
		}
	}
}
