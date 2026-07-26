package lab

import (
	"strings"
	"testing"
)

const templateValido = `
name: exemplo
description: cenário de teste
version: 1
networks:
  - name: dmz
    subnet: 10.10.1.0/24
    internal: true
  - name: interna
    internal: true
nodes:
  - name: kali
    image: kalilinux/kali-rolling
    networks: [dmz]
    capabilities: [NET_ADMIN]
    egress: true
  - name: web
    image: nginx
    networks: [dmz, interna]
    expose_http:
      - port: 80
        subdomain: site
limits:
  cpus: "0.5"
  memory: 512m
ttl_hours: 6
`

func TestParseTemplateValido(t *testing.T) {
	tmpl, err := ParseTemplate([]byte(templateValido))
	if err != nil {
		t.Fatalf("template válido foi rejeitado: %v", err)
	}

	if tmpl.Name != "exemplo" {
		t.Errorf("Name = %q, esperado \"exemplo\"", tmpl.Name)
	}
	if len(tmpl.Nodes) != 2 || len(tmpl.Networks) != 2 {
		t.Errorf("esperava 2 nós e 2 redes, veio %d e %d", len(tmpl.Nodes), len(tmpl.Networks))
	}
	if tmpl.TTLHours != 6 {
		t.Errorf("TTLHours = %d, esperado 6", tmpl.TTLHours)
	}
	if !tmpl.UsesEgress() {
		t.Error("UsesEgress devolveu false, mas o nó kali declara egress: true")
	}

	// Um nó sem shell declarado precisa cair no padrão, senão o bastion não
	// sabe o que executar.
	for _, n := range tmpl.Nodes {
		if n.Shell == "" {
			t.Errorf("nó %q ficou sem shell; o padrão não foi aplicado", n.Name)
		}
	}
}

func TestTTLPadraoQuandoAusente(t *testing.T) {
	src := strings.Replace(templateValido, "ttl_hours: 6", "", 1)
	tmpl, err := ParseTemplate([]byte(src))
	if err != nil {
		t.Fatalf("parse falhou: %v", err)
	}
	if tmpl.TTLHours != defaultTTLHours {
		t.Errorf("TTLHours = %d, esperado o padrão %d", tmpl.TTLHours, defaultTTLHours)
	}
}

// Cada caso aqui é um erro que, se passasse pela validação, só apareceria no
// meio de uma aula — no provisionamento ou pior, no roteamento.
func TestTemplatesInvalidos(t *testing.T) {
	casos := []struct {
		nome     string
		yaml     string
		contains string
	}{
		{
			nome: "nó referencia rede inexistente",
			yaml: `
name: t
nodes:
  - name: a
    image: alpine
    networks: [naoexiste]
`,
			contains: "não está declarada",
		},
		{
			nome: "rede compartilhada sem subnet",
			yaml: `
name: aula
networks:
  - name: sala
    shared: true
    internal: true
nodes:
  - name: pc
    image: alpine
    networks: [sala]
`,
			contains: "precisa declarar subnet",
		},
		{
			nome: "rede usa o nome reservado das compartilhadas",
			yaml: `
name: aula
networks:
  - name: shared
    subnet: 10.99.0.0/24
nodes:
  - name: pc
    image: alpine
    networks: [shared]
`,
			contains: "nome reservado",
		},
		{
			nome: "nome de template com maiúscula",
			yaml: `
name: Exemplo
nodes:
  - name: a
    image: alpine
    networks: []
`,
			contains: "inválido",
		},
		{
			nome: "sem nós",
			yaml: `
name: vazio
networks:
  - name: rede
`,
			contains: "nenhum nó",
		},
		{
			nome: "nó sem imagem",
			yaml: `
name: t
networks:
  - name: rede
nodes:
  - name: a
    networks: [rede]
`,
			contains: "não declara imagem",
		},
		{
			nome: "nó sem rede nenhuma e sem egress",
			yaml: `
name: t
nodes:
  - name: a
    image: alpine
`,
			contains: "não está em nenhuma rede",
		},
		{
			nome: "sub-rede inválida",
			yaml: `
name: t
networks:
  - name: rede
    subnet: 10.10.1.0
nodes:
  - name: a
    image: alpine
    networks: [rede]
`,
			contains: "CIDR",
		},
		{
			nome: "rede duplicada",
			yaml: `
name: t
networks:
  - name: rede
  - name: rede
nodes:
  - name: a
    image: alpine
    networks: [rede]
`,
			contains: "mais de uma vez",
		},
		{
			nome: "nó duplicado",
			yaml: `
name: t
networks:
  - name: rede
nodes:
  - name: a
    image: alpine
    networks: [rede]
  - name: a
    image: alpine
    networks: [rede]
`,
			contains: "mais de uma vez",
		},
		{
			nome: "dois nós disputando o mesmo subdomínio",
			yaml: `
name: t
networks:
  - name: rede
nodes:
  - name: a
    image: alpine
    networks: [rede]
    expose_http:
      - port: 80
        subdomain: site
  - name: b
    image: alpine
    networks: [rede]
    expose_http:
      - port: 80
        subdomain: site
`,
			contains: "mais de um nó",
		},
		{
			nome: "capability malformada",
			yaml: `
name: t
networks:
  - name: rede
nodes:
  - name: a
    image: alpine
    networks: [rede]
    capabilities: ["NET ADMIN"]
`,
			contains: "capability",
		},
		{
			nome: "nome de rede reservado",
			yaml: `
name: t
networks:
  - name: egress
nodes:
  - name: a
    image: alpine
    networks: [egress]
`,
			contains: "reservado",
		},
		{
			nome: "porta fora da faixa",
			yaml: `
name: t
networks:
  - name: rede
nodes:
  - name: a
    image: alpine
    networks: [rede]
    expose_http:
      - port: 70000
        subdomain: site
`,
			contains: "fora da faixa",
		},
		{
			nome: "campo desconhecido",
			yaml: `
name: t
networks:
  - name: rede
nodes:
  - name: a
    image: alpine
    networks: [rede]
typo_aqui: true
`,
			contains: "interpretar YAML",
		},
	}

	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			_, err := ParseTemplate([]byte(c.yaml))
			if err == nil {
				t.Fatal("template inválido foi aceito")
			}
			if !strings.Contains(err.Error(), c.contains) {
				t.Errorf("erro %q não menciona %q", err, c.contains)
			}
		})
	}
}

