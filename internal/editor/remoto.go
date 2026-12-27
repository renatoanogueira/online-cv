package editor

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// O modo servidor é o editor atrás de um proxy com https, numa rota do próprio
// site: a tela pede usuário e senha, e o MCP pede uma chave.

// Remoto é o que o modo servidor precisa saber.
type Remoto struct {
	Ambiente
	Escuta         string // ":8080"
	HostSite       string // o endereço do site; o editor mora em /editar
	Host           string // o endereço antigo, só do editor; opcional
	Usuario, Senha string
	Chave          string // do MCP
}

// minimoDoSegredo barra senha ou chave adivinhável num serviço exposto.
const minimoDoSegredo = 24

func (c Remoto) conferir() error {
	if c.HostSite == "" || c.Usuario == "" || c.Pasta == "" || c.Historico == "" || c.Fila == "" {
		return errors.New("modo servidor: faltam endereço, usuário ou pastas")
	}
	if len(c.Senha) < minimoDoSegredo || len(c.Chave) < minimoDoSegredo || c.Senha == c.Chave {
		return errors.New("modo servidor: senha e chave têm de ser diferentes e ter ao menos 24 caracteres")
	}
	return nil
}

// tentativas conta as autenticações erradas por origem, numa janela de tempo.
type tentativas struct {
	sync.Mutex
	erros  map[string]int
	desde  time.Time
	limite int
}

func novasTentativas() *tentativas {
	return &tentativas{erros: map[string]int{}, limite: 10}
}

func (t *tentativas) barrado(quem string) bool {
	t.Lock()
	defer t.Unlock()
	if time.Since(t.desde) > 15*time.Minute {
		t.erros, t.desde = map[string]int{}, time.Now()
	}
	return t.erros[quem] >= t.limite
}

func (t *tentativas) errou(quem string) {
	t.Lock()
	defer t.Unlock()
	t.erros[quem]++
}

// recusar conta um erro de autenticação e, passado o limite, responde 429.
func (t *tentativas) recusar(w http.ResponseWriter, quem string) bool {
	if t.barrado(quem) {
		http.Error(w, "muitas tentativas; espere", http.StatusTooManyRequests)
		return true
	}
	t.errou(quem)
	return false
}

// Cliente é o endereço de quem pede. Atrás da Cloudflare vem num cabeçalho;
// quem fala direto com o servidor pode forjá-lo e só escapa do limite, porque
// a proteção é o tamanho da senha e da chave.
func Cliente(r *http.Request) string {
	if ip := net.ParseIP(r.Header.Get("CF-Connecting-IP")); ip != nil {
		return origemDe(ip)
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	if ip := net.ParseIP(host); ip != nil {
		return origemDe(ip)
	}
	return host
}

// origemDe junta um IPv6 pela rede /64: quem tem um, tem o bloco inteiro.
func origemDe(ip net.IP) string {
	if ip.To4() == nil {
		return ip.Mask(net.CIDRMask(64, 128)).String()
	}
	return ip.String()
}

// igual compara segredos sem revelar nem o tamanho pelo tempo.
func igual(a, b string) bool {
	x, y := sha256.Sum256([]byte(a)), sha256.Sum256([]byte(b))
	return subtle.ConstantTimeCompare(x[:], y[:]) == 1
}

// mcpRemoto é o mesmo conjunto de ferramentas do MCP local, por HTTP.
func mcpRemoto(amb Ambiente) (http.Handler, error) {
	servidor := mcp.NewServer(&mcp.Implementation{Name: "curriculo", Version: "1"}, &mcp.ServerOptions{Instructions: instrucoes(amb)})
	for _, f := range amb.ferramentas() {
		dados, err := json.Marshal(f)
		if err != nil {
			return nil, err
		}
		var t struct {
			Name        string          `json:"name"`
			Description string          `json:"description"`
			InputSchema json.RawMessage `json:"inputSchema"`
		}
		if err := json.Unmarshal(dados, &t); err != nil {
			return nil, err
		}
		servidor.AddTool(&mcp.Tool{Name: t.Name, Description: t.Description, InputSchema: t.InputSchema},
			func(_ context.Context, r *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
				texto, err := chamar(amb, r.Params.Name, r.Params.Arguments)
				if err != nil {
					texto = err.Error()
				}
				return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: texto}}, IsError: err != nil}, nil
			})
	}
	return mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return servidor },
		&mcp.StreamableHTTPOptions{
			Stateless: true, JSONResponse: true, MaxRequestBodyBytes: limite,
			// a proteção contra Host de fora é a de ServeHTTP
			DisableLocalhostProtection: true,
		}), nil
}

// atenderMCP confere a origem e a chave antes de entregar ao SDK.
func (s *servidor) atenderMCP(w http.ResponseWriter, r *http.Request) {
	chave, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || !igual(chave, s.remoto.Chave) {
		if ok && s.tentativas.recusar(w, Cliente(r)) {
			return
		}
		// sem WWW-Authenticate: não há OAuth, a chave vai no cabeçalho
		http.Error(w, "chave ausente ou errada", http.StatusUnauthorized)
		return
	}
	s.mcp.ServeHTTP(w, r)
}
