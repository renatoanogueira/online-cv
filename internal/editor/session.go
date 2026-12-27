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

//go:embed login.html
var loginScreen string

const (
	// editorRoot is the editor's route on the site's address.
	editorRoot      = "/edit"
	sessionCookie   = "__Secure-session"
	sessionDuration = 7 * 24 * time.Hour
)

// sessions live in memory: restarting the program asks for the password again.
type sessions struct {
	sync.Mutex
	valid map[string]time.Time // cookie value -> when it expires
}

func newSessions() *sessions { return &sessions{valid: map[string]time.Time{}} }

func (s *sessions) start() string {
	s.Lock()
	defer s.Unlock()
	for v, end := range s.valid {
		if time.Now().After(end) {
			delete(s.valid, v)
		}
	}
	v := rand.Text()
	s.valid[v] = time.Now().Add(sessionDuration)
	return v
}

func (s *sessions) holds(r *http.Request) bool {
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return false
	}
	s.Lock()
	defer s.Unlock()
	return time.Now().Before(s.valid[c.Value])
}

func (s *sessions) end(r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil {
		s.Lock()
		defer s.Unlock()
		delete(s.valid, c.Value)
	}
}

func cookie(value string, maxAge int) *http.Cookie {
	return &http.Cookie{Name: sessionCookie, Value: value, Path: editorRoot, MaxAge: maxAge,
		HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode}
}

// screenToken does not change when the program restarts: a screen opened before,
// with unsaved text, saves again after the owner signs in once more. Only
// someone with a session gets it.
func screenToken(c Remote) string {
	sum := hmac.New(sha256.New, []byte(c.Password))
	sum.Write([]byte("screen token " + c.Host))
	return hex.EncodeToString(sum.Sum(nil))
}

// gate checks the session in server mode. It returns the path without /edit, or
// served when the response was already given.
func (s *server) gate(w http.ResponseWriter, r *http.Request) (path string, served bool) {
	w.Header().Set("X-Robots-Tag", "noindex, nofollow")
	w.Header().Set("Cache-Control", "no-store, no-transform")
	if r.URL.Path == editorRoot {
		http.Redirect(w, r, editorRoot+"/", http.StatusFound)
		return "", true
	}
	path, ok := strings.CutPrefix(r.URL.Path, editorRoot)
	if !ok || !strings.HasPrefix(path, "/") {
		http.NotFound(w, r)
		return "", true
	}
	switch {
	case path == "/login" && r.Method == http.MethodPost:
		s.login(w, r)
	case path == "/logout" && r.Method == http.MethodPost:
		s.sessions.end(r)
		http.SetCookie(w, cookie("", -1))
		http.Redirect(w, r, editorRoot+"/", http.StatusSeeOther)
	case path == "/login":
		http.Redirect(w, r, editorRoot+"/", http.StatusFound)
	case s.sessions.holds(r):
		return path, false
	case path == "/":
		askPassword(w, http.StatusOK, "")
	case strings.HasPrefix(path, "/api/"):
		http.Error(w, "your session ended: sign in again in another tab and save once more", http.StatusUnauthorized)
	default:
		http.Redirect(w, r, editorRoot+"/", http.StatusFound)
	}
	return "", true
}

func (s *server) login(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	user := equalSecret(r.PostForm.Get("username"), s.remote.User)
	password := equalSecret(r.PostForm.Get("password"), s.remote.Password)
	who := s.clientIP(r)
	if !user || !password {
		if s.attempts.blocked(who) {
			askPassword(w, http.StatusTooManyRequests, "many")
			return
		}
		// only the source address: what was typed never goes to the log. A blocked
		// source is not logged again, not to fill the log.
		log.Printf("editor: sign-in refused from %q", who)
		s.attempts.failed(who)
		askPassword(w, http.StatusUnauthorized, "wrong")
		return
	}
	log.Printf("editor: sign-in accepted from %q", who)
	http.SetCookie(w, cookie(s.sessions.start(), int(sessionDuration.Seconds())))
	http.Redirect(w, r, editorRoot+"/", http.StatusSeeOther)
}

func askPassword(w http.ResponseWriter, code int, failure string) {
	page := protect(w, strings.Replace(loginScreen, "{{ERROR}}", failure, 1))
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(code)
	w.Write([]byte(page))
}
