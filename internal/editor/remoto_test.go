package editor

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/renatoanogueira/curriculo-online-publico/internal/site"
)

func remoto(t *testing.T) (*httptest.Server, Remoto) {
	t.Helper()
	base := t.TempDir()
	c := Remoto{
		Ambiente: Ambiente{Pasta: pasta(t), Historico: filepath.Join(base, "historico"), Fila: filepath.Join(base, "fila")},
		HostSite: "cv.example.com", Host: "editar.example.com", Usuario: "dono",
		Senha: strings.Repeat("s", 30), Chave: strings.Repeat("c", 30),
	}
	if err := os.Mkdir(c.Fila, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := c.conferir(); err != nil {
		t.Fatal(err)
	}
	s, err := novoRemoto(c, filepath.Join(base, "previa"))
	if err != nil {
		t.Fatal(err)
	}
	teste := httptest.NewServer(s)
	// o redirecionamento é o que se confere, não o que há do outro lado
	teste.Client().CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	t.Cleanup(teste.Close)
	return teste, c
}

func pedir(t *testing.T, s *httptest.Server, metodo, caminho, corpo string, preparar func(*http.Request)) (int, string) {
	t.Helper()
	r, err := http.NewRequest(metodo, s.URL+caminho, strings.NewReader(corpo))
	if err != nil {
		t.Fatal(err)
	}
	r.Host = "editar.example.com"
	if preparar != nil {
		preparar(r)
	}
	resposta, err := s.Client().Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer resposta.Body.Close()
	dados, _ := io.ReadAll(resposta.Body)
	return resposta.StatusCode, string(dados)
}

// naoSeguir devolve o redirecionamento em vez de ir atrás dele.
func entrar(t *testing.T, s *httptest.Server, usuario, senha string) (*http.Response, string) {
	t.Helper()
	cliente := *s.Client()
	cliente.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	r, err := http.NewRequest("POST", s.URL+"/editar/entrar", strings.NewReader(url.Values{"usuario": {usuario}, "senha": {senha}}.Encode()))
	if err != nil {
		t.Fatal(err)
	}
	r.Host = "cv.example.com"
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("Origin", "https://cv.example.com")
	resposta, err := cliente.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer resposta.Body.Close()
	dados, _ := io.ReadAll(resposta.Body)
	return resposta, string(dados)
}

func TestLoginDoEditor(t *testing.T) {
	s, c := remoto(t)
	site := func(r *http.Request) { r.Host = "cv.example.com" }
	if cod, corpo := pedir(t, s, "GET", "/editar/", "", site); cod != 200 || !strings.Contains(corpo, `name="senha"`) || strings.Contains(corpo, "X-Token") {
		t.Error("sem sessão não veio a tela de entrada:", cod)
	}
	for _, caminho := range []string{"/", "/api/documento", "/editarx", "/previa/"} {
		if cod, _ := pedir(t, s, "GET", caminho, "", site); cod != 404 {
			t.Error(caminho, "no endereço do site:", cod)
		}
	}
	if cod, _ := pedir(t, s, "GET", "/editar/api/documento", "", site); cod != 401 {
		t.Error("API sem sessão:", cod)
	}
	if resposta, _ := entrar(t, s, c.Usuario, "errada"); resposta.StatusCode != 401 || len(resposta.Cookies()) != 0 {
		t.Error("senha errada:", resposta.StatusCode)
	}
	resposta, _ := entrar(t, s, c.Usuario, c.Senha)
	if resposta.StatusCode != 303 || len(resposta.Cookies()) != 1 {
		t.Fatal("não entrou:", resposta.StatusCode)
	}
	k := resposta.Cookies()[0]
	if !k.HttpOnly || !k.Secure || k.Path != "/editar" || k.SameSite != http.SameSiteStrictMode {
		t.Error("cookie sem proteção:", k)
	}
	logado := func(r *http.Request) { site(r); r.AddCookie(k) }
	cod, tela := pedir(t, s, "GET", "/editar/", "", logado)
	_, depois, ok := strings.Cut(tela, "const TOKEN = '")
	if cod != 200 || !ok {
		t.Fatal("o editor não veio:", cod)
	}
	token, _, _ := strings.Cut(depois, "'")
	if cod, _ := pedir(t, s, "GET", "/editar/api/documento", "", logado); cod != 403 {
		t.Error("API sem token:", cod)
	}
	comToken := func(r *http.Request) { logado(r); r.Header.Set("X-Token", token) }
	if cod, corpo := pedir(t, s, "GET", "/editar/api/documento", "", comToken); cod != 200 || !strings.Contains(corpo, "documento") {
		t.Error("API com sessão e token:", cod, corpo)
	}
	if cod, corpo := pedir(t, s, "POST", "/editar/api/previa", "", comToken); cod != 200 || !strings.Contains(corpo, `"previa/"`) {
		t.Error("prévia:", cod, corpo)
	}
	if cod, corpo := pedir(t, s, "GET", "/editar/previa/", "", logado); cod != 200 || !strings.Contains(corpo, "<html") {
		t.Error("a prévia não abriu:", cod)
	}
	pedir(t, s, "POST", "/editar/sair", "", logado)
	if cod, _ := pedir(t, s, "GET", "/editar/api/documento", "", comToken); cod != 401 {
		t.Error("o cookie vale depois de sair:", cod)
	}
	for range 10 {
		entrar(t, s, c.Usuario, "errada")
	}
	if resposta, _ := entrar(t, s, c.Usuario, "errada"); resposta.StatusCode != 429 {
		t.Error("sem limite de tentativas:", resposta.StatusCode)
	}
	if resposta, _ := entrar(t, s, c.Usuario, c.Senha); resposta.StatusCode != 303 {
		t.Error("o limite barrou quem tem a senha certa:", resposta.StatusCode)
	}
}

func TestRemotoPedeSenhaEChave(t *testing.T) {
	s, c := remoto(t)
	// a senha da tela não abre o MCP
	senha := func(r *http.Request) { r.SetBasicAuth(c.Usuario, c.Senha) }
	lista := `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`
	cabecalhos := func(chave string) func(*http.Request) {
		return func(r *http.Request) {
			r.Header.Set("Authorization", "Bearer "+chave)
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("Accept", "application/json, text/event-stream")
		}
	}
	if cod, _ := pedir(t, s, "POST", "/mcp", lista, senha); cod != 401 {
		t.Error("MCP com a senha da tela:", cod)
	}
	cod, corpo := pedir(t, s, "POST", "/mcp", lista, cabecalhos(c.Chave))
	if cod != 200 || !strings.Contains(corpo, `"publicar"`) || !strings.Contains(corpo, `"restaurar"`) {
		t.Error("MCP com a chave:", cod, corpo)
	}
	ler := `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"ver_mudancas","arguments":{}}}`
	if cod, corpo := pedir(t, s, "POST", "/mcp", ler, cabecalhos(c.Chave)); cod != 200 || !strings.Contains(corpo, "versao") {
		t.Error("ver_mudancas:", cod, corpo)
	}
	if cod, _ := pedir(t, s, "POST", "/mcp", lista, func(r *http.Request) { r.Host = "outro.example.com"; cabecalhos(c.Chave)(r) }); cod != 403 {
		t.Error("outro host:", cod)
	}
	if cod, _ := pedir(t, s, "POST", "/mcp", lista, func(r *http.Request) { r.Header.Set("Origin", "https://mal.example.com"); cabecalhos(c.Chave)(r) }); cod != 403 {
		t.Error("outra origem:", cod)
	}
	for range 10 {
		pedir(t, s, "POST", "/mcp", lista, cabecalhos("errada"))
	}
	if cod, _ := pedir(t, s, "POST", "/mcp", lista, cabecalhos("errada")); cod != 429 {
		t.Error("sem limite de tentativas:", cod)
	}
	if cod, _ := pedir(t, s, "POST", "/mcp", lista, cabecalhos(c.Chave)); cod != 200 {
		t.Error("o limite barrou quem tem a chave certa:", cod)
	}
}

// Um hash com muitos dígitos no pedido não pode ser lido como telefone.
func TestVersaoQuePareceTelefone(t *testing.T) {
	antes := site.ComPDF
	site.ComPDF = false
	defer func() { site.ComPDF = antes }()
	_, c := remoto(t)
	pedido := filepath.Join(c.Fila, "pedido")
	if err := copiarConteudo(c.Pasta, filepath.Join(pedido, pastaDoPedido)); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pedido, arquivoDoPedido), []byte(`{"versao":"912345678901234567","quem":"tela"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Atender(c.Fila, filepath.Join(t.TempDir(), "dist")); err != nil {
		t.Fatal(err)
	}
}

func TestPublicarEDesfazer(t *testing.T) {
	antes := site.ComPDF
	site.ComPDF = false
	defer func() { site.ComPDF = antes }()
	_, c := remoto(t)
	destino := filepath.Join(t.TempDir(), "dist")
	publicar := func() {
		versao, _, err := Mudancas(c.Pasta, c.Fila)
		if err != nil {
			t.Fatal(err)
		}
		if err := Publicar(c.Pasta, c.Fila, versao, "claude"); err != nil {
			t.Fatal(err)
		}
		if err := Atender(c.Fila, destino); err != nil {
			t.Fatal(err)
		}
	}
	publicar()
	if _, m, err := Mudancas(c.Pasta, c.Fila); err != nil || len(m) != 0 {
		t.Fatalf("depois de publicar: %v %v", m, err)
	}
	visto, _, _ := Mudancas(c.Pasta, c.Fila)
	d := ler(t, c.Pasta)
	original := d.Nome
	d.Nome = "Outro Nome"
	if _, err := SalvarCom(c.Pasta, d, "", c.registro("tela")); err != nil {
		t.Fatal(err)
	}
	if err := Publicar(c.Pasta, c.Fila, visto, "tela"); !errors.Is(err, ErrMudou) {
		t.Error("publicou uma versão que não foi vista:", err)
	}
	if _, m, _ := Mudancas(c.Pasta, c.Fila); len(m) == 0 {
		t.Error("não mostrou a mudança")
	}
	publicar()
	if e, err := LerEstado(c.Fila); err != nil || e.Situacao != "no ar" || e.Quem != "claude" {
		t.Fatalf("estado: %+v %v", e, err)
	}
	pagina, err := os.ReadFile(filepath.Join(destino, "index.html"))
	if err != nil || !strings.Contains(string(pagina), "Outro Nome") {
		t.Fatal("a publicação não saiu", err)
	}
	historico, err := Historico(c.Historico)
	if err != nil || len(historico) != 1 || historico[0].Quem != "tela" {
		t.Fatalf("histórico: %+v %v", historico, err)
	}
	if err := Restaurar(c.Pasta, "../fora", c.registro("tela")); err == nil {
		t.Error("aceitou caminho fora do histórico")
	}
	if err := Restaurar(c.Pasta, historico[0].Nome, c.registro("claude")); err != nil {
		t.Fatal(err)
	}
	if ler(t, c.Pasta).Nome != original {
		t.Error("não restaurou")
	}
}

// O endereço antigo leva a tela para a rota nova e continua atendendo o MCP,
// que também responde no endereço do site.
func TestEnderecoAntigo(t *testing.T) {
	s, c := remoto(t)
	cod, corpo := pedir(t, s, "GET", "/", "", nil)
	if cod != 302 || !strings.Contains(corpo, "https://cv.example.com/editar/") {
		t.Error("o endereço antigo não redireciona:", cod, corpo)
	}
	lista := `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`
	for _, host := range []string{"cv.example.com", "editar.example.com"} {
		cod, corpo := pedir(t, s, "POST", "/mcp", lista, func(r *http.Request) { r.Host = host; comChave(c.Chave)(r) })
		if cod != 200 || !strings.Contains(corpo, `"ver_texto"`) {
			t.Error("MCP em", host, cod, corpo)
		}
	}
}

// Depois de um reinício, a tela aberta antes volta a gravar com um novo login.
func TestTokenSobreviveAoReinicio(t *testing.T) {
	_, c := remoto(t)
	antes, err := novoRemoto(c, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	depois, err := novoRemoto(c, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if antes.token != depois.token || strings.Contains(antes.token, c.Senha) {
		t.Error("token:", antes.token, depois.token)
	}
}
