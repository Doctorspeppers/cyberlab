package lab

import (
	"crypto/rand"
	"fmt"
	"strings"
)

// egressNetworkName é o nome reservado da rede de saída, criada por lab para
// os nós com egress: true. Ser por lab — e não compartilhada — é o que impede
// que o lab de um aluno alcance o de outro.
const egressNetworkName = "egress"

// edgeNetworkName é a rede de borda por lab, onde o Traefik entra para
// alcançar os nós com exposição HTTP. Usada a partir da fase 5.
const edgeNetworkName = "edge"

// sharedNetworkInfix ocupa, nas redes compartilhadas, a posição que o slug do
// lab ocupa nas demais. Trocar o slug por uma constante é exatamente o que faz
// dois labs distintos chegarem ao mesmo nome de rede — e portanto à mesma rede.
const sharedNetworkInfix = "shared"

// slugAlphabet evita caracteres ambíguos na leitura em voz alta durante a
// aula: sem 0/o, 1/l/i.
const slugAlphabet = "abcdefghjkmnpqrstuvwxyz23456789"

const slugLength = 6

// NewSlug sorteia o identificador curto de um lab. Ele entra em nomes de
// container, de rede e em subdomínios, então precisa ser um rótulo DNS válido.
func NewSlug() (string, error) {
	buf := make([]byte, slugLength)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("sortear slug do lab: %w", err)
	}
	out := make([]byte, slugLength)
	for i, b := range buf {
		out[i] = slugAlphabet[int(b)%len(slugAlphabet)]
	}
	return string(out), nil
}

// Namer monta os nomes dos objetos Docker de um lab. Todo nome carrega o
// prefixo da instalação e o slug do lab, o que garante que a plataforma nunca
// colida com containers de outros projetos no mesmo host.
type Namer struct {
	Prefix string
	Slug   string
}

// Container devolve o nome do container de um nó.
func (n Namer) Container(node string) string {
	return fmt.Sprintf("%s-%s-%s", n.Prefix, n.Slug, node)
}

// Network devolve o nome de uma rede do lab.
func (n Namer) Network(name string) string {
	return fmt.Sprintf("%s-%s-%s", n.Prefix, n.Slug, name)
}

// SharedNetwork devolve o nome de uma rede compartilhada entre labs.
//
// Não leva o slug: é o mesmo nome para todo mundo, e é por isso que os
// containers de alunos diferentes acabam na mesma rede.
func (n Namer) SharedNetwork(name string) string {
	return fmt.Sprintf("%s-%s-%s", n.Prefix, sharedNetworkInfix, name)
}

// NetworkAlias devolve o apelido DNS de um nó dentro de uma rede.
//
// Em rede por lab o apelido é o nome do nó, e é o que faz `ping banco` resolver
// de dentro do lab. Numa rede compartilhada isso não pode valer: cada aluno tem
// um nó com o mesmo nome, e vinte containers apelidados `pc` fariam o DNS do
// Docker devolver um deles ao acaso. Ali o apelido leva o slug na frente, o que
// o torna único e ainda identifica de quem é a máquina.
func (n Namer) NetworkAlias(node string, shared bool) string {
	if shared {
		return fmt.Sprintf("%s-%s", n.Slug, node)
	}
	return node
}

// EgressNetwork devolve o nome da rede de saída do lab.
func (n Namer) EgressNetwork() string { return n.Network(egressNetworkName) }

// EdgeNetwork devolve o nome da rede de borda do lab.
func (n Namer) EdgeNetwork() string { return n.Network(edgeNetworkName) }

// Sidecar devolve o nome do proxy que publica uma porta de um nó.
func (n Namer) Sidecar(node string, port int) string {
	return fmt.Sprintf("%s-%s-%s-proxy-%d", n.Prefix, n.Slug, node, port)
}

// Hostname devolve o subdomínio de uma exposição HTTP, sem o domínio base.
func (n Namer) Hostname(subdomain string) string {
	return fmt.Sprintf("%s-%s", subdomain, n.Slug)
}

// NodeFromContainer extrai o nome do nó a partir do nome do container,
// desfazendo o que Container monta. Devolve string vazia se o nome não seguir
// a convenção.
func (n Namer) NodeFromContainer(name string) string {
	prefix := fmt.Sprintf("%s-%s-", n.Prefix, n.Slug)
	name = strings.TrimPrefix(name, "/") // a API devolve os nomes com barra
	if !strings.HasPrefix(name, prefix) {
		return ""
	}
	return strings.TrimPrefix(name, prefix)
}
