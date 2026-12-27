package notifier

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const (
	origin = "https://cv.example.com"
	token  = "123456:fake_TOKEN-for_tests"
)

func quiet(*http.Request) string { return "a" }

func TestRequest(t *testing.T) {
	s, err := New(Config{WebhookURL: "https://bot.example.com", WebhookToken: "x", Origin: origin},
		func(r *http.Request) string { return r.Header.Get("who") })
	if err != nil {
		t.Fatal(err)
	}
	var sent []string
	s.send = func(text string) error { sent = append(sent, text); return nil }
	ask := func(who, from, body string) int {
		r := httptest.NewRequest(http.MethodPost, "/api/request", strings.NewReader(body))
		r.Header.Set("Origin", from)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("who", who)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w.Code
	}
	right := `{"name":"Ana","email":"ana@example.com"}`
	if c := ask("a", "https://other.example.com", right); c != http.StatusForbidden {
		t.Error("another origin:", c)
	}
	for _, bad := range []string{`{"name":"Ana\nFake","email":"ana@example.com"}`, `{"name":"Ana","email":"Ana <ana@example.com>"}`, `{"name":"","email":"a@b.com"}`} {
		if c := ask("a", origin, bad); c != http.StatusBadRequest {
			t.Error("accepted", bad, c)
		}
	}
	if c := ask("a", origin, `{"name":"Robot","email":"r@example.com","website":"x"}`); c != http.StatusNoContent || len(sent) != 0 {
		t.Error("the trap did not work:", c, sent)
	}
	for range perSource {
		if c := ask("a", origin, right); c != http.StatusNoContent {
			t.Fatal(c)
		}
	}
	if c := ask("a", origin, right); c != http.StatusTooManyRequests {
		t.Error("no limit per source:", c)
	}
	for i := range perDay {
		ask(string(rune('b'+i)), origin, right)
	}
	if len(sent) != perDay {
		t.Errorf("no daily ceiling: %d", len(sent))
	}
}

func TestConfiguration(t *testing.T) {
	for name, c := range map[string]Config{
		"nothing":             {},
		"token without chat":  {TelegramToken: token},
		"chat without token":  {TelegramChat: "1"},
		"token with slash":    {TelegramToken: "1:a/../b", TelegramChat: "1"},
		"token with space":    {TelegramToken: "1:a b", TelegramChat: "1"},
		"webhook without key": {WebhookURL: "https://bot.example.com"},
		"webhook over http":   {WebhookURL: "http://bot.example.com", WebhookToken: "x"},
		"half of each":        {TelegramToken: token, WebhookURL: "https://bot.example.com", WebhookToken: "x"},
	} {
		c.Origin = origin
		_, err := New(c, quiet)
		if err == nil {
			t.Errorf("%s: accepted", name)
		} else if c.TelegramToken != "" && strings.Contains(err.Error(), c.TelegramToken) {
			t.Errorf("%s: the message repeats the token: %v", name, err)
		}
	}
}

// fake records what a fake bot server receives.
type fake struct {
	path, token, body string
	calls             int
}

func server(t *testing.T, status int, answer string) (*httptest.Server, *fake) {
	t.Helper()
	f := &fake{}
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		f.path, f.token, f.body, f.calls = r.URL.Path, r.Header.Get("x-bot-token"), string(data), f.calls+1
		if status == http.StatusFound {
			w.Header().Set("Location", "/elsewhere")
		}
		w.WriteHeader(status)
		io.WriteString(w, answer)
	}))
	t.Cleanup(s.Close)
	return s, f
}

func telegramTo(t *testing.T, s *httptest.Server) func(string) error {
	t.Helper()
	// with both configured, Telegram is the one used
	n, err := New(Config{TelegramToken: token, TelegramChat: "-42", WebhookURL: "https://unused.example.com", WebhookToken: "x",
		Origin: origin, telegramAPI: s.URL, transport: s.Client().Transport}, quiet)
	if err != nil {
		t.Fatal(err)
	}
	return n.send
}

func TestTelegram(t *testing.T) {
	s, f := server(t, http.StatusOK, `{"ok":true,"result":{}}`)
	const text = "Name: <b>*x*</b>"
	if err := telegramTo(t, s)(text); err != nil {
		t.Fatal(err)
	}
	if f.path != "/bot"+token+"/sendMessage" {
		t.Error("path:", f.path)
	}
	var body map[string]any
	if err := json.Unmarshal([]byte(f.body), &body); err != nil {
		t.Fatal(err)
	}
	if body["chat_id"] != "-42" || body["text"] != text || len(body) != 2 {
		t.Error("body (no parse_mode):", f.body)
	}
}

// No failure may show the token, which is part of the URL.
func TestTelegramErrorsHideTheToken(t *testing.T) {
	down, _ := server(t, http.StatusOK, "")
	send := telegramTo(t, down)
	down.Close()
	refused, _ := server(t, http.StatusUnauthorized, `{"ok":false,"description":"`+token+`"}`)
	redirect, redirected := server(t, http.StatusFound, "")
	garbage, _ := server(t, http.StatusOK, "<html>")
	untrusted, _ := server(t, http.StatusOK, `{"ok":true}`)
	badTLS, err := New(Config{TelegramToken: token, TelegramChat: "1", Origin: origin, telegramAPI: untrusted.URL}, quiet)
	if err != nil {
		t.Fatal(err)
	}
	for name, send := range map[string]func(string) error{
		"server down": send, "refused": telegramTo(t, refused), "redirect": telegramTo(t, redirect),
		"not JSON": telegramTo(t, garbage), "certificate": badTLS.send,
	} {
		err := send("x")
		if err == nil {
			t.Errorf("%s: no error", name)
		} else if strings.Contains(err.Error(), token) || strings.Contains(err.Error(), "fake_TOKEN") {
			t.Errorf("%s: the error shows the token: %v", name, err)
		}
	}
	if redirected.calls != 1 {
		t.Error("followed the redirect:", redirected.calls)
	}
}

func TestWebhook(t *testing.T) {
	send := func(s *httptest.Server) error {
		n, err := New(Config{WebhookURL: s.URL + "/hook/secret-path", WebhookToken: "k3y", Origin: origin, transport: s.Client().Transport}, quiet)
		if err != nil {
			t.Fatal(err)
		}
		return n.send("hello")
	}
	s, f := server(t, http.StatusOK, `{"sent":1}`)
	if err := send(s); err != nil {
		t.Fatal(err)
	}
	if f.body != `{"message":"hello"}` || f.token != "k3y" {
		t.Error("request:", f.body, f.token)
	}
	for name, tc := range map[string]struct {
		status int
		answer string
	}{"nobody received": {200, `{"sent":0}`}, "server error": {500, `{"sent":1}`}, "redirect": {302, ""}} {
		s, f := server(t, tc.status, tc.answer)
		if send(s) == nil || f.calls != 1 {
			t.Errorf("%s: accepted or called %d times", name, f.calls)
		}
	}
	down, _ := server(t, http.StatusOK, "")
	down.Close()
	if err := send(down); err == nil || strings.Contains(err.Error(), "secret-path") || strings.Contains(err.Error(), "k3y") {
		t.Error("server down:", err)
	}
}
