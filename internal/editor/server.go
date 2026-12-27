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
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/renatoanogueira/online-cv/internal/site"
)

//go:embed editor.html
var screen string

// limit is the size of a saved body.
const limit = 1 << 20

type server struct {
	dir, preview, token string
	hosts               []string
	mu                  sync.Mutex // one save or preview at a time

	// server mode only
	sessions *sessions
	remote   *Remote
	mcp      http.Handler
	attempts *attempts
	clientIP func(*http.Request) string
}

func (s *server) env() Env {
	if s.remote == nil {
		return Env{Dir: s.dir}
	}
	return s.remote.Env
}

// newServer only answers whoever talks to one of the local hosts (which stops
// DNS rebinding) and, on the API, only with the token the screen itself got
// (which stops another site open in the browser).
func newServer(dir, preview string, port int) *server {
	return &server{
		dir: dir, preview: preview, token: rand.Text(),
		hosts: []string{fmt.Sprintf("127.0.0.1:%d", port), fmt.Sprintf("localhost:%d", port)},
	}
}

func (s *server) known(value string) bool { return slices.Contains(s.hosts, value) }

func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	origin := r.Header.Get("Origin")
	scheme := "http://"
	if s.remote != nil {
		scheme = "https://"
		// MCP also accepts Claude's origin; what protects it is the key
		if r.URL.Path == "/mcp" && s.known(r.Host) && (origin == "" || origin == "https://claude.ai" || origin == "https://claude.com" || origin == scheme+r.Host) {
			s.serveMCP(w, r)
			return
		}
	}
	if !s.known(r.Host) || (origin != "" && !s.known(strings.TrimPrefix(origin, scheme))) {
		http.Error(w, "address not accepted", http.StatusForbidden)
		return
	}
	path := r.URL.Path
	if s.remote != nil {
		var served bool
		if path, served = s.gate(w, r); served {
			return
		}
	}
	switch {
	case path == "/" && r.Method == http.MethodGet:
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		page := strings.Replace(screen, "{{TOKEN}}", s.token, 1)
		if s.remote == nil {
			// without a login there is nothing to sign out of
			page = strings.Replace(page, `id="logout-form"`, `id="logout-form" hidden`, 1)
		}
		fmt.Fprint(w, protect(w, page))
	case strings.HasPrefix(path, "/preview/") && r.Method == http.MethodGet:
		// the preview shares the editor's origin: it must not reach the API
		w.Header().Set("Content-Security-Policy", "default-src 'self'; connect-src 'none'; frame-src 'none'; object-src 'none'; base-uri 'none'")
		// the FileServer only gets what comes after preview/
		clone := r.Clone(r.Context())
		clone.URL.Path, clone.URL.RawPath = strings.TrimPrefix(path, "/preview"), ""
		http.FileServer(http.Dir(s.preview)).ServeHTTP(w, clone)
	case strings.HasPrefix(path, "/api/"):
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Token")), []byte(s.token)) != 1 {
			http.Error(w, "reload the editor page", http.StatusForbidden)
			return
		}
		inner := r.Clone(r.Context())
		inner.URL.Path = path
		s.api(w, inner)
	default:
		http.NotFound(w, r)
	}
}

// protect sends the Content-Security-Policy of a screen of the program: only the
// <script> and <style> that come with it run, marked with a number of this
// response.
func protect(w http.ResponseWriter, page string) string {
	n := rand.Text()
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'nonce-"+n+"'; style-src 'nonce-"+n+"'; "+
		"connect-src 'self'; img-src 'self' data:; form-action 'self'; base-uri 'none'; frame-ancestors 'none'")
	return strings.NewReplacer("<script>", `<script nonce="`+n+`">`, "<style>", `<style nonce="`+n+`">`).Replace(page)
}

type saveRequest struct {
	Version  string   `json:"version"`
	Document Document `json:"document"`
}

