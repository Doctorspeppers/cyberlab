package lab

import (
	"regexp"
	"strings"
	"testing"
)

func TestNewSlugEhRotuloDNSValido(t *testing.T) {
	// O slug entra em nome de container, de rede e em subdomínio. Se ele
	// escapar do formato de rótulo DNS, o roteamento do Traefik quebra.
	valido := regexp.MustCompile(`^[a-z0-9]+$`)

	vistos := make(map[string]bool)
	for i := 0; i < 500; i++ {
		s, err := NewSlug()
		if err != nil {
			t.Fatalf("NewSlug falhou: %v", err)
		}
		if len(s) != slugLength {
			t.Fatalf("slug %q tem %d caracteres, esperado %d", s, len(s), slugLength)
		}
		if !valido.MatchString(s) {
			t.Fatalf("slug %q tem caractere fora de [a-z0-9]", s)
		}
		vistos[s] = true
	}

	// Não é teste de criptografia, só um alarme para o caso do sorteio
	// degenerar e passar a repetir slugs — o que causaria colisão de nome.
	if len(vistos) < 400 {
		t.Errorf("apenas %d slugs distintos em 500 sorteios; a entropia caiu", len(vistos))
	}
}

func TestSlugEvitaCaracteresAmbiguos(t *testing.T) {
	// Slugs são lidos em voz alta em aula; 0/o e 1/l/i se confundem.
	for _, c := range "01lio" {
		if strings.ContainsRune(slugAlphabet, c) {
			t.Errorf("alfabeto do slug contém o caractere ambíguo %q", c)
		}
	}
}

func TestNamer(t *testing.T) {
	n := Namer{Prefix: "cl", Slug: "abc123"}

	casos := []struct {
		got, want string
	}{
		{n.Container("kali"), "cl-abc123-kali"},
		{n.Network("dmz"), "cl-abc123-dmz"},
		{n.EgressNetwork(), "cl-abc123-egress"},
		{n.EdgeNetwork(), "cl-abc123-edge"},
		{n.Sidecar("web", 8080), "cl-abc123-web-proxy-8080"},
		{n.Hostname("dvwa"), "dvwa-abc123"},
	}
	for _, c := range casos {
		if c.got != c.want {
			t.Errorf("nome = %q, esperado %q", c.got, c.want)
		}
	}
}

func TestNodeFromContainer(t *testing.T) {
	n := Namer{Prefix: "cl", Slug: "abc123"}

	casos := []struct {
		entrada, want string
	}{
		{"cl-abc123-kali", "kali"},
		{"/cl-abc123-kali", "kali"}, // a API do Docker devolve com barra
		{"cl-abc123-web-proxy-80", "web-proxy-80"},
		{"cl-outro-kali", ""}, // outro lab
		{"nginx", ""},         // container de outro projeto no host
		{"cl-abc123", ""},     // sem o sufixo do nó
	}

	for _, c := range casos {
		if got := n.NodeFromContainer(c.entrada); got != c.want {
			t.Errorf("NodeFromContainer(%q) = %q, esperado %q", c.entrada, got, c.want)
		}
	}
}

func TestNodeFromContainerEhInversoDeContainer(t *testing.T) {
	n := Namer{Prefix: "clv", Slug: "y8ggne"}
	for _, node := range []string{"kali", "web", "db", "estacao-2"} {
		if got := n.NodeFromContainer(n.Container(node)); got != node {
			t.Errorf("ida e volta de %q resultou em %q", node, got)
		}
	}
}

func TestStripPrefix(t *testing.T) {
	n := Namer{Prefix: "cl", Slug: "abc123"}
	if got := stripPrefix("cl-abc123-dmz", n); got != "dmz" {
		t.Errorf("stripPrefix = %q, esperado \"dmz\"", got)
	}
	// Rede de fora do lab precisa passar intacta, para não virar um nome
	// lógico inventado na topologia.
	if got := stripPrefix("bridge", n); got != "bridge" {
		t.Errorf("stripPrefix = %q, esperado \"bridge\"", got)
	}
}
