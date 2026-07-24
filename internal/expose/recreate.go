package expose

import (
	"context"
	"fmt"
	"strings"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/network"
	"github.com/docker/go-connections/nat"

	"github.com/Doctorspeppers/cyberlab/internal/dockerx"
	"github.com/Doctorspeppers/cyberlab/internal/store"
)

// createNative publica uma porta recriando o container com o binding real.
//
// Entrega o comportamento de rede autêntico — o alvo vê o IP de origem
// verdadeiro, ao contrário do proxy —, ao custo de perder estado em memória e
// processos rodando. É a escolha certa quando o exercício é sobre a própria
// rede.
func (m *Manager) createNative(ctx context.Context, req Request, targetID string) (*Result, error) {
	hostPort, err := m.allocatePort(ctx)
	if err != nil {
		return nil, err
	}

	// O binding só funciona se o container estiver numa rede não-internal: o
	// Docker não tem por onde entregar o tráfego de fora, senão.
	//
	// Este é o custo honesto do modo native, e vale dizer em aula: publicar
	// uma porta nativamente abre uma perna de saída no host que o template
	// não previa. O modo sidecar evita isso porque só o proxy fica exposto.
	edgeID, err := m.ensureEdge(ctx, req.LabID, req.Slug)
	if err != nil {
		return nil, err
	}
	m.attachToEdge(ctx, edgeID, targetID, req.Node)

	portKey := nat.Port(fmt.Sprintf("%d/tcp", req.Port))
	binding := []nat.PortBinding{{HostIP: "0.0.0.0", HostPort: fmt.Sprint(hostPort)}}

	newID, err := m.recreate(ctx, targetID, func(cfg *container.Config, host *container.HostConfig) {
		if cfg.ExposedPorts == nil {
			cfg.ExposedPorts = nat.PortSet{}
		}
		cfg.ExposedPorts[portKey] = struct{}{}

		if host.PortBindings == nil {
			host.PortBindings = nat.PortMap{}
		}
		host.PortBindings[portKey] = binding
	})
	if err != nil {
		return nil, err
	}

	e := store.Exposure{
		LabID:     req.LabID,
		Slug:      req.Slug,
		Node:      req.Node,
		Port:      req.Port,
		Mode:      store.ExposeNative,
		HostPort:  hostPort,
		CreatedBy: req.UserID,
	}
	id, err := m.Store.CreateExposure(ctx, e)
	if err != nil {
		return nil, err
	}
	e.ID = id

	m.Log.Info("exposição nativa criada (container recriado)",
		"lab", req.Slug, "node", req.Node, "porta", req.Port, "host_port", hostPort, "container", newID[:12])

	return &Result{Exposure: e, Address: m.addressOf(e)}, nil
}

// recreateWithout recria o container sem uma porta que estava publicada.
func (m *Manager) recreateWithout(ctx context.Context, e store.Exposure) error {
	targetID, err := m.containerFor(ctx, e.LabID, e.Node)
	if err != nil {
		// O nó já não existe; não há o que desfazer.
		return nil
	}

	portKey := nat.Port(fmt.Sprintf("%d/tcp", e.Port))

	_, err = m.recreate(ctx, targetID, func(cfg *container.Config, host *container.HostConfig) {
		delete(host.PortBindings, portKey)
		delete(cfg.ExposedPorts, portKey)
	})
	return err
}

// recreate remove e recria um container preservando o que importa: nome,
// imagem, comando, ambiente, labels, limites e todas as conexões de rede com
// seus apelidos.
//
// A Engine API não permite alterar PortBindings de um container existente —
// nem parado —, então esta é a única forma de obter um binding nativo novo.
func (m *Manager) recreate(
	ctx context.Context,
	containerID string,
	mutate func(*container.Config, *container.HostConfig),
) (string, error) {
	info, err := m.Docker.InspectContainer(ctx, containerID)
	if err != nil {
		return "", err
	}

	cfg := info.Config
	host := info.HostConfig
	if cfg == nil || host == nil {
		return "", fmt.Errorf("container %s não expôs configuração para recriar", containerID[:12])
	}

	name := strings.TrimPrefix(info.Name, "/")
	node := cfg.Labels[dockerx.LabelNode]

	// As conexões de rede precisam ser reconstruídas: o container novo nasce
	// só na primeira rede, e o resto entra por connect.
	type attachment struct {
		id      string
		aliases []string
	}
	var attachments []attachment
	if info.NetworkSettings != nil {
		for _, ep := range info.NetworkSettings.Networks {
			// O Docker acrescenta o ID curto do container como apelido;
			// reaproveitá-lo apontaria para um container que deixou de
			// existir.
			aliases := make([]string, 0, len(ep.Aliases))
			for _, a := range ep.Aliases {
				if a != "" && !strings.HasPrefix(containerID, a) {
					aliases = append(aliases, a)
				}
			}
			if len(aliases) == 0 && node != "" {
				aliases = []string{node}
			}
			attachments = append(attachments, attachment{id: ep.NetworkID, aliases: aliases})
		}
	}
	if len(attachments) == 0 {
		return "", fmt.Errorf("container %s não está em nenhuma rede", name)
	}

	mutate(cfg, host)

	if err := m.Docker.RemoveContainer(ctx, containerID); err != nil {
		return "", err
	}

	first := attachments[0]
	netCfg := &network.NetworkingConfig{
		EndpointsConfig: map[string]*network.EndpointSettings{
			first.id: {Aliases: first.aliases},
		},
	}

	created, err := m.Docker.API.ContainerCreate(ctx, cfg, host, netCfg, nil, name)
	if err != nil {
		return "", fmt.Errorf("recriar container %s: %w", name, err)
	}

	for _, a := range attachments[1:] {
		if err := m.Docker.ConnectNetwork(ctx, a.id, created.ID, a.aliases...); err != nil {
			return "", err
		}
	}

	if err := m.Docker.StartContainer(ctx, created.ID); err != nil {
		return "", err
	}

	return created.ID, nil
}
