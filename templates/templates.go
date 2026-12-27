// Package templates holds the templates embedded in the binary.
package templates

import "embed"

//go:embed *.html *.css *.js fonts labels
var Files embed.FS
