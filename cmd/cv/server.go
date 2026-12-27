package main

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/renatoanogueira/online-cv/internal/editor"
	"github.com/renatoanogueira/online-cv/internal/notifier"
)

// The three server programs, configured through the environment.

func env(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

// CV_CLIENT_IP_HEADER is the header where the trusted proxy puts the visitor's
// address; empty, the address of the connection counts.
func clientIPHeader() string { return os.Getenv("CV_CLIENT_IP_HEADER") }

func serve() error {
	return editor.ServeRemote(editor.Remote{
		Env: editor.Env{
			Dir:     env("CV_CONTENT", "/data/content"),
			History: env("CV_HISTORY", "/data/history"),
			Queue:   env("CV_QUEUE", "/queue"),
		},
		Listen:   env("CV_LISTEN", ":8080"),
		Host:     os.Getenv("CV_HOST"),
		User:     os.Getenv("CV_USER"),
		Password: os.Getenv("CV_PASSWORD"),
		Key:      os.Getenv("CV_MCP_KEY"),
		IPHeader: clientIPHeader(),
	})
}

// generator uses no network: it only watches the queue and builds what was asked.
func generator() error {
	queue := env("CV_QUEUE", "/queue")
	target := filepath.Join(env("CV_OUTPUT_DIR", "/public"), "dist")
	for {
		if err := editor.HandleQueue(queue, target); err != nil {
			fmt.Fprintln(os.Stderr, "generator:", err)
		}
		time.Sleep(3 * time.Second)
	}
}

func notify() error {
	s, err := notifier.New(notifier.Config{
		TelegramToken: os.Getenv("TELEGRAM_BOT_TOKEN"),
		TelegramChat:  os.Getenv("TELEGRAM_CHAT_ID"),
		WebhookURL:    os.Getenv("CHAT_BOT_URL"),
		WebhookToken:  os.Getenv("CHAT_BOT_TOKEN"),
		Origin:        os.Getenv("CV_ORIGIN"),
		Notified:      env("CV_NOTIFIED", "/state/notified"),
		QueueStatus:   filepath.Join(env("CV_QUEUE", "/queue"), "status.json"),
	}, editor.ClientIP(clientIPHeader()))
	if err != nil {
		return err
	}
	go s.WatchPublications(10 * time.Second)
	listen := env("CV_LISTEN", ":8080")
	fmt.Println("notifier on", listen)
	return (&http.Server{Addr: listen, Handler: s, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second}).ListenAndServe()
}
