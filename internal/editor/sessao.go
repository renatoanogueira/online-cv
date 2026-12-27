package editor

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"
)

//go:embed entrar.html
var telaDeEntrada string

const (
	// raizDoEditor é a rota do editor no endereço do site.
	raizDoEditor  = "/editar"
	cookieSessao  = "__Secure-sessao"
	duracaoSessao = 7 * 24 * time.Hour
)

// sessoes ficam na memória: reiniciar o programa pede a senha de novo.
type sessoes struct {
	sync.Mutex
	validas map[string]time.Time // valor do cookie -> quando vence
}

func novasSessoes() *sessoes { return &sessoes{validas: map[string]time.Time{}} }

func (s *sessoes) abrir() string {
	s.Lock()
	defer s.Unlock()
	for v, fim := range s.validas {
		if time.Now().After(fim) {
			delete(s.validas, v)
		}
	}
	v := rand.Text()
	s.validas[v] = time.Now().Add(duracaoSessao)
	return v
}

func (s *sessoes) vale(r *http.Request) bool {
	c, err := r.Cookie(cookieSessao)
	if err != nil {
		return false
	}
	s.Lock()
	defer s.Unlock()
	return time.Now().Before(s.validas[c.Value])
}

func (s *sessoes) fechar(r *http.Request) {
	if c, err := r.Cookie(cookieSessao); err == nil {
		s.Lock()
		defer s.Unlock()
		delete(s.validas, c.Value)
	}
}

func cookie(valor string, idade int) *http.Cookie {
	return &http.Cookie{Name: cookieSessao, Value: valor, Path: raizDoEditor, MaxAge: idade,
		HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode}
}

// antigo diz se o pedido veio pelo endereço que era só do editor.
func (s *servidor) antigo(host string) bool {
	return host == s.remoto.Host && s.remoto.Host != s.remoto.HostSite
}

// tokenDaTela não muda quando o programa reinicia: uma tela aberta antes, com
// texto por salvar, volta a gravar depois de o dono entrar de novo. Só quem tem
// sessão o recebe.
func tokenDaTela(c Remoto) string {
	soma := hmac.New(sha256.New, []byte(c.Senha))
	soma.Write([]byte("token da tela " + c.HostSite))
	return hex.EncodeToString(soma.Sum(nil))
}

// porta confere a sessão no modo servidor. Devolve o caminho já sem /editar, ou
// atendido quando a resposta já foi dada.
func (s *servidor) porta(w http.ResponseWriter, r *http.Request) (caminho string, atendido bool) {
	w.Header().Set("X-Robots-Tag", "noindex, nofollow")
	w.Header().Set("Cache-Control", "no-store, no-transform")
	if r.URL.Path == raizDoEditor {
		http.Redirect(w, r, raizDoEditor+"/", http.StatusFound)
		return "", true
	}
	caminho, ok := strings.CutPrefix(r.URL.Path, raizDoEditor)
	if !ok || !strings.HasPrefix(caminho, "/") {
		http.NotFound(w, r)
		return "", true
	}
	switch {
	case caminho == "/entrar" && r.Method == http.MethodPost:
		s.entrar(w, r)
	case caminho == "/sair" && r.Method == http.MethodPost:
		s.sessoes.fechar(r)
		http.SetCookie(w, cookie("", -1))
		http.Redirect(w, r, raizDoEditor+"/", http.StatusSeeOther)
	case caminho == "/entrar":
		http.Redirect(w, r, raizDoEditor+"/", http.StatusFound)
	case s.sessoes.vale(r):
		return caminho, false
	case caminho == "/":
		pedirSenha(w, http.StatusOK, "")
	case strings.HasPrefix(caminho, "/api/"):
		http.Error(w, "sua sessão acabou: entre de novo em outra aba e salve outra vez", http.StatusUnauthorized)
	default:
		http.Redirect(w, r, raizDoEditor+"/", http.StatusFound)
	}
	return "", true
}

func (s *servidor) entrar(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "pedido inválido", http.StatusBadRequest)
		return
	}
	usuario := igual(r.PostForm.Get("usuario"), s.remoto.Usuario)
	senha := igual(r.PostForm.Get("senha"), s.remoto.Senha)
	quem := Cliente(r)
	if !usuario || !senha {
		if s.tentativas.barrado(quem) {
			pedirSenha(w, http.StatusTooManyRequests, "muitas")
			return
		}
		// só o endereço de origem: usuário e senha digitados nunca vão para o registro.
		// Origem barrada não registra mais, para não encher o registro.
		log.Printf("editor: entrada recusada de %q", quem)
		s.tentativas.errou(quem)
		pedirSenha(w, http.StatusUnauthorized, "errada")
		return
	}
	log.Printf("editor: entrada aceita de %q", quem)
	http.SetCookie(w, cookie(s.sessoes.abrir(), int(duracaoSessao.Seconds())))
	http.Redirect(w, r, raizDoEditor+"/", http.StatusSeeOther)
}

func pedirSenha(w http.ResponseWriter, codigo int, erro string) {
	pagina := protegida(w, strings.Replace(telaDeEntrada, "{{ERRO}}", erro, 1))
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(codigo)
	w.Write([]byte(pagina))
}
