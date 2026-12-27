package privacidade

import (
	"crypto/sha256"
	"encoding/hex"
)

// binarios são os únicos binários publicáveis: a Archivo (WOFF2 latino de
// @fontsource-variable/archivo 5.3.1) e a IBM Plex Mono oficial
// (@ibm/plex-mono 2.5.0). Vale a soma
// do conteúdo, não o nome nem a pasta: um byte diferente reprova.
var binarios = map[string]bool{
	"e3a28eade21a900c7155a247757f4b2834c07bb7ef07ad7efa55cebaac1e8f5e": true, // Archivo
	"ba204497f16b6d334cee9d1e963a831b73e3a56e1d6300a8489d18df7214b350": true, // Mono Regular
	"6a825b4824c01cbb401e829e5a066a1818411bcb3538b5a5792c5ca9b82343c3": true, // Mono SemiBold
}

// BinarioAceito diz se o conteúdo é um dos binários publicáveis.
func BinarioAceito(dados []byte) bool {
	soma := sha256.Sum256(dados)
	return binarios[hex.EncodeToString(soma[:])]
}
