// Package aviso recebe o "Pedir atualização" do site e avisa o dono pelo bot.
// É a única parte com a chave do bot e com saída para a internet.
package aviso

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/mail"
	"os"
	"strings"
	"sync"
	"time"
	"unicode"
)

// Config vem do ambiente.
type Config struct {
	URL, Token, Rotulo string // o envio pelo bot
	Avisado            string // arquivo com o último aviso de publicação entregue
	Origem             string // https://endereço-do-currículo
	EstadoDaFila       string // estado.json: avisa cada publicação
}

const (
	porOrigem = 3  // pedidos por hora de um mesmo endereço
	porDia    = 20 // teto de todos juntos: protege o Telegram do dono
)

// Servico atende o formulário.
type Servico struct {
	c      Config
	quem   func(*http.Request) string
	enviar func(texto string) error
	agora  func() time.Time

	trava sync.Mutex
	dia   []time.Time
	ip    map[string][]time.Time
}

// Novo confere a configuração. quem identifica a origem de um pedido.
func Novo(c Config, quem func(*http.Request) string) (*Servico, error) {
	if !strings.HasPrefix(c.URL, "https://") || c.Token == "" || c.Rotulo == "" || !strings.HasPrefix(c.Origem, "https://") {
		return nil, errors.New("aviso: faltam o endereço do bot (https), a chave, o rótulo ou a origem do site")
	}
	s := &Servico{c: c, quem: quem, agora: time.Now, ip: map[string][]time.Time{}}
	cliente := &http.Client{
		Timeout: 15 * time.Second,
		// a chave vai num cabeçalho próprio: não segue para outro endereço
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	s.enviar = func(texto string) error {
		corpo, err := json.Marshal(map[string]string{"label": c.Rotulo, "message": texto})
		if err != nil {
			return err
		}
		r, err := http.NewRequest(http.MethodPost, c.URL, bytes.NewReader(corpo))
		if err != nil {
			return err
		}
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("x-bot-token", c.Token)
		r.Header.Set("User-Agent", "curriculo-online")
		resposta, err := cliente.Do(r)
		if err != nil {
			return fmt.Errorf("não consegui falar com o bot: %w", err) // o erro traz o endereço, não a chave
		}
		defer resposta.Body.Close()
		var v struct{ Sent int }
		if err := json.NewDecoder(io.LimitReader(resposta.Body, 4096)).Decode(&v); err != nil || resposta.StatusCode != http.StatusOK || v.Sent == 0 {
			return fmt.Errorf("o bot não entregou: HTTP %d, %d enviados", resposta.StatusCode, v.Sent)
		}
		return nil
	}
	return s, nil
}

// limpo recusa quebras de linha e caracteres de controle, para um nome não
// imitar outra mensagem.
func limpo(s string, maximo int) (string, bool) {
	s = strings.TrimSpace(s)
	if s == "" || len([]rune(s)) > maximo {
		return "", false
	}
	for _, r := range s {
		if !unicode.IsPrint(r) {
			return "", false
		}
	}
	return s, true
}

func recentes(lista []time.Time, desde time.Time) []time.Time {
	for len(lista) > 0 && lista[0].Before(desde) {
		lista = lista[1:]
	}
	return lista
}

// cabe conta o pedido, se ainda couber nos limites.
func (s *Servico) cabe(quem string) bool {
	s.trava.Lock()
	defer s.trava.Unlock()
	agora := s.agora()
	s.dia = recentes(s.dia, agora.Add(-24*time.Hour))
	for k, v := range s.ip {
		if s.ip[k] = recentes(v, agora.Add(-time.Hour)); len(s.ip[k]) == 0 {
			delete(s.ip, k)
		}
	}
	if len(s.dia) >= porDia || len(s.ip[quem]) >= porOrigem {
		return false
	}
	s.dia = append(s.dia, agora)
	s.ip[quem] = append(s.ip[quem], agora)
	return true
}

func (s *Servico) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if r.URL.Path != "/api/pedido" {
		http.NotFound(w, r)
		return
	}
	// só o formulário do próprio site, em JSON (outro site não envia isso sem permissão)
	if r.Method != http.MethodPost || r.Header.Get("Origin") != s.c.Origem || r.Header.Get("Content-Type") != "application/json" {
		http.Error(w, "pedido recusado", http.StatusForbidden)
		return
	}
	var p struct {
		Nome  string `json:"nome"`
		Email string `json:"email"`
		Isca  string `json:"site"` // campo escondido: só robô preenche
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&p); err != nil {
		http.Error(w, "pedido inválido", http.StatusBadRequest)
		return
	}
	nome, okNome := limpo(p.Nome, 120)
	email, okEmail := limpo(p.Email, 254)
	if endereco, err := mail.ParseAddress(email); !okNome || !okEmail || err != nil || endereco.Address != email {
		http.Error(w, "nome ou e-mail inválido", http.StatusBadRequest)
		return
	}
	if p.Isca != "" {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if !s.cabe(s.quem(r)) {
		http.Error(w, "muitos pedidos; tente mais tarde", http.StatusTooManyRequests)
		return
	}
	if err := s.enviar(fmt.Sprintf("Pedido de atualização do currículo\nNome: %s\nE-mail: %s", nome, email)); err != nil {
		fmt.Fprintln(os.Stderr, "aviso:", err) // sem os dados de quem pediu
		http.Error(w, "não foi possível enviar", http.StatusBadGateway)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// VigiarPublicacoes avisa o dono de cada publicação nova, inclusive a que
// terminou com este serviço parado.
func (s *Servico) VigiarPublicacoes(intervalo time.Duration) {
	var ultimo string
	if dados, err := os.ReadFile(s.c.Avisado); err == nil {
		ultimo = string(dados)
	}
	falhas := 0
	for ; ; time.Sleep(intervalo) {
		agora := s.publicacao()
		if agora == "" || agora == ultimo {
			continue
		}
		if err := s.enviar(agora); err != nil {
			fmt.Fprintln(os.Stderr, "aviso:", err)
			// desiste depois de três: a mensagem pode ter chegado mesmo assim
			if falhas++; falhas < 3 {
				continue
			}
		}
		ultimo, falhas = agora, 0
		if err := os.WriteFile(s.c.Avisado, []byte(ultimo), 0o600); err != nil {
			fmt.Fprintln(os.Stderr, "aviso:", err)
		}
	}
}

func (s *Servico) publicacao() string {
	dados, err := os.ReadFile(s.c.EstadoDaFila)
	if err != nil {
		return ""
	}
	var e struct{ Situacao, Quem, Quando string }
	if json.Unmarshal(dados, &e) != nil || (e.Situacao != "no ar" && e.Situacao != "falhou") {
		return ""
	}
	quem := "pela tela"
	if e.Quem == "claude" {
		quem = "pelo Claude"
	}
	if e.Situacao == "falhou" {
		return fmt.Sprintf("A publicação do currículo pedida %s falhou (%s). O que estava no ar continua.", quem, e.Quando)
	}
	return fmt.Sprintf("Currículo publicado %s (%s).", quem, e.Quando)
}
