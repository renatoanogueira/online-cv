package editor

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/renatoanogueira/online-cv/internal/site"
)

func remote(t *testing.T) (*httptest.Server, Remote) {
	t.Helper()
	return remoteWithHeader(t, "")
}

func remoteWithHeader(t *testing.T, header string) (*httptest.Server, Remote) {
	t.Helper()
	base := t.TempDir()
	c := Remote{
		Env:  Env{Dir: folder(t), History: filepath.Join(base, "history"), Queue: filepath.Join(base, "queue")},
		Host: "cv.example.com", User: "owner",
		Password: strings.Repeat("s", 30), Key: strings.Repeat("c", 30),
		IPHeader: header,
	}
	if err := os.Mkdir(c.Queue, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := c.check(); err != nil {
		t.Fatal(err)
	}
	s, err := newRemote(c, filepath.Join(base, "preview"))
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(s)
	// the redirect is what is checked, not what is on the other side
	ts.Client().CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	t.Cleanup(ts.Close)
	return ts, c
}

func do(t *testing.T, s *httptest.Server, method, path, body string, prepare func(*http.Request)) (int, string) {
	t.Helper()
	r, err := http.NewRequest(method, s.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	r.Host = "cv.example.com"
	if prepare != nil {
		prepare(r)
	}
	response, err := s.Client().Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	data, _ := io.ReadAll(response.Body)
	return response.StatusCode, string(data)
}

// login returns the redirect instead of following it.
func login(t *testing.T, s *httptest.Server, user, password string, prepare ...func(*http.Request)) (*http.Response, string) {
	t.Helper()
	client := *s.Client()
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	r, err := http.NewRequest("POST", s.URL+"/edit/login", strings.NewReader(url.Values{"username": {user}, "password": {password}}.Encode()))
	if err != nil {
		t.Fatal(err)
	}
	r.Host = "cv.example.com"
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("Origin", "https://cv.example.com")
	for _, p := range prepare {
		p(r)
	}
	response, err := client.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	data, _ := io.ReadAll(response.Body)
	return response, string(data)
}

func TestEditorLogin(t *testing.T) {
	s, c := remote(t)
	if code, body := do(t, s, "GET", "/edit/", "", nil); code != 200 || !strings.Contains(body, `name="password"`) || strings.Contains(body, "X-Token") {
		t.Error("without a session the sign-in screen did not come:", code)
	}
	for _, path := range []string{"/", "/api/document", "/editx", "/preview/"} {
		if code, _ := do(t, s, "GET", path, "", nil); code != 404 {
			t.Error(path, "on the site address:", code)
		}
	}
	if code, _ := do(t, s, "GET", "/edit/api/document", "", nil); code != 401 {
		t.Error("API without a session:", code)
	}
	if response, _ := login(t, s, c.User, "wrong"); response.StatusCode != 401 || len(response.Cookies()) != 0 {
		t.Error("wrong password:", response.StatusCode)
	}
	response, _ := login(t, s, c.User, c.Password)
	if response.StatusCode != 303 || len(response.Cookies()) != 1 {
		t.Fatal("did not sign in:", response.StatusCode)
	}
	k := response.Cookies()[0]
	if !k.HttpOnly || !k.Secure || k.Path != "/edit" || k.SameSite != http.SameSiteStrictMode {
		t.Error("cookie without protection:", k)
	}
	signedIn := func(r *http.Request) { r.AddCookie(k) }
	code, screen := do(t, s, "GET", "/edit/", "", signedIn)
	_, after, ok := strings.Cut(screen, "const TOKEN = '")
	if code != 200 || !ok {
		t.Fatal("the editor did not come:", code)
	}
	token, _, _ := strings.Cut(after, "'")
	if code, _ := do(t, s, "GET", "/edit/api/document", "", signedIn); code != 403 {
		t.Error("API without token:", code)
	}
	withToken := func(r *http.Request) { signedIn(r); r.Header.Set("X-Token", token) }
	if code, body := do(t, s, "GET", "/edit/api/document", "", withToken); code != 200 || !strings.Contains(body, `"document"`) {
		t.Error("API with session and token:", code, body)
	}
	if code, body := do(t, s, "POST", "/edit/api/preview", "", withToken); code != 200 || !strings.Contains(body, `"preview/"`) {
		t.Error("preview:", code, body)
	}
	if code, body := do(t, s, "GET", "/edit/preview/", "", signedIn); code != 200 || !strings.Contains(body, "<html") {
		t.Error("the preview did not open:", code)
	}
	do(t, s, "POST", "/edit/logout", "", signedIn)
	if code, _ := do(t, s, "GET", "/edit/api/document", "", withToken); code != 401 {
		t.Error("the cookie still works after signing out:", code)
	}
	for range 10 {
		login(t, s, c.User, "wrong")
	}
	if response, _ := login(t, s, c.User, "wrong"); response.StatusCode != 429 {
		t.Error("no attempt limit:", response.StatusCode)
	}
	if response, _ := login(t, s, c.User, c.Password); response.StatusCode != 303 {
		t.Error("the limit blocked who has the right password:", response.StatusCode)
	}
}

const listTools = `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`

func TestRemoteAsksForPasswordAndKey(t *testing.T) {
	s, c := remote(t)
	// the screen's password does not open MCP
	password := func(r *http.Request) { r.SetBasicAuth(c.User, c.Password) }
	if code, _ := do(t, s, "POST", "/mcp", listTools, password); code != 401 {
		t.Error("MCP with the screen's password:", code)
	}
	code, body := do(t, s, "POST", "/mcp", listTools, withKey(c.Key))
	if code != 200 || !strings.Contains(body, `"publish"`) || !strings.Contains(body, `"restore"`) {
		t.Error("MCP with the key:", code, body)
	}
	call := `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"view_changes","arguments":{}}}`
	if code, body := do(t, s, "POST", "/mcp", call, withKey(c.Key)); code != 200 || !strings.Contains(body, "version") {
		t.Error("view_changes:", code, body)
	}
	if code, _ := do(t, s, "POST", "/mcp", listTools, func(r *http.Request) { r.Host = "other.example.com"; withKey(c.Key)(r) }); code != 403 {
		t.Error("other host:", code)
	}
	if code, _ := do(t, s, "POST", "/mcp", listTools, func(r *http.Request) { r.Header.Set("Origin", "https://bad.example.com"); withKey(c.Key)(r) }); code != 403 {
		t.Error("other origin:", code)
	}
	for range 10 {
		do(t, s, "POST", "/mcp", listTools, withKey("wrong"))
	}
	if code, _ := do(t, s, "POST", "/mcp", listTools, withKey("wrong")); code != 429 {
		t.Error("no attempt limit:", code)
	}
	if code, _ := do(t, s, "POST", "/mcp", listTools, withKey(c.Key)); code != 200 {
		t.Error("the limit blocked who has the right key:", code)
	}
}

func TestClientIP(t *testing.T) {
	const header = "CF-Connecting-IP"
	request := func(remoteAddr string, values ...string) *http.Request {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = remoteAddr
		for _, v := range values {
			r.Header.Add(header, v)
		}
		return r
	}
	for _, c := range []struct {
		name, configured, remoteAddr, want string
		values                             []string
	}{
		{"by default a header is ignored", "", "192.0.2.1:5000", "192.0.2.1", []string{"203.0.113.9"}},
		{"configured header", header, "192.0.2.1:5000", "203.0.113.9", []string{"203.0.113.9"}},
		{"missing", header, "192.0.2.1:5000", "192.0.2.1", nil},
		{"invalid", header, "192.0.2.1:5000", "192.0.2.1", []string{"not-an-address"}},
		{"list", header, "192.0.2.1:5000", "192.0.2.1", []string{"203.0.113.9, 198.51.100.1"}},
		{"repeated", header, "192.0.2.1:5000", "192.0.2.1", []string{"203.0.113.9", "198.51.100.1"}},
		{"IPv6 by /64", header, "192.0.2.1:5000", "2001:db8:1:2::", []string{"2001:db8:1:2:aaaa::1"}},
		{"IPv6 connection", "", "[2001:db8:1:2:bbbb::1]:5000", "2001:db8:1:2::", nil},
	} {
		if got := ClientIP(c.configured)(request(c.remoteAddr, c.values...)); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

// Without a configured header, forging one does not escape the limit, neither on
// MCP nor on the sign-in.
func TestForgedHeaderDoesNotEscapeTheLimit(t *testing.T) {
	s, c := remote(t)
	forged := func(i int) func(*http.Request) {
		return func(r *http.Request) {
			r.Header.Set("CF-Connecting-IP", "203.0.113."+strconv.Itoa(i))
			r.Header.Set("X-Forwarded-For", "203.0.113."+strconv.Itoa(i))
		}
	}
	for i := range 10 {
		do(t, s, "POST", "/mcp", listTools, func(r *http.Request) { forged(i)(r); withKey("wrong")(r) })
	}
	if code, _ := do(t, s, "POST", "/mcp", listTools, func(r *http.Request) { forged(50)(r); withKey("wrong")(r) }); code != 429 {
		t.Error("MCP: the forged header escaped the limit:", code)
	}
	if response, _ := login(t, s, c.User, "wrong", forged(60)); response.StatusCode != 429 {
		t.Error("sign-in: the forged header escaped the limit:", response.StatusCode)
	}
}

// Behind a trusted proxy, each visitor has its own limit.
func TestTrustedHeaderSeparatesVisitors(t *testing.T) {
	s, c := remoteWithHeader(t, "CF-Connecting-IP")
	from := func(ip string) func(*http.Request) {
		return func(r *http.Request) { r.Header.Set("CF-Connecting-IP", ip) }
	}
	for range 10 {
		login(t, s, c.User, "wrong", from("203.0.113.1"))
	}
	if response, _ := login(t, s, c.User, "wrong", from("203.0.113.1")); response.StatusCode != 429 {
		t.Error("no attempt limit:", response.StatusCode)
	}
	if response, _ := login(t, s, c.User, "wrong", from("203.0.113.2")); response.StatusCode != 401 {
		t.Error("one visitor blocked another:", response.StatusCode)
	}
}

// A hash with many digits in the request must not be read as a phone number.
func TestVersionThatLooksLikeAPhone(t *testing.T) {
	before := site.WithPDF
	site.WithPDF = false
	defer func() { site.WithPDF = before }()
	_, c := remote(t)
	pending := filepath.Join(c.Queue, "request")
	if err := copyContent(c.Dir, filepath.Join(pending, contentDir)); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pending, requestFile), []byte(`{"version":"912345678901234567","author":"editor"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := HandleQueue(c.Queue, filepath.Join(t.TempDir(), "dist")); err != nil {
		t.Fatal(err)
	}
}

func TestPublishAndUndo(t *testing.T) {
	before := site.WithPDF
	site.WithPDF = false
	defer func() { site.WithPDF = before }()
	_, c := remote(t)
	target := filepath.Join(t.TempDir(), "dist")
	publish := func() {
		v, _, err := Changes(c.Dir, c.Queue)
		if err != nil {
			t.Fatal(err)
		}
		if err := Publish(c.Dir, c.Queue, v, "claude"); err != nil {
			t.Fatal(err)
		}
		if err := HandleQueue(c.Queue, target); err != nil {
			t.Fatal(err)
		}
	}
	publish()
	if _, m, err := Changes(c.Dir, c.Queue); err != nil || len(m) != 0 {
		t.Fatalf("after publishing: %v %v", m, err)
	}
	seen, _, _ := Changes(c.Dir, c.Queue)
	d := read(t, c.Dir)
	original := d.Name
	d.Name = "Another Name"
	if _, err := SaveWith(c.Dir, d, "", c.record("editor")); err != nil {
		t.Fatal(err)
	}
	if err := Publish(c.Dir, c.Queue, seen, "editor"); !errors.Is(err, ErrChanged) {
		t.Error("published a version that was not seen:", err)
	}
	if _, m, _ := Changes(c.Dir, c.Queue); len(m) == 0 {
		t.Error("did not show the change")
	}
	publish()
	if s, err := ReadStatus(c.Queue); err != nil || s.State != "online" || s.Author != "claude" {
		t.Fatalf("status: %+v %v", s, err)
	}
	page, err := os.ReadFile(filepath.Join(target, "index.html"))
	if err != nil || !strings.Contains(string(page), "Another Name") {
		t.Fatal("the publication did not come out", err)
	}
	history, err := History(c.History)
	if err != nil || len(history) != 1 || history[0].Author != "editor" {
		t.Fatalf("history: %+v %v", history, err)
	}
	if err := Restore(c.Dir, "../outside", c.record("editor")); err == nil {
		t.Error("accepted a path outside the history")
	}
	if err := Restore(c.Dir, history[0].Name, c.record("claude")); err != nil {
		t.Fatal(err)
	}
	if read(t, c.Dir).Name != original {
		t.Error("not restored")
	}
}

// After a restart, a screen opened before saves again with a new sign-in.
func TestTokenSurvivesRestart(t *testing.T) {
	_, c := remote(t)
	before, err := newRemote(c, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	after, err := newRemote(c, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if before.token != after.token || strings.Contains(before.token, c.Password) {
		t.Error("token:", before.token, after.token)
	}
}
