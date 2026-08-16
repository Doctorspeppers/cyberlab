package dockerx

import (
	"context"
	"fmt"

	"github.com/docker/docker/api/types/filters"
	"github.com/docker/docker/api/types/network"
	"github.com/docker/docker/client"
)

// NetworkSpec descreve uma rede a criar.
type NetworkSpec struct {
	Name   string
	Subnet string // CIDR; vazio deixa o Docker escolher
	// Internal corta a saída para a internet e para a LAN do host. É o
	// mecanismo de isolamento dos labs.
	Internal bool
	Labels   map[string]string
}

// CreateNetwork cria uma rede bridge. Devolve o ID.
func (c *Client) CreateNetwork(ctx context.Context, spec NetworkSpec) (string, error) {
	opts := network.CreateOptions{
		Driver:   "bridge",
		Internal: spec.Internal,
		// Attachable permite conectar containers criados fora do escopo da
		// rede — necessário para o Traefik entrar na rede de borda do lab.
		Attachable: true,
		Labels:     spec.Labels,
	}

	if spec.Subnet != "" {
		opts.IPAM = &network.IPAM{
			Driver: "default",
			Config: []network.IPAMConfig{{Subnet: spec.Subnet}},
		}
	}

	res, err := c.API.NetworkCreate(ctx, spec.Name, opts)
	if err != nil {
		return "", fmt.Errorf("criar rede %s: %w", spec.Name, err)
	}
	return res.ID, nil
}

// RemoveNetwork remove uma rede. Ausência não é erro: a operação é idempotente
// para que a destruição de um lab possa ser repetida com segurança.
func (c *Client) RemoveNetwork(ctx context.Context, id string) error {
	err := c.API.NetworkRemove(ctx, id)
	if err == nil || client.IsErrNotFound(err) {
		return nil
	}
	return fmt.Errorf("remover rede %s: %w", id, err)
}

// ConnectNetwork liga um container a uma rede, opcionalmente com apelidos de
// DNS. Os apelidos são o que faz `ping db` funcionar de dentro do lab, já que
// o nome real do container carrega o prefixo e o slug.
func (c *Client) ConnectNetwork(ctx context.Context, networkID, containerID string, aliases ...string) error {
	cfg := &network.EndpointSettings{}
	if len(aliases) > 0 {
		cfg.Aliases = aliases
	}
	if err := c.API.NetworkConnect(ctx, networkID, containerID, cfg); err != nil {
		return fmt.Errorf("conectar container %s à rede %s: %w", containerID, networkID, err)
	}
	return nil
}

// DisconnectNetwork desliga um container de uma rede.
func (c *Client) DisconnectNetwork(ctx context.Context, networkID, containerID string) error {
	err := c.API.NetworkDisconnect(ctx, networkID, containerID, true)
	if err == nil || client.IsErrNotFound(err) {
		return nil
	}
	return fmt.Errorf("desconectar container %s da rede %s: %w", containerID, networkID, err)
}

// FindNetworkByName devolve o ID de uma rede pelo nome exato, ou string vazia
// se ela não existir. Ausência não é erro: quem chama normalmente quer criar a
// rede caso falte, e distinguir "não existe" de "falhou" no valor de retorno
// evita ter que interpretar mensagem de erro.
//
// O filtro `name` do Docker casa por substring, então o resultado ainda precisa
// ser conferido nome a nome — sem isso, procurar por `cl-shared-sala` também
// acharia `cl-shared-sala-2`.
func (c *Client) FindNetworkByName(ctx context.Context, name string) (string, error) {
	nets, err := c.API.NetworkList(ctx, network.ListOptions{
		Filters: filters.NewArgs(filters.Arg("name", name)),
	})
	if err != nil {
		return "", fmt.Errorf("procurar rede %s: %w", name, err)
	}
	for _, n := range nets {
		if n.Name == name {
			return n.ID, nil
		}
	}
	return "", nil
}

// ListLabNetworks devolve as redes de um lab.
func (c *Client) ListLabNetworks(ctx context.Context, labID string) ([]network.Summary, error) {
	nets, err := c.API.NetworkList(ctx, network.ListOptions{Filters: LabFilter(labID)})
	if err != nil {
		return nil, fmt.Errorf("listar redes do lab %s: %w", labID, err)
	}
	return nets, nil
}

// ListManagedNetworks devolve toda rede que carrega o rótulo do CyberLab, de
// qualquer lab — ao contrário de ListLabNetworks, não filtra por um labID
// específico. Usada pela varredura de redes órfãs do reaper, que precisa
// examinar o rótulo de cada rede individualmente (não um labID já conhecido)
// pra decidir se ainda tem lab vivo por trás dela.
func (c *Client) ListManagedNetworks(ctx context.Context) ([]network.Summary, error) {
	nets, err := c.API.NetworkList(ctx, network.ListOptions{Filters: ManagedFilter()})
	if err != nil {
		return nil, fmt.Errorf("listar redes gerenciadas: %w", err)
	}
	return nets, nil
}

// InspectNetwork devolve os detalhes de uma rede, incluindo os containers
// conectados — é a fonte da topologia mostrada no painel.
func (c *Client) InspectNetwork(ctx context.Context, id string) (network.Inspect, error) {
	n, err := c.API.NetworkInspect(ctx, id, network.InspectOptions{})
	if err != nil {
		return network.Inspect{}, fmt.Errorf("inspecionar rede %s: %w", id, err)
	}
	return n, nil
}
