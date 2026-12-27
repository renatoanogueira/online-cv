package aviso

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPedido(t *testing.T) {
	s, err := Novo(Config{URL: "https://bot.example.com", Token: "x", Rotulo: "r", Origem: "https://cv.example.com"},
		func(r *http.Request) string { return r.Header.Get("quem") })
	if err != nil {
		t.Fatal(err)
	}
	var enviados []string
	s.enviar = func(texto string) error { enviados = append(enviados, texto); return nil }
	pede := func(quem, origem, corpo string) int {
		r := httptest.NewRequest(http.MethodPost, "/api/pedido", strings.NewReader(corpo))
		r.Header.Set("Origin", origem)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("quem", quem)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w.Code
	}
	certo := `{"nome":"Ana","email":"ana@example.com"}`
	const site = "https://cv.example.com"
	if c := pede("a", "https://outro.example.com", certo); c != http.StatusForbidden {
		t.Error("outra origem:", c)
	}
	for _, ruim := range []string{`{"nome":"Ana\nFalso","email":"ana@example.com"}`, `{"nome":"Ana","email":"Ana <ana@example.com>"}`, `{"nome":"","email":"a@b.com"}`} {
		if c := pede("a", site, ruim); c != http.StatusBadRequest {
			t.Error("aceitou", ruim, c)
		}
	}
	if c := pede("a", site, `{"nome":"Robô","email":"r@example.com","site":"x"}`); c != http.StatusNoContent || len(enviados) != 0 {
		t.Error("a isca não funcionou:", c, enviados)
	}
	for range porOrigem {
		if c := pede("a", site, certo); c != http.StatusNoContent {
			t.Fatal(c)
		}
	}
	if c := pede("a", site, certo); c != http.StatusTooManyRequests {
		t.Error("sem limite por origem:", c)
	}
	for i := range porDia {
		pede(string(rune('b'+i)), site, certo)
	}
	if len(enviados) != porDia {
		t.Errorf("sem teto diário: %d", len(enviados))
	}
}
