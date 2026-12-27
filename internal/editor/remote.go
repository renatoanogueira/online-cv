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

// Server mode is the editor behind an https proxy, on a route of the site
// itself: the screen asks for user and password, and MCP asks for a key.

// Remote is what server mode needs to know.
type Remote struct {
	Env
	Listen         string // ":8080"
	Host           string // the site's address; the editor lives in /edit
	User, Password string
	Key            string // for MCP
	// IPHeader is the header where a trusted proxy puts the visitor's address.
	// Empty (the default) uses the address of the connection.
	IPHeader string
}

// minSecret stops a guessable password or key on an exposed service.
const minSecret = 24

func (c Remote) check() error {
	if c.Host == "" || c.User == "" || c.Dir == "" || c.History == "" || c.Queue == "" {
		return errors.New("server mode: address, user or folders are missing")
	}
	if len(c.Password) < minSecret || len(c.Key) < minSecret || c.Password == c.Key {
		return errors.New("server mode: password and key must be different and have at least 24 characters")
	}
	return nil
}

// attempts counts wrong authentications per source, within a time window.
type attempts struct {
	sync.Mutex
	failures map[string]int
	since    time.Time
	limit    int
}

func newAttempts() *attempts {
	return &attempts{failures: map[string]int{}, limit: 10}
}

func (a *attempts) blocked(who string) bool {
	a.Lock()
	defer a.Unlock()
	if time.Since(a.since) > 15*time.Minute {
		a.failures, a.since = map[string]int{}, time.Now()
	}
	return a.failures[who] >= a.limit
}

func (a *attempts) failed(who string) {
	a.Lock()
	defer a.Unlock()
	a.failures[who]++
}

// refuse counts an authentication failure and, past the limit, answers 429.
func (a *attempts) refuse(w http.ResponseWriter, who string) bool {
	if a.blocked(who) {
		http.Error(w, "too many attempts; wait", http.StatusTooManyRequests)
		return true
	}
	a.failed(who)
	return false
}

// ClientIP returns who is asking, for the attempt limits.
//
// A header can be written by anyone who reaches the program, so none is trusted
// unless configured: with an empty name, the address of the connection counts.
// Behind a proxy, name the header that the proxy overwrites with a single
// address (CF-Connecting-IP on Cloudflare). A missing, repeated or invalid
// value falls back to the connection.
func ClientIP(header string) func(*http.Request) string {
	return func(r *http.Request) string {
		if header != "" {
			if values := r.Header.Values(header); len(values) == 1 {
				if ip := net.ParseIP(strings.TrimSpace(values[0])); ip != nil {
					return sourceOf(ip)
				}
			}
		}
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			return r.RemoteAddr
		}
		if ip := net.ParseIP(host); ip != nil {
			return sourceOf(ip)
		}
		return host
	}
}

// sourceOf groups an IPv6 by its /64: who has one, has the whole block.
func sourceOf(ip net.IP) string {
	if ip.To4() == nil {
		return ip.Mask(net.CIDRMask(64, 128)).String()
	}
	return ip.String()
}

// equalSecret compares secrets without revealing even the size through timing.
func equalSecret(a, b string) bool {
	x, y := sha256.Sum256([]byte(a)), sha256.Sum256([]byte(b))
	return subtle.ConstantTimeCompare(x[:], y[:]) == 1
}

// remoteMCP is the same set of tools as the local MCP, over HTTP.
func remoteMCP(env Env) (http.Handler, error) {
	s := mcp.NewServer(&mcp.Implementation{Name: "resume", Version: "1"}, &mcp.ServerOptions{Instructions: instructions(env)})
	for _, f := range env.tools() {
		data, err := json.Marshal(f)
		if err != nil {
			return nil, err
		}
		var t struct {
			Name        string          `json:"name"`
			Description string          `json:"description"`
			InputSchema json.RawMessage `json:"inputSchema"`
		}
		if err := json.Unmarshal(data, &t); err != nil {
			return nil, err
		}
		s.AddTool(&mcp.Tool{Name: t.Name, Description: t.Description, InputSchema: t.InputSchema},
			func(_ context.Context, r *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
				text, err := call(env, r.Params.Name, r.Params.Arguments)
				if err != nil {
					text = err.Error()
				}
				return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}, IsError: err != nil}, nil
			})
	}
	return mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return s },
		&mcp.StreamableHTTPOptions{
			Stateless: true, JSONResponse: true, MaxRequestBodyBytes: limit,
			// the protection against an outside Host is ServeHTTP's
			DisableLocalhostProtection: true,
		}), nil
}

// serveMCP checks the key before handing over to the SDK.
func (s *server) serveMCP(w http.ResponseWriter, r *http.Request) {
	key, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || !equalSecret(key, s.remote.Key) {
		if ok && s.attempts.refuse(w, s.clientIP(r)) {
			return
		}
		// no WWW-Authenticate: there is no OAuth, the key goes in the header
		http.Error(w, "key missing or wrong", http.StatusUnauthorized)
		return
	}
	s.mcp.ServeHTTP(w, r)
}
