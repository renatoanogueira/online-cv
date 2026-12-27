package content

import "testing"

func TestIcon(t *testing.T) {
	cases := map[string]string{
		"https://www.linkedin.com/in/x":  "linkedin",
		"https://GitHub.com/x":           "github",
		"https://youtu.be/x":             "youtube",
		"https://myblog.example.com/x":   "",
		"https://github.com.example.com": "",
	}
	for address, want := range cases {
		if got := (Link{URL: address}).Icon(); got != want {
			t.Errorf("%s: %q, want %q", address, got, want)
		}
	}
}
