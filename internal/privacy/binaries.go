package privacy

import (
	"crypto/sha256"
	"encoding/hex"
)

// binaries are the only publishable binaries: the fonts and the README
// screenshots. The fonts are Archivo (Latin WOFF2 from
// @fontsource-variable/archivo 5.3.1) and the official IBM Plex Mono
// (@ibm/plex-mono 2.5.0). What counts is the checksum of the content, not the
// name or folder: one different byte fails.
//
// The screenshots in docs/images show only the fictitious example. The check
// cannot read an image: look at a new one before adding its sum here.
var binaries = map[string]bool{
	"e3a28eade21a900c7155a247757f4b2834c07bb7ef07ad7efa55cebaac1e8f5e": true, // Archivo
	"ba204497f16b6d334cee9d1e963a831b73e3a56e1d6300a8489d18df7214b350": true, // Mono Regular
	"6a825b4824c01cbb401e829e5a066a1818411bcb3538b5a5792c5ca9b82343c3": true, // Mono SemiBold
	"b610d1238cd474edd31fe693f9a631c33070cb0f8e2598629a49903eef8b0702": true, // download-en.png
	"7cce04c6f2fa1a155605a814cd0c53412041498337f17cf4b747a2b1eafaa035": true, // download-es.png
	"d96d0b0643e50e54f80e0847400d4725e6b13866474587dfdb052ff9da5fe006": true, // download-pt.png
	"d049aebceecb00b5803cb2f9d80787eab38367038706ce5e643be66ab16b2736": true, // editor-en.png
	"28fec1dbac6b9f5ad41dc5caca40a618d3c9a7b676ef0c98cbd938d48d0e1a7d": true, // editor-pt.png
	"06041864651f2fccc20201e5085ac9d5094c4db9e876317f14b152910acdf9f1": true, // page-dark.png
	"fdd013ed4def51d3d0bf392650f52b4e3469d6d550b83061876668e04539e0e5": true, // page-en.png
	"cbfc4700fe49232d1377a99c34675a4af0d12a320fae82df696089b6ae1d137b": true, // page-es.png
	"1d6e4bd708006e19d68de34cff2deb4818c59d4130f616968c5f93814e20f98b": true, // page-pt.png
	"6a6ff694a6614130fd8fb675da118f5250d0f8c8f5c99521a3c1a1beed1bd872": true, // pdf-en.png
	"20b5fbabd76c154777cb3df375ade0ba56041ecd8f2ce5bd0caddac598c78154": true, // pdf-es.png
	"1962bf9bcd44cebc9aef58ada98e3d69bbf3b3ce6b27879af01d8ac063505466": true, // pdf-pt.png
}

// AcceptedBinary says whether the content is one of the publishable binaries.
func AcceptedBinary(data []byte) bool {
	sum := sha256.Sum256(data)
	return binaries[hex.EncodeToString(sum[:])]
}
