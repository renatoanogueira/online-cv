// Package notifier receives the site's "request an update" form and tells the
// owner, on Telegram or through a webhook. It is the only part with the bot
// token and with a way out to the internet.
package notifier

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/mail"
	"os"
	"strings"
	"sync"
	"time"
	"unicode"
)

// Config comes from the environment. Set the Telegram pair or the webhook pair;
// with both, Telegram is used.
type Config struct {
	TelegramToken, TelegramChat string
	WebhookURL, WebhookToken    string
	Notified                    string // file with the last publication notice delivered
	Origin                      string // https://address-of-the-resume
	QueueStatus                 string // status.json: every publication is announced

	telegramAPI string            // replaced in tests
	transport   http.RoundTripper // replaced in tests
}

const (
	perSource = 3  // requests per hour from one address
	perDay    = 20 // ceiling for everyone together: protects the owner's chat
)

// Service answers the form.
type Service struct {
	c      Config
	source func(*http.Request) string
	send   func(text string) error // the delivery channel
	now    func() time.Time

	lock sync.Mutex
	day  []time.Time
	ip   map[string][]time.Time
}

// New checks the configuration. source identifies where a request comes from.
func New(c Config, source func(*http.Request) string) (*Service, error) {
	if !strings.HasPrefix(c.Origin, "https://") {
		return nil, errors.New("notifier: the site origin must be https")
	}
	send, err := channel(c)
	if err != nil {
		return nil, err
	}
	return &Service{c: c, source: source, send: send, now: time.Now, ip: map[string][]time.Time{}}, nil
}

// clean refuses line breaks and control characters, so a name cannot imitate
// another message.
func clean(s string, max int) (string, bool) {
	s = strings.TrimSpace(s)
	if s == "" || len([]rune(s)) > max {
		return "", false
	}
	for _, r := range s {
		if !unicode.IsPrint(r) {
			return "", false
		}
	}
	return s, true
}

func recent(list []time.Time, since time.Time) []time.Time {
	for len(list) > 0 && list[0].Before(since) {
		list = list[1:]
	}
	return list
}

// fits counts the request, if it is still within the limits.
func (s *Service) fits(who string) bool {
	s.lock.Lock()
	defer s.lock.Unlock()
	now := s.now()
	s.day = recent(s.day, now.Add(-24*time.Hour))
	for k, v := range s.ip {
		if s.ip[k] = recent(v, now.Add(-time.Hour)); len(s.ip[k]) == 0 {
			delete(s.ip, k)
		}
	}
	if len(s.day) >= perDay || len(s.ip[who]) >= perSource {
		return false
	}
	s.day = append(s.day, now)
	s.ip[who] = append(s.ip[who], now)
	return true
}

func (s *Service) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if r.URL.Path != "/api/request" {
		http.NotFound(w, r)
		return
	}
	// only the site's own form, in JSON (another site cannot send that without permission)
	if r.Method != http.MethodPost || r.Header.Get("Origin") != s.c.Origin || r.Header.Get("Content-Type") != "application/json" {
		http.Error(w, "request refused", http.StatusForbidden)
		return
	}
	var p struct {
		Name  string `json:"name"`
		Email string `json:"email"`
		Trap  string `json:"website"` // hidden field: only bots fill it in
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&p); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	name, okName := clean(p.Name, 120)
	email, okEmail := clean(p.Email, 254)
	if address, err := mail.ParseAddress(email); !okName || !okEmail || err != nil || address.Address != email {
		http.Error(w, "invalid name or email", http.StatusBadRequest)
		return
	}
	if p.Trap != "" {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if !s.fits(s.source(r)) {
		http.Error(w, "too many requests; try later", http.StatusTooManyRequests)
		return
	}
	if err := s.send(fmt.Sprintf("Résumé update request\nName: %s\nEmail: %s", name, email)); err != nil {
		fmt.Fprintln(os.Stderr, "notifier:", err) // without the visitor's data
		http.Error(w, "could not send", http.StatusBadGateway)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// WatchPublications tells the owner about each new publication, including one
// that finished while this service was stopped.
func (s *Service) WatchPublications(interval time.Duration) {
	var last string
	if data, err := os.ReadFile(s.c.Notified); err == nil {
		last = string(data)
	}
	failures := 0
	for ; ; time.Sleep(interval) {
		current := s.publication()
		if current == "" || current == last {
			continue
		}
		if err := s.send(current); err != nil {
			fmt.Fprintln(os.Stderr, "notifier:", err)
			// gives up after three: the message may have arrived anyway
			if failures++; failures < 3 {
				continue
			}
		}
		last, failures = current, 0
		if err := os.WriteFile(s.c.Notified, []byte(last), 0o600); err != nil {
			fmt.Fprintln(os.Stderr, "notifier:", err)
		}
	}
}

func (s *Service) publication() string {
	data, err := os.ReadFile(s.c.QueueStatus)
	if err != nil {
		return ""
	}
	var st struct {
		State  string `json:"state"`
		Author string `json:"author"`
		When   string `json:"when"`
	}
	if json.Unmarshal(data, &st) != nil || (st.State != "online" && st.State != "failed") {
		return ""
	}
	author := "from the editor"
	if st.Author == "claude" {
		author = "by Claude"
	}
	if st.State == "failed" {
		return fmt.Sprintf("The résumé publication requested %s failed (%s). What was online stays.", author, st.When)
	}
	return fmt.Sprintf("Résumé published %s (%s).", author, st.When)
}
