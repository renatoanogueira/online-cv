package privacy

import (
	"crypto/sha256"
	"encoding/hex"
)

// binaries are the only publishable binaries: Archivo (Latin WOFF2 from
// @fontsource-variable/archivo 5.3.1) and the official IBM Plex Mono
// (@ibm/plex-mono 2.5.0). What counts is the checksum of the content, not the
// name or folder: one different byte fails.
var binaries = map[string]bool{
	"e3a28eade21a900c7155a247757f4b2834c07bb7ef07ad7efa55cebaac1e8f5e": true, // Archivo
	"ba204497f16b6d334cee9d1e963a831b73e3a56e1d6300a8489d18df7214b350": true, // Mono Regular
	"6a825b4824c01cbb401e829e5a066a1818411bcb3538b5a5792c5ca9b82343c3": true, // Mono SemiBold
}

// AcceptedBinary says whether the content is one of the publishable binaries.
func AcceptedBinary(data []byte) bool {
	sum := sha256.Sum256(data)
	return binaries[hex.EncodeToString(sum[:])]
}
