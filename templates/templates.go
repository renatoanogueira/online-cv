// Package templates guarda os modelos embutidos no binário.
package templates

import "embed"

//go:embed *.html *.css *.js fontes rotulos
var Arquivos embed.FS
