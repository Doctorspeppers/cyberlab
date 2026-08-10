// Package dockerx embrulha o SDK do Docker com o que o CyberLab precisa.
//
// Todo objeto criado pela plataforma carrega as labels definidas aqui: são
// elas, e não o banco, a fonte da verdade sobre o que existe. Isso permite ao
// cyberlabd reconstruir o estado inteiro após um restart, e torna a limpeza de
// emergência um comando só.
package dockerx

import (
	"context"
	"fmt"

	"github.com/docker/docker/api/types/filters"
	"github.com/docker/docker/client"
)

// Labels aplicadas a containers e redes gerenciados.
const (
	LabelManaged  = "cyberlab.managed"  // sempre "true"
	LabelLabID    = "cyberlab.lab.id"   // uuid do lab
	LabelLabSlug  = "cyberlab.lab.slug" // slug curto, usado em nomes e subdomínios
	LabelOwnerID  = "cyberlab.owner.id" // uuid do dono
	LabelTemplate = "cyberlab.template" // template de origem
	LabelNode     = "cyberlab.node"     // nome do nó dentro do lab
	LabelRole     = "cyberlab.role"     // node | sidecar | egress
)

// Papéis possíveis em LabelRole.
const (
	RoleNode    = "node"
	RoleSidecar = "sidecar"
	RoleEgress  = "egress"
	// RoleShared marca a rede compartilhada entre labs. Objetos com este papel
	// deliberadamente não carregam LabelLabID: é o que os mantém fora do
	// alcance de ListLabNetworks e, por consequência, da destruição de um lab.
	RoleShared = "shared"
)

// Client é o acesso ao daemon Docker.
type Client struct {
	API *client.Client

	// RegistryAuth, se preenchido, autentica os pulls contra o registry
	// privado. Já vem pronto para o cabeçalho X-Registry-Auth — veja
	// EncodeRegistryAuth. Vazio funciona normalmente para imagens públicas.
	RegistryAuth string

	// RegistryHost é o domínio do registry privado (ex.
	// registry.labs.exemplo.com). Só imagens cujo nome comece com este
	// prefixo recebem RegistryAuth — sem essa checagem, toda imagem pública
	// levaria a credencial junto, e registries como o Docker Hub recusam o
	// pull ao ver Basic Auth que não reconhecem, em vez de ignorar.
	RegistryHost string
}

// New conecta ao daemon. host vazio usa a descoberta padrão do SDK: a variável
// DOCKER_HOST e, na falta dela, o socket unix local.
func New(ctx context.Context, host string) (*Client, error) {
	opts := []client.Opt{
		client.FromEnv,
		// Negocia a versão da API com o daemon em vez de fixar uma, para o
		// binário não quebrar contra hosts com Docker mais antigo.
		client.WithAPIVersionNegotiation(),
	}
	if host != "" {
		opts = append(opts, client.WithHost(host))
	}

	api, err := client.NewClientWithOpts(opts...)
	if err != nil {
		return nil, fmt.Errorf("criar cliente Docker: %w", err)
	}

	c := &Client{API: api}
	if err := c.Health(ctx); err != nil {
		api.Close()
		return nil, err
	}
	return c, nil
}

// Close libera a conexão.
func (c *Client) Close() error { return c.API.Close() }

// Health confirma que o daemon responde. Usado pelo /healthz.
func (c *Client) Health(ctx context.Context) error {
	if _, err := c.API.Ping(ctx); err != nil {
		return fmt.Errorf("daemon Docker não responde (o socket está montado e acessível?): %w", err)
	}
	return nil
}

// ServerVersion devolve a versão do daemon, para o /healthz reportar.
func (c *Client) ServerVersion(ctx context.Context) (string, error) {
	v, err := c.API.ServerVersion(ctx)
	if err != nil {
		return "", fmt.Errorf("consultar versão do daemon: %w", err)
	}
	return v.Version, nil
}

// ManagedFilter devolve o filtro que seleciona apenas objetos do CyberLab.
// Usar sempre este filtro é o que impede a plataforma de tocar em containers
// de outros projetos que rodem no mesmo host.
func ManagedFilter(extra ...filters.KeyValuePair) filters.Args {
	f := filters.NewArgs(filters.Arg("label", LabelManaged+"=true"))
	for _, kv := range extra {
		f.Add(kv.Key, kv.Value)
	}
	return f
}

// LabFilter seleciona os objetos de um lab específico.
func LabFilter(labID string) filters.Args {
	return ManagedFilter(filters.Arg("label", LabelLabID+"="+labID))
}

// BaseLabels monta o conjunto de labels comum a todo objeto de um lab.
func BaseLabels(labID, slug, ownerID, template, role string) map[string]string {
	return map[string]string{
		LabelManaged:  "true",
		LabelLabID:    labID,
		LabelLabSlug:  slug,
		LabelOwnerID:  ownerID,
		LabelTemplate: template,
		LabelRole:     role,
	}
}
