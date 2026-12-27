// Command cv builds and validates the résumé site.
package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/renatoanogueira/online-cv/internal/editor"
	"github.com/renatoanogueira/online-cv/internal/site"
)

const (
	source = "content"
	target = "dist"

	editorPort = 8766
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "cv:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	usage := errors.New("usage: cv build [--no-pdf] | cv validate [--no-pdf] | cv privacy | cv edit | cv mcp [folder] | cv serve | cv generator | cv notifier")
	// the "ask for an update" form only exists where something receives it
	site.ContactForm = os.Getenv("CV_CONTACT_FORM") != ""
	if len(args) == 2 && args[1] == "--no-pdf" && (args[0] == "build" || args[0] == "validate") {
		site.WithPDF = false
		args = args[:1]
	}
	if len(args) >= 1 && args[0] == "mcp" && len(args) <= 2 {
		// the folder comes as an argument: Claude opens the program from elsewhere
		dir := source
		if len(args) == 2 {
			dir = args[1]
		}
		return editor.MCP(dir, os.Stdin, os.Stdout)
	}
	if len(args) != 1 {
		return usage
	}
	switch args[0] {
	case "serve":
		return serve()
	case "generator":
		return generator()
	case "notifier":
		return notify()
	case "build":
		return site.Build(source, target)
	case "validate":
		return site.Validate(source, target)
	case "edit":
		return editor.Serve(source, editorPort)
	case "privacy":
		// every file of the current folder, for the hook and CI
		return site.Privacy(source, ".")
	default:
		return usage
	}
}
