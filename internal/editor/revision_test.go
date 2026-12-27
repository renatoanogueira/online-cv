package editor

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/renatoanogueira/online-cv/internal/site"
)

func TestUnknownPDFFormat(t *testing.T) {
	_, err := call(newEnv(t), "view_pdf_text", json.RawMessage(`{"format":"docx"}`))
	if err == nil || !strings.Contains(err.Error(), "use ats or visual") {
		t.Error("unknown format:", err)
	}
}

func TestPDFTextFailureShows(t *testing.T) {
	withPDF, extract := site.WithPDF, extractTexts
	site.WithPDF = false
	extractTexts = func(string, string, string, string) error { return errors.New("pdftotext broke") }
	defer func() { site.WithPDF, extractTexts = withPDF, extract }()
	e := newEnv(t)
	v, err := Version(e.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := Publish(e.Dir, e.Queue, v, "test"); err != nil {
		t.Fatal(err)
	}
	if err := HandleQueue(e.Queue, filepath.Join(t.TempDir(), "dist")); err == nil {
		t.Error("the failure did not reach the program's log")
	}
	status := callOK(t, e, "publish_status", `{}`)
	if !strings.Contains(status, `"online"`) || !strings.Contains(status, "pdftotext broke") {
		t.Error("status without the warning:", status)
	}
}

func TestLoginWhenSignedInGoesBackToTheEditor(t *testing.T) {
	s, _ := remote(t)
	response, _ := login(t, s, "owner", strings.Repeat("s", 30))
	withSession := func(r *http.Request) {
		for _, c := range response.Cookies() {
			r.AddCookie(c)
		}
	}
	for _, prepare := range []func(*http.Request){withSession, nil} {
		if code, _ := do(t, s, "GET", "/edit/login", "", prepare); code != http.StatusFound {
			t.Error("GET /edit/login:", code)
		}
	}
}

func TestScreensSendCSP(t *testing.T) {
	marked := regexp.MustCompile(`<(script|style) nonce="([A-Z2-7]+)">`)
	for name, page := range map[string]string{"login": loginScreen, "editor": screen} {
		w := httptest.NewRecorder()
		output := protect(w, page)
		found := marked.FindAllStringSubmatch(output, -1)
		if len(found) != 2 || strings.Contains(output, "<script>") || strings.Contains(output, "<style>") {
			t.Fatal(name, "not everything was marked:", len(found))
		}
		csp := w.Header().Get("Content-Security-Policy")
		for _, a := range found {
			if !strings.Contains(csp, "'nonce-"+a[2]+"'") {
				t.Error(name, "number missing from the header")
			}
		}
		if strings.Contains(csp, "unsafe") {
			t.Error(name, csp)
		}
	}
}

func TestServedPagesSendCSP(t *testing.T) {
	s, _ := remote(t)
	response, _ := login(t, s, "owner", strings.Repeat("s", 30))
	for name, cookies := range map[string][]*http.Cookie{"no session": nil, "with session": response.Cookies()} {
		r, err := http.NewRequest("GET", s.URL+"/edit/", nil)
		if err != nil {
			t.Fatal(err)
		}
		r.Host = "cv.example.com"
		for _, c := range cookies {
			r.AddCookie(c)
		}
		page, err := s.Client().Do(r)
		if err != nil {
			t.Fatal(err)
		}
		page.Body.Close()
		if csp := page.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "script-src 'nonce-") {
			t.Error(name, "without CSP:", csp)
		}
	}
}
