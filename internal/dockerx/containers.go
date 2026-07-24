package dockerx

import (
	"context"
	"fmt"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/network"
	"github.com/docker/docker/api/types/strslice"
	"github.com/docker/docker/client"
)

// ContainerSpec descreve um container a criar.
type ContainerSpec struct {
	Name    string
	Image   string
	Command []string
	Env     []string
	Labels  map[string]string

	// Hostname que o container enxerga. Deixamos o nome do nó, não o nome
	// completo com prefixo, para o aluno ver `root@kali` no prompt.
	Hostname string

	// PrimaryNetwork é a rede anexada na criação; as demais entram por
	// ConnectNetwork antes do start.
	PrimaryNetwork string
	Aliases        []string

	Capabilities []string
	NanoCPUs     int64 // 1e9 = 1 CPU
	MemoryBytes  int64
	PidsLimit    int64
}

// CreateContainer cria o container e devolve o ID. Não inicia.
func (c *Client) CreateContainer(ctx context.Context, spec ContainerSpec) (string, error) {
	cfg := &container.Config{
		Image:    spec.Image,
		Env:      spec.Env,
		Labels:   spec.Labels,
		Hostname: spec.Hostname,
		// Sem TTY e stdin abertos, uma imagem como a do Kali sem comando
		// longo encerra na hora. Manter ambos deixa o container de pé
		// esperando o exec do aluno.
		Tty:       true,
		OpenStdin: true,
	}
	if len(spec.Command) > 0 {
		cfg.Cmd = strslice.StrSlice(spec.Command)
	}

	host := &container.HostConfig{
		// Impede que um processo dentro do container ganhe privilégios via
		// binários setuid — barato e fecha uma via inteira de escalada.
		SecurityOpt: []string{"no-new-privileges:true"},
		Resources: container.Resources{
			NanoCPUs: spec.NanoCPUs,
			Memory:   spec.MemoryBytes,
		},
	}
	if len(spec.Capabilities) > 0 {
		host.CapAdd = strslice.StrSlice(spec.Capabilities)
	}
	if spec.PidsLimit > 0 {
		host.PidsLimit = &spec.PidsLimit
	}

	var netCfg *network.NetworkingConfig
	if spec.PrimaryNetwork != "" {
		endpoint := &network.EndpointSettings{}
		if len(spec.Aliases) > 0 {
			endpoint.Aliases = spec.Aliases
		}
		netCfg = &network.NetworkingConfig{
			EndpointsConfig: map[string]*network.EndpointSettings{
				spec.PrimaryNetwork: endpoint,
			},
		}
	}

	res, err := c.API.ContainerCreate(ctx, cfg, host, netCfg, nil, spec.Name)
	if err != nil {
		return "", fmt.Errorf("criar container %s: %w", spec.Name, err)
	}
	return res.ID, nil
}

// StartContainer inicia um container já criado.
func (c *Client) StartContainer(ctx context.Context, id string) error {
	if err := c.API.ContainerStart(ctx, id, container.StartOptions{}); err != nil {
		return fmt.Errorf("iniciar container %s: %w", id, err)
	}
	return nil
}

// RemoveContainer remove um container à força, junto com seus volumes
// anônimos. Ausência não é erro.
func (c *Client) RemoveContainer(ctx context.Context, id string) error {
	err := c.API.ContainerRemove(ctx, id, container.RemoveOptions{
		Force:         true,
		RemoveVolumes: true,
	})
	if err == nil || client.IsErrNotFound(err) {
		return nil
	}
	return fmt.Errorf("remover container %s: %w", id, err)
}

// ListLabContainers devolve os containers de um lab, inclusive os parados.
func (c *Client) ListLabContainers(ctx context.Context, labID string) ([]container.Summary, error) {
	cs, err := c.API.ContainerList(ctx, container.ListOptions{
		All:     true,
		Filters: LabFilter(labID),
	})
	if err != nil {
		return nil, fmt.Errorf("listar containers do lab %s: %w", labID, err)
	}
	return cs, nil
}

// ListManagedContainers devolve todos os containers da plataforma. É a base da
// reconciliação após um restart do cyberlabd.
func (c *Client) ListManagedContainers(ctx context.Context) ([]container.Summary, error) {
	cs, err := c.API.ContainerList(ctx, container.ListOptions{
		All:     true,
		Filters: ManagedFilter(),
	})
	if err != nil {
		return nil, fmt.Errorf("listar containers gerenciados: %w", err)
	}
	return cs, nil
}

// InspectContainer devolve o estado completo de um container.
func (c *Client) InspectContainer(ctx context.Context, id string) (container.InspectResponse, error) {
	info, err := c.API.ContainerInspect(ctx, id)
	if err != nil {
		return container.InspectResponse{}, fmt.Errorf("inspecionar container %s: %w", id, err)
	}
	return info, nil
}
