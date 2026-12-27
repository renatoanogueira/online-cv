package editor

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/renatoanogueira/curriculo-online-publico/internal/site"
)

//go:embed tela.html
var tela string

// limite do corpo de uma gravação.
const limite = 1 << 20

type servidor struct {
	pasta, previa, token string
	hosts                []string
	trava                sync.Mutex // uma gravação ou prévia por vez

	// só no modo servidor
	sessoes    *sessoes
	remoto     *Remoto
	mcp        http.Handler
	tentativas *tentativas
}

func (s *servidor) ambiente() Ambiente {
	if s.remoto == nil {
		return Ambiente{Pasta: s.pasta}
	}
	return s.remoto.Ambiente
}

// novoServidor atende só a quem fala com um dos hosts locais (o que barra
// DNS rebinding) e, na API, só com o token que a própria tela recebeu (o que
// barra outro site aberto no navegador).
func novoServidor(pasta, previa string, porta int) *servidor {
	return &servidor{
		pasta: pasta, previa: previa, token: rand.Text(),
		hosts: []string{fmt.Sprintf("127.0.0.1:%d", porta), fmt.Sprintf("localhost:%d", porta)},
	}
}

func (s *servidor) local(valor string) bool {
	for _, h := range s.hosts {
		if valor == h {
			return true
		}
	}
	return false
}

func (s *servidor) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	origem := r.Header.Get("Origin")
	esquema := "http://"
	if s.remoto != nil {
		esquema = "https://"
		// o MCP também aceita a origem do Claude; quem o protege é a chave
		if r.URL.Path == "/mcp" && s.local(r.Host) && (origem == "" || origem == "https://claude.ai" || origem == "https://claude.com" || origem == esquema+r.Host) {
			s.atenderMCP(w, r)
			return
		}
		// o endereço antigo do editor só leva ao novo; o /mcp dele segue acima
		if s.antigo(r.Host) && r.URL.Path != "/mcp" {
			http.Redirect(w, r, "https://"+s.remoto.HostSite+raizDoEditor+"/", http.StatusFound)
			return
		}
	}
	if !s.local(r.Host) || (origem != "" && !s.local(strings.TrimPrefix(origem, esquema))) {
		http.Error(w, "endereço não aceito", http.StatusForbidden)
		return
	}
	caminho := r.URL.Path
	if s.remoto != nil {
		var atendido bool
		if caminho, atendido = s.porta(w, r); atendido {
			return
		}
	}
	switch {
	case caminho == "/" && r.Method == http.MethodGet:
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		pagina := strings.Replace(tela, "{{TOKEN}}", s.token, 1)
		if s.remoto == nil {
			// sem login não há o que encerrar
			pagina = strings.Replace(pagina, `id="sair-form"`, `id="sair-form" hidden`, 1)
		}
		fmt.Fprint(w, protegida(w, pagina))
	case strings.HasPrefix(caminho, "/previa/") && r.Method == http.MethodGet:
		// a prévia é a mesma origem do editor: não pode falar com a API
		w.Header().Set("Content-Security-Policy", "default-src 'self'; connect-src 'none'; frame-src 'none'; object-src 'none'; base-uri 'none'")
		// o FileServer recebe só o que vem depois de previa/
		copia := r.Clone(r.Context())
		copia.URL.Path, copia.URL.RawPath = strings.TrimPrefix(caminho, "/previa"), ""
		http.FileServer(http.Dir(s.previa)).ServeHTTP(w, copia)
	case strings.HasPrefix(caminho, "/api/"):
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Token")), []byte(s.token)) != 1 {
			http.Error(w, "recarregue a página do editor", http.StatusForbidden)
			return
		}
		interno := r.Clone(r.Context())
		interno.URL.Path = caminho
		s.api(w, interno)
	default:
		http.NotFound(w, r)
	}
}

// protegida manda o Content-Security-Policy de uma tela do programa: só rodam
// o <script> e o <style> que saem com ela, marcados com um número desta resposta.
func protegida(w http.ResponseWriter, pagina string) string {
	n := rand.Text()
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'nonce-"+n+"'; style-src 'nonce-"+n+"'; "+
		"connect-src 'self'; img-src 'self' data:; form-action 'self'; base-uri 'none'; frame-ancestors 'none'")
	return strings.NewReplacer("<script>", `<script nonce="`+n+`">`, "<style>", `<style nonce="`+n+`">`).Replace(pagina)
}

type pedido struct {
	Versao    string    `json:"versao"`
	Documento Documento `json:"documento"`
}