// As pessoas escrevem capabilities de várias formas; todas devem chegar ao
// Docker na forma canônica, sem obrigar o autor do template a decorar o
// formato exato.
func TestCapabilitiesSaoNormalizadas(t *testing.T) {
	src := `
name: t
networks:
  - name: rede
nodes:
  - name: a
    image: alpine
    networks: [rede]
    capabilities: [CAP_NET_ADMIN, net_raw, "  SYS_PTRACE  "]
`
	tmpl, err := ParseTemplate([]byte(src))
	if err != nil {
		t.Fatalf("parse falhou: %v", err)
	}

	want := []string{"NET_ADMIN", "NET_RAW", "SYS_PTRACE"}
	got := tmpl.Nodes[0].Capabilities
	if len(got) != len(want) {
		t.Fatalf("capabilities = %v, esperado %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("capability[%d] = %q, esperado %q", i, got[i], want[i])
		}
	}
}

func TestLimitsConversao(t *testing.T) {
	casos := []struct {
		cpus    string
		memory  string
		wantCPU int64
		wantMem int64
	}{
		{"", "", 0, 0},
		{"0.5", "512m", 500_000_000, 512 << 20},
		{"1", "1g", 1_000_000_000, 1 << 30},
		{"2.5", "256mb", 2_500_000_000, 256 << 20},
		{"0.25", "64k", 250_000_000, 64 << 10},
	}

	for _, c := range casos {
		l := Limits{CPUs: c.cpus, Memory: c.memory}

		gotCPU, err := l.NanoCPUs()
		if err != nil {
			t.Errorf("NanoCPUs(%q) devolveu erro: %v", c.cpus, err)
		} else if gotCPU != c.wantCPU {
			t.Errorf("NanoCPUs(%q) = %d, esperado %d", c.cpus, gotCPU, c.wantCPU)
		}

		gotMem, err := l.MemoryBytes()
		if err != nil {
			t.Errorf("MemoryBytes(%q) devolveu erro: %v", c.memory, err)
		} else if gotMem != c.wantMem {
			t.Errorf("MemoryBytes(%q) = %d, esperado %d", c.memory, gotMem, c.wantMem)
		}
	}
}

func TestLimitsInvalidos(t *testing.T) {
	if _, err := (Limits{CPUs: "muitos"}).NanoCPUs(); err == nil {
		t.Error("cpus não numérico foi aceito")
	}
	if _, err := (Limits{CPUs: "-1"}).NanoCPUs(); err == nil {
		t.Error("cpus negativo foi aceito")
	}
	if _, err := (Limits{Memory: "grande"}).MemoryBytes(); err == nil {
		t.Error("memory inválida foi aceita")
	}
}

func TestEffectiveLimitsCaiParaODoTemplate(t *testing.T) {
	tmpl := &Template{Limits: Limits{CPUs: "0.5", Memory: "512m"}}

	semProprios := NodeSpec{Name: "a"}
	if got := tmpl.EffectiveLimits(semProprios); got.CPUs != "0.5" {
		t.Errorf("nó sem limits próprios deveria herdar 0.5, veio %q", got.CPUs)
	}

	comProprios := NodeSpec{Name: "b", Limits: &Limits{CPUs: "2", Memory: "4g"}}
	if got := tmpl.EffectiveLimits(comProprios); got.CPUs != "2" {
		t.Errorf("nó com limits próprios deveria usar 2, veio %q", got.CPUs)
	}
}
