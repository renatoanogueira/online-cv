package notifier

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// A channel delivers one plain-text message to the owner. To add another, write
// a function like these two and choose it in channel.

const telegramAPI = "https://api.telegram.org"

var telegramToken = regexp.MustCompile(`^[0-9]+:[A-Za-z0-9_-]+$`)

func channel(c Config) (func(string) error, error) {
	switch {
	case c.TelegramToken != "" || c.TelegramChat != "":
		// the token goes into the URL: only its own alphabet, and never echoed
		if !telegramToken.MatchString(c.TelegramToken) || c.TelegramChat == "" {
			return nil, errors.New("notifier: Telegram needs TELEGRAM_BOT_TOKEN (as given by BotFather) and TELEGRAM_CHAT_ID")
		}
		return telegram(c), nil
	case c.WebhookURL != "" || c.WebhookToken != "":
		if !strings.HasPrefix(c.WebhookURL, "https://") || c.WebhookToken == "" {
			return nil, errors.New("notifier: the webhook needs CHAT_BOT_URL (https) and CHAT_BOT_TOKEN")
		}
		return webhook(c), nil
	}
	return nil, errors.New("notifier: no bot configured: set TELEGRAM_BOT_TOKEN and TELEGRAM_CHAT_ID, or CHAT_BOT_URL and CHAT_BOT_TOKEN")
}

// telegram sends through the Bot API. No parse_mode: name and email come from
// the visitor and must stay plain text.
func telegram(c Config) func(string) error {
	api := c.telegramAPI
	if api == "" {
		api = telegramAPI
	}
	address := api + "/bot" + c.TelegramToken + "/sendMessage"
	return func(text string) error {
		var answer struct {
			OK bool `json:"ok"`
		}
		status, err := post(c.transport, address, nil, map[string]string{"chat_id": c.TelegramChat, "text": text}, &answer)
		if err != nil {
			return fmt.Errorf("could not reach Telegram: %s", redact(err, address, c.TelegramToken))
		}
		if status != http.StatusOK || !answer.OK {
			return fmt.Errorf("delivery refused by Telegram: HTTP %d", status)
		}
		return nil
	}
}

// webhook posts {"message": "..."} with the token in x-bot-token and expects
// {"sent": 1}.
func webhook(c Config) func(string) error {
	return func(text string) error {
		var answer struct {
			Sent int `json:"sent"`
		}
		status, err := post(c.transport, c.WebhookURL, http.Header{"X-Bot-Token": {c.WebhookToken}}, map[string]string{"message": text}, &answer)
		if err != nil {
			return fmt.Errorf("could not reach the webhook: %s", redact(err, c.WebhookURL, c.WebhookToken))
		}
		if status != http.StatusOK || answer.Sent == 0 {
			return fmt.Errorf("the webhook did not deliver: HTTP %d, %d sent", status, answer.Sent)
		}
		return nil
	}
}

// post sends a JSON body and decodes the answer. It never follows a redirect:
// the token must not travel to another address.
func post(transport http.RoundTripper, address string, header http.Header, body, answer any) (int, error) {
	data, err := json.Marshal(body)
	if err != nil {
		return 0, err
	}
	r, err := http.NewRequest(http.MethodPost, address, bytes.NewReader(data))
	if err != nil {
		return 0, err
	}
	if header != nil {
		r.Header = header.Clone()
	}
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("User-Agent", "online-cv")
	client := &http.Client{
		Transport:     transport,
		Timeout:       15 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	response, err := client.Do(r)
	if err != nil {
		return 0, err
	}
	defer response.Body.Close()
	// an answer that is not the expected JSON simply leaves answer empty
	_ = json.NewDecoder(io.LimitReader(response.Body, 64<<10)).Decode(answer)
	return response.StatusCode, nil
}

// redact gives the reason of a failure without the address or the token: the
// error of http.Client quotes the URL, and Telegram's URL holds the token.
func redact(err error, secrets ...string) string {
	var u *url.Error
	if errors.As(err, &u) {
		err = u.Err
	}
	text := err.Error()
	for _, s := range secrets {
		text = strings.ReplaceAll(text, s, "***")
	}
	return text
}