func (s *servidor) api(w http.ResponseWriter, r *http.Request) {
	s.trava.Lock()
	defer s.trava.Unlock()
	responder := func(codigo int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(codigo)
		json.NewEncoder(w).Encode(v)
	}
	falhar := func(codigo int, err error) { responder(codigo, map[string]string{"erro": err.Error()}) }
	ler := func(avisos []string) {
		// a versão vem antes: gravação entre as duas leituras vira recusa depois
		versao, err := Versao(s.pasta)
		if err != nil {
			falhar(http.StatusInternalServerError, err)
			return
		}
		d, idiomas, err := Ler(s.pasta)
		if err != nil {
			falhar(http.StatusInternalServerError, err)
			return
		}
		responder(http.StatusOK, map[string]any{"documento": d, "idiomas": idiomas, "versao": versao, "avisos": avisos, "servidor": s.remoto != nil})
	}
	switch {
	case r.URL.Path == "/api/documento" && r.Method == http.MethodGet:
		ler(nil)
	case r.URL.Path == "/api/documento" && r.Method == http.MethodPut:
		var p pedido
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, limite))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&p); err != nil || p.Versao == "" {
			falhar(http.StatusBadRequest, errors.New("pedido inválido"))
			return
		}
		avisos, err := SalvarCom(s.pasta, p.Documento, p.Versao, s.ambiente().registro("tela"))
		switch {
		case errors.Is(err, ErrMudou):
			falhar(http.StatusConflict, err)
		case err != nil:
			falhar(http.StatusUnprocessableEntity, err)
		default:
			ler(avisos)
		}
	case r.URL.Path == "/api/previa" && r.Method == http.MethodPost:
		if err := site.Previa(s.pasta, s.previa); err != nil {
			falhar(http.StatusUnprocessableEntity, err)
			return
		}
		responder(http.StatusOK, map[string]string{"url": "previa/"})
	case r.URL.Path == "/api/publicacao" && r.Method == http.MethodGet && s.remoto != nil:
		versao, lista, err := Mudancas(s.pasta, s.remoto.Fila)
		if err != nil {
			falhar(http.StatusInternalServerError, err)
			return
		}
		estado, err := LerEstado(s.remoto.Fila)
		if err != nil {
			falhar(http.StatusInternalServerError, err)
			return
		}
		historico, err := Historico(s.remoto.Historico)
		if err != nil {
			falhar(http.StatusInternalServerError, err)
			return
		}
		responder(http.StatusOK, map[string]any{"versao": versao, "mudancas": lista, "estado": estado, "historico": historico[:min(30, len(historico))]})
	case (r.URL.Path == "/api/publicar" || r.URL.Path == "/api/restaurar") && r.Method == http.MethodPost && s.remoto != nil:
		var p struct{ Versao, Nome string }
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, limite)).Decode(&p); err != nil {
			falhar(http.StatusBadRequest, errors.New("pedido inválido"))
			return
		}
		var err error
		if r.URL.Path == "/api/publicar" {
			err = Publicar(s.pasta, s.remoto.Fila, p.Versao, "tela")
		} else {
			err = Restaurar(s.pasta, p.Nome, s.ambiente().registro("tela"))
		}
		switch {
		case errors.Is(err, ErrMudou):
			falhar(http.StatusConflict, err)
		case err != nil:
			falhar(http.StatusUnprocessableEntity, err)
		default:
			responder(http.StatusOK, map[string]bool{"ok": true})
		}
	default:
		http.NotFound(w, r)
	}
}

// Servir abre o editor em 127.0.0.1, até o programa ser encerrado.
func Servir(pasta string, porta int) error {
	return abrir(pasta, func(previa string) (*servidor, string, string, error) {
		s := novoServidor(pasta, previa, porta)
		return s, s.hosts[0], fmt.Sprintf("editor em http://%s/ (só neste computador; Ctrl+C encerra)", s.hosts[0]), nil
	})
}

// ServirRemoto abre o editor do servidor: tela com senha e MCP com chave.
func ServirRemoto(c Remoto) error {
	if err := c.conferir(); err != nil {
		return err
	}
	return abrir(c.Pasta, func(previa string) (*servidor, string, string, error) {
		s, err := novoRemoto(c, previa)
		return s, c.Escuta, "editor do servidor em " + c.Escuta + " para " + c.HostSite + raizDoEditor, err
	})
}

func novoRemoto(c Remoto, previa string) (*servidor, error) {
	s := novoServidor(c.Pasta, previa, 0)
	s.hosts, s.remoto, s.tentativas, s.sessoes = []string{c.HostSite}, &c, novasTentativas(), novasSessoes()
	s.token = tokenDaTela(c)
	if c.Host != "" && c.Host != c.HostSite {
		s.hosts = append(s.hosts, c.Host)
	}
	var err error
	s.mcp, err = mcpRemoto(c.Ambiente)
	return s, err
}

func abrir(pasta string, novo func(previa string) (*servidor, string, string, error)) error {
	if _, _, err := Ler(pasta); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp("", "cv-previa-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	s, escuta, aviso, err := novo(filepath.Join(tmp, "dist"))
	if err != nil {
		return err
	}
	ouvinte, err := net.Listen("tcp", escuta)
	if err != nil {
		return err
	}
	fmt.Println(aviso)
	servico := &http.Server{Handler: s, ReadHeaderTimeout: 10 * time.Second, ReadTimeout: time.Minute}
	// Ctrl+C encerra com calma: a prévia é apagada
	ctx, parar := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer parar()
	go func() {
		<-ctx.Done()
		servico.Close()
	}()
	if err := servico.Serve(ouvinte); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
