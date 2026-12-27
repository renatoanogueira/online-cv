package editor

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/renatoanogueira/curriculo-online-publico/internal/site"
)

func TestFormatoDePDFDesconhecido(t *testing.T) {
	_, err := chamar(amb(t), "ver_texto_do_pdf", json.RawMessage(`{"formato":"docx"}`))
	if err == nil || !strings.Contains(err.Error(), "use ats ou visual") {
		t.Error("formato desconhecido:", err)
	}
}

func TestFalhaNoTextoDosPDFsAparece(t *testing.T) {
	comPDF, extrair := site.ComPDF, extrairTextos
	site.ComPDF = false
	extrairTextos = func(string, string, string, string) error { return errors.New("pdftotext quebrou") }
	defer func() { site.ComPDF, extrairTextos = comPDF, extrair }()
	a := amb(t)
	versao, err := Versao(a.Pasta)
	if err != nil {
		t.Fatal(err)
	}
	if err := Publicar(a.Pasta, a.Fila, versao, "teste"); err != nil {
		t.Fatal(err)
	}
	if err := Atender(a.Fila, filepath.Join(t.TempDir(), "dist")); err == nil {
		t.Error("a falha não chegou ao registro do programa")
	}
	estado := chamarOK(t, a, "estado_publicacao", `{}`)
	if !strings.Contains(estado, `"no ar"`) || !strings.Contains(estado, "pdftotext quebrou") {
		t.Error("estado sem o aviso:", estado)
	}
}

func TestEntrarJaLogadoVoltaAoEditor(t *testing.T) {
	s, _ := remoto(t)
	resposta, _ := entrar(t, s, "dono", strings.Repeat("s", 30))
	comSessao := func(r *http.Request) {
		r.Host = "cv.example.com"
		for _, c := range resposta.Cookies() {
			r.AddCookie(c)
		}
	}
	for _, preparar := range []func(*http.Request){comSessao, func(r *http.Request) { r.Host = "cv.example.com" }} {
		if cod, _ := pedir(t, s, "GET", "/editar/entrar", "", preparar); cod != http.StatusFound {
			t.Error("GET /editar/entrar:", cod)
		}
	}
}

func TestTelasMandamCSP(t *testing.T) {
	marcado := regexp.MustCompile(`<(script|style) nonce="([A-Z2-7]+)">`)
	for nome, pagina := range map[string]string{"entrada": telaDeEntrada, "editor": tela} {
		w := httptest.NewRecorder()
		saida := protegida(w, pagina)
		achados := marcado.FindAllStringSubmatch(saida, -1)
		if len(achados) != 2 || strings.Contains(saida, "<script>") || strings.Contains(saida, "<style>") {
			t.Fatal(nome, "nem tudo foi marcado:", len(achados))
		}
		csp := w.Header().Get("Content-Security-Policy")
		for _, a := range achados {
			if !strings.Contains(csp, "'nonce-"+a[2]+"'") {
				t.Error(nome, "número fora do cabeçalho")
			}
		}
		if strings.Contains(csp, "unsafe") {
			t.Error(nome, csp)
		}
	}
}

func TestPaginasServidasMandamCSP(t *testing.T) {
	s, _ := remoto(t)
	resposta, _ := entrar(t, s, "dono", strings.Repeat("s", 30))
	for nome, cookies := range map[string][]*http.Cookie{"sem sessão": nil, "com sessão": resposta.Cookies()} {
		r, err := http.NewRequest("GET", s.URL+"/editar/", nil)
		if err != nil {
			t.Fatal(err)
		}
		r.Host = "cv.example.com"
		for _, c := range cookies {
			r.AddCookie(c)
		}
		pagina, err := s.Client().Do(r)
		if err != nil {
			t.Fatal(err)
		}
		pagina.Body.Close()
		if csp := pagina.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "script-src 'nonce-") {
			t.Error(nome, "sem CSP:", csp)
		}
	}
}
