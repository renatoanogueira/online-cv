package conteudo

import "testing"

func TestIcone(t *testing.T) {
	casos := map[string]string{
		"https://www.linkedin.com/in/x":  "linkedin",
		"https://GitHub.com/x":           "github",
		"https://youtu.be/x":             "youtube",
		"https://meublog.example.com/x":  "",
		"https://github.com.example.com": "",
	}
	for endereco, quer := range casos {
		if tem := (Link{URL: endereco}).Icone(); tem != quer {
			t.Errorf("%s: %q, queria %q", endereco, tem, quer)
		}
	}
}
