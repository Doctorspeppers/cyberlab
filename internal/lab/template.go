// Package lab contém a engine de labs: o spec declarativo dos cenários, o
// provisionamento no Docker e a reconciliação do estado.
package lab

import (
	"fmt"
	"net/netip"
	"regexp"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// Template é um cenário de aula declarado em YAML.
type Template struct {
	Name        string        `yaml:"name"`
	Description string        `yaml:"description"`
	Version     int           `yaml:"version"`
	Networks    []NetworkSpec `yaml:"networks"`
	Nodes       []NodeSpec    `yaml:"nodes"`
	Limits      Limits        `yaml:"limits"`
	TTLHours    int           `yaml:"ttl_hours"`

	// Roteiro é o guia da aula em Markdown, visível apenas para instrutores.
	// Não vem do YAML: mora num arquivo irmão `<template>.roteiro.md`, que o
	// catálogo carrega. Um roteiro de aula longa tem centenas de linhas, e
	// prendê-lo dentro de uma string YAML tornaria as duas coisas piores —
	// o template ilegível e o roteiro impossível de revisar como texto.
	Roteiro string `yaml:"-"`
}

// NetworkSpec é uma rede do lab.
type NetworkSpec struct {
	Name string `yaml:"name"`
	// Description explica o papel da rede no cenário. Aparece no painel: sem
	// isso, o aluno vê "dmz" e "interna" e precisa adivinhar o que separa uma
	// da outra — justamente o que a aula quer ensinar.
	Description string `yaml:"description"`
	Subnet      string `yaml:"subnet"`
	// Internal corta a saída para a internet e para a LAN do host. É o
	// mecanismo de isolamento — o padrão recomendado para redes de lab.
	Internal bool `yaml:"internal"`
	// Shared tira a rede do namespace do lab: ela é criada uma vez, com nome
	// global, e todos os labs que a declaram caem na mesma. É o que permite
	// uma aula em que os alunos se enxergam.
	//
	// É a única exceção ao isolamento por aluno da plataforma, e por isso
	// precisa ser declarada explicitamente — o padrão continua sendo rede por
	// lab, onde o container de um aluno nunca alcança o de outro.
	Shared bool `yaml:"shared"`
}

// NodeSpec é um container do lab.
type NodeSpec struct {
	Name         string            `yaml:"name"`
	Image        string            `yaml:"image"`
	Networks     []string          `yaml:"networks"`
	Capabilities []string          `yaml:"capabilities"`
	Env          map[string]string `yaml:"env"`
	Command      []string          `yaml:"command"`
	Shell        string            `yaml:"shell"`
	// Egress anexa a este nó uma rede com saída para a internet, criada por
	// lab. Serve para o nó do atacante instalar ferramentas sem furar o
	// isolamento dos alvos.
	Egress     bool         `yaml:"egress"`
	ExposeHTTP []HTTPExpose `yaml:"expose_http"`
	Limits     *Limits      `yaml:"limits"`
}

// HTTPExpose publica uma porta HTTP do nó sob um subdomínio próprio.
type HTTPExpose struct {
	Port      int    `yaml:"port"`
	Subdomain string `yaml:"subdomain"`
}

// Limits são os tetos de recurso aplicados a cada container.
type Limits struct {
	CPUs   string `yaml:"cpus"`   // ex. "0.5"
	Memory string `yaml:"memory"` // ex. "512m"
	PIDs   int64  `yaml:"pids"`
}

// DefaultShell é usado quando o nó não declara um.
const DefaultShell = "/bin/sh"

// defaultTTLHours limita quanto tempo um lab sobrevive sem uso. Sem teto, um
// VPS enche em poucas semanas.
const defaultTTLHours = 8

var (
	// Nomes entram em nomes de container, rede e subdomínio, então precisam
	// ser rótulos DNS válidos.
	nameRE = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,30}[a-z0-9])?$`)
	// Capabilities são passadas ao Docker; aceitar só o formato canônico
	// evita repassar lixo ao daemon.
	capRE = regexp.MustCompile(`^[A-Z][A-Z0-9_]*$`)
)

// ValidName informa se s é um nome válido de template, rede ou nó — mesma
// regra usada internamente por Validate. Exportada para o editor de cenários
// (fase 15) dar feedback instantâneo de formato de slug sem duplicar a regra.
func ValidName(s string) bool { return nameRE.MatchString(s) }

// ParseTemplate lê e valida um template. Um template inválido nunca chega ao
// provisionamento: é melhor falhar aqui, na carga do catálogo, do que no meio
// de uma aula.
func ParseTemplate(data []byte) (*Template, error) {
	var t Template
	dec := yaml.NewDecoder(strings.NewReader(string(data)))
	dec.KnownFields(true) // campo desconhecido é erro, não silêncio
	if err := dec.Decode(&t); err != nil {
		return nil, fmt.Errorf("interpretar YAML do template: %w", err)
	}
	t.applyDefaults()
	if err := t.Validate(); err != nil {
		return nil, err
	}
	return &t, nil
}

func (t *Template) applyDefaults() {
	if t.TTLHours <= 0 {
		t.TTLHours = defaultTTLHours
	}
	for i := range t.Nodes {
		if t.Nodes[i].Shell == "" {
			t.Nodes[i].Shell = DefaultShell
		}
		for j, c := range t.Nodes[i].Capabilities {
			t.Nodes[i].Capabilities[j] = normalizeCapability(c)
		}
	}
}

// normalizeCapability aceita as formas que as pessoas escrevem na prática
// (`CAP_NET_ADMIN`, `net_admin`, com espaços) e devolve a canônica que vai
// para o Docker. A validação depois disso pega o que sobrar de malformado.
func normalizeCapability(c string) string {
	c = strings.ToUpper(strings.TrimSpace(c))
	return strings.TrimPrefix(c, "CAP_")
}

// Validate confere a coerência interna do template.
func (t *Template) Validate() error {
	if !nameRE.MatchString(t.Name) {
		return fmt.Errorf("nome do template %q inválido: use minúsculas, dígitos e hífen, começando e terminando por caractere alfanumérico", t.Name)
	}
	if len(t.Nodes) == 0 {
		return fmt.Errorf("template %q não declara nenhum nó", t.Name)
	}

	netNames := make(map[string]bool, len(t.Networks))
	for _, n := range t.Networks {
		if !nameRE.MatchString(n.Name) {
			return fmt.Errorf("nome de rede %q inválido no template %q", n.Name, t.Name)
		}
		if netNames[n.Name] {
			return fmt.Errorf("rede %q declarada mais de uma vez no template %q", n.Name, t.Name)
		}
		netNames[n.Name] = true

		if n.Name == egressNetworkName {
			return fmt.Errorf("rede %q usa um nome reservado: a rede de egress é criada automaticamente para os nós com egress: true", n.Name)
		}
		if n.Name == sharedNetworkInfix {
			return fmt.Errorf("rede %q usa um nome reservado: %q é o infixo que marca as redes compartilhadas", n.Name, sharedNetworkInfix)
		}
		if n.Subnet != "" {
			if _, err := netip.ParsePrefix(n.Subnet); err != nil {
				return fmt.Errorf("sub-rede %q da rede %q não é um CIDR válido: %w", n.Subnet, n.Name, err)
			}
		}

		// Numa rede por lab a sub-rede é preferência: se colidir, o Docker
		// escolhe outra e o lab sobe do mesmo jeito. Numa rede compartilhada
		// isso não serve — a faixa é combinada de antemão com quem vai varrer
		// a rede, e mudar sozinha quebraria a aula em silêncio.
		if n.Shared && n.Subnet == "" {
			return fmt.Errorf("rede compartilhada %q precisa declarar subnet: sem faixa fixa, quem varre a rede não sabe o que procurar", n.Name)
		}
	}

	if err := t.Limits.validate("limits do template"); err != nil {
		return err
	}

	nodeNames := make(map[string]bool, len(t.Nodes))
	subdomains := make(map[string]bool)

	for _, node := range t.Nodes {
		if !nameRE.MatchString(node.Name) {
			return fmt.Errorf("nome de nó %q inválido no template %q", node.Name, t.Name)
		}
		if nodeNames[node.Name] {
			return fmt.Errorf("nó %q declarado mais de uma vez no template %q", node.Name, t.Name)
		}
		nodeNames[node.Name] = true

		if strings.TrimSpace(node.Image) == "" {
			return fmt.Errorf("nó %q não declara imagem", node.Name)
		}
		if len(node.Networks) == 0 && !node.Egress {
			return fmt.Errorf("nó %q não está em nenhuma rede: declare ao menos uma rede ou egress: true", node.Name)
		}

		seen := make(map[string]bool, len(node.Networks))
		for _, n := range node.Networks {
			if !netNames[n] {
				return fmt.Errorf("nó %q referencia a rede %q, que não está declarada", node.Name, n)
			}
			if seen[n] {
				return fmt.Errorf("nó %q lista a rede %q mais de uma vez", node.Name, n)
			}
			seen[n] = true
		}

		for _, c := range node.Capabilities {
			if !capRE.MatchString(c) {
				return fmt.Errorf("capability %q do nó %q inválida: use o formato NET_ADMIN", c, node.Name)
			}
		}

		for _, e := range node.ExposeHTTP {
			if e.Port < 1 || e.Port > 65535 {
				return fmt.Errorf("porta %d exposta pelo nó %q fora da faixa válida", e.Port, node.Name)
			}
			if !nameRE.MatchString(e.Subdomain) {
				return fmt.Errorf("subdomínio %q do nó %q inválido: precisa ser um rótulo DNS", e.Subdomain, node.Name)
			}
			if subdomains[e.Subdomain] {
				return fmt.Errorf("subdomínio %q usado por mais de um nó no template %q", e.Subdomain, t.Name)
			}
			subdomains[e.Subdomain] = true
		}

		if node.Limits != nil {
			if err := node.Limits.validate("limits do nó " + node.Name); err != nil {
				return err
			}
		}
	}

	return nil
}

// EffectiveLimits devolve os limites do nó, caindo para os do template quando
// o nó não declara os seus.
func (t *Template) EffectiveLimits(node NodeSpec) Limits {
	if node.Limits == nil {
		return t.Limits
	}
	return *node.Limits
}

// UsesEgress informa se algum nó precisa de saída para a internet, o que
// implica criar a rede de egress do lab.
func (t *Template) UsesEgress() bool {
	for _, n := range t.Nodes {
		if n.Egress {
			return true
		}
	}
	return false
}

func (l Limits) validate(context string) error {
	if _, err := l.NanoCPUs(); err != nil {
		return fmt.Errorf("%s: %w", context, err)
	}
	if _, err := l.MemoryBytes(); err != nil {
		return fmt.Errorf("%s: %w", context, err)
	}
	if l.PIDs < 0 {
		return fmt.Errorf("%s: pids não pode ser negativo", context)
	}
	return nil
}

// NanoCPUs converte o campo cpus para a unidade que o Docker espera.
// Zero significa sem limite.
func (l Limits) NanoCPUs() (int64, error) {
	if l.CPUs == "" {
		return 0, nil
	}
	v, err := strconv.ParseFloat(l.CPUs, 64)
	if err != nil {
		return 0, fmt.Errorf("cpus %q não é um número: %w", l.CPUs, err)
	}
	if v < 0 {
		return 0, fmt.Errorf("cpus %q não pode ser negativo", l.CPUs)
	}
	return int64(v * 1e9), nil
}

// MemoryBytes converte o campo memory (ex. "512m", "1g") para bytes.
// Zero significa sem limite.
func (l Limits) MemoryBytes() (int64, error) {
	s := strings.TrimSpace(strings.ToLower(l.Memory))
	if s == "" {
		return 0, nil
	}

	mult := int64(1)
	switch {
	case strings.HasSuffix(s, "g"), strings.HasSuffix(s, "gb"):
		mult = 1 << 30
	case strings.HasSuffix(s, "m"), strings.HasSuffix(s, "mb"):
		mult = 1 << 20
	case strings.HasSuffix(s, "k"), strings.HasSuffix(s, "kb"):
		mult = 1 << 10
	}
	num := strings.TrimRight(s, "gmkb")

	v, err := strconv.ParseFloat(num, 64)
	if err != nil {
		return 0, fmt.Errorf("memory %q não é um tamanho válido (use 512m, 1g): %w", l.Memory, err)
	}
	if v < 0 {
		return 0, fmt.Errorf("memory %q não pode ser negativo", l.Memory)
	}
	return int64(v * float64(mult)), nil
}