func (s *server) api(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	reply := func(code int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		json.NewEncoder(w).Encode(v)
	}
	fail := func(code int, err error) { reply(code, map[string]string{"error": err.Error()}) }
	read := func(warnings []string) {
		// the version comes first: a save between the two reads becomes a refusal later
		version, err := Version(s.dir)
		if err != nil {
			fail(http.StatusInternalServerError, err)
			return
		}
		d, codes, err := Read(s.dir)
		if err != nil {
			fail(http.StatusInternalServerError, err)
			return
		}
		reply(http.StatusOK, map[string]any{"document": d, "codes": codes, "version": version, "warnings": warnings, "server": s.remote != nil})
	}
	switch {
	case r.URL.Path == "/api/document" && r.Method == http.MethodGet:
		read(nil)
	case r.URL.Path == "/api/document" && r.Method == http.MethodPut:
		var p saveRequest
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&p); err != nil || p.Version == "" {
			fail(http.StatusBadRequest, errors.New("invalid request"))
			return
		}
		warnings, err := SaveWith(s.dir, p.Document, p.Version, s.env().record("editor"))
		switch {
		case errors.Is(err, ErrChanged):
			fail(http.StatusConflict, err)
		case err != nil:
			fail(http.StatusUnprocessableEntity, err)
		default:
			read(warnings)
		}
	case r.URL.Path == "/api/preview" && r.Method == http.MethodPost:
		if err := site.Preview(s.dir, s.preview); err != nil {
			fail(http.StatusUnprocessableEntity, err)
			return
		}
		reply(http.StatusOK, map[string]string{"url": "preview/"})
	case r.URL.Path == "/api/publication" && r.Method == http.MethodGet && s.remote != nil:
		version, list, err := Changes(s.dir, s.remote.Queue)
		if err != nil {
			fail(http.StatusInternalServerError, err)
			return
		}
		status, err := ReadStatus(s.remote.Queue)
		if err != nil {
			fail(http.StatusInternalServerError, err)
			return
		}
		history, err := History(s.remote.History)
		if err != nil {
			fail(http.StatusInternalServerError, err)
			return
		}
		reply(http.StatusOK, map[string]any{"version": version, "changes": list, "status": status, "history": history[:min(30, len(history))]})
	case (r.URL.Path == "/api/publish" || r.URL.Path == "/api/restore") && r.Method == http.MethodPost && s.remote != nil:
		var p struct {
			Version string `json:"version"`
			Name    string `json:"name"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit)).Decode(&p); err != nil {
			fail(http.StatusBadRequest, errors.New("invalid request"))
			return
		}
		var err error
		if r.URL.Path == "/api/publish" {
			err = Publish(s.dir, s.remote.Queue, p.Version, "editor")
		} else {
			err = Restore(s.dir, p.Name, s.env().record("editor"))
		}
		switch {
		case errors.Is(err, ErrChanged):
			fail(http.StatusConflict, err)
		case err != nil:
			fail(http.StatusUnprocessableEntity, err)
		default:
			reply(http.StatusOK, map[string]bool{"ok": true})
		}
	default:
		http.NotFound(w, r)
	}
}

// Serve opens the editor on 127.0.0.1, until the program is stopped.
func Serve(dir string, port int) error {
	return open(dir, func(preview string) (*server, string, string, error) {
		s := newServer(dir, preview, port)
		return s, s.hosts[0], fmt.Sprintf("editor at http://%s/ (this computer only; Ctrl+C stops it)", s.hosts[0]), nil
	})
}

// ServeRemote opens the server's editor: screen with password, MCP with key.
func ServeRemote(c Remote) error {
	if err := c.check(); err != nil {
		return err
	}
	return open(c.Dir, func(preview string) (*server, string, string, error) {
		s, err := newRemote(c, preview)
		return s, c.Listen, "server editor on " + c.Listen + " for " + c.Host + editorRoot, err
	})
}

func newRemote(c Remote, preview string) (*server, error) {
	s := newServer(c.Dir, preview, 0)
	s.hosts, s.remote, s.attempts, s.sessions = []string{c.Host}, &c, newAttempts(), newSessions()
	s.token = screenToken(c)
	s.clientIP = ClientIP(c.IPHeader)
	var err error
	s.mcp, err = remoteMCP(c.Env)
	return s, err
}

func open(dir string, create func(preview string) (*server, string, string, error)) error {
	if _, _, err := Read(dir); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp("", "cv-preview-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	s, listen, notice, err := create(filepath.Join(tmp, "dist"))
	if err != nil {
		return err
	}
	listener, err := net.Listen("tcp", listen)
	if err != nil {
		return err
	}
	fmt.Println(notice)
	service := &http.Server{Handler: s, ReadHeaderTimeout: 10 * time.Second, ReadTimeout: time.Minute}
	// Ctrl+C stops calmly: the preview is removed
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		service.Close()
	}()
	if err := service.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
