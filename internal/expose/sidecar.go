package expose

import (
	"context"
	"fmt"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/network"
	"github.com/docker/docker/api/types/strslice"
	"github.com/docker/go-connections/nat"

	"github.com/Doctorspeppers/cyberlab/internal/dockerx"
	"github.com/Doctorspeppers/cyberlab/internal/store"
)

// socatImage é a imagem do proxy. Pequena e com um único propósito.
const socatImage = "alpine/socat:latest"

// createSidecar publica uma porta TCP subindo um proxy na mesma rede do alvo.
//
// É o modo padrão para portas não-HTTP porque é instantâneo e não derruba o
// container alvo — a Engine API não permite alterar PortBindings de um
// container em execução, então a alternativa seria recriá-lo.
//
// Ressalva a comunicar em aula: o alvo vê o tráfego com o IP do proxy, então
// exercício de análise de origem pede o modo native.
func (m *Manager) createSidecar(ctx context.Context, req Request, targetID string) (*Result, error) {
	hostPort, err := m.allocatePort(ctx)
	if err != nil {
		return nil, err
	}

	// O proxy precisa de duas pernas: a rede de borda, não-internal, sem a
	// qual o Docker não consegue publicar a porta no host; e a rede do alvo,
	// para alcançá-lo pelo apelido de DNS.
	//
	// Só o proxy ganha a perna de fora. O alvo continua exatamente onde
	// estava, com o isolamento que o template declarou — é o que diferencia
	// este modo do native.
	edgeID, err := m.ensureEdge(ctx, req.LabID, req.Slug)
	if err != nil {
		return nil, err
	}

	targetNet, err := m.firstNetworkOf(ctx, targetID)
	if err != nil {
		return nil, err
	}

	namer := m.Namer(req.Slug)
	name := namer.Sidecar(req.Node, req.Port)

	labels := dockerx.BaseLabels(req.LabID, req.Slug, "", "", dockerx.RoleSidecar)
	labels[dockerx.LabelNode] = "" // sidecar não é nó do lab; fica fora da topologia
	labels["cyberlab.sidecar.for"] = req.Node
	labels["cyberlab.sidecar.port"] = fmt.Sprint(req.Port)

	portKey := nat.Port(fmt.Sprintf("%d/tcp", req.Port))

	cfg := &container.Config{
		Image:  socatImage,
		Labels: labels,
		// fork mantém o proxy aceitando novas conexões em vez de encerrar na
		// primeira; reuseaddr evita ficar preso em TIME_WAIT ao recriar.
		Cmd: strslice.StrSlice{
			fmt.Sprintf("TCP-LISTEN:%d,fork,reuseaddr", req.Port),
			fmt.Sprintf("TCP:%s:%d", req.Node, req.Port),
		},
		ExposedPorts: nat.PortSet{portKey: struct{}{}},
	}

	host := &container.HostConfig{
		SecurityOpt: []string{"no-new-privileges:true"},
		PortBindings: nat.PortMap{
			portKey: []nat.PortBinding{{HostIP: "0.0.0.0", HostPort: fmt.Sprint(hostPort)}},
		},
		RestartPolicy: container.RestartPolicy{Name: container.RestartPolicyUnlessStopped},
	}

	netCfg := &network.NetworkingConfig{
		EndpointsConfig: map[string]*network.EndpointSettings{edgeID: {}},
	}

	if err := m.Docker.EnsureImage(ctx, socatImage, nil); err != nil {
		return nil, err
	}

	created, err := m.Docker.API.ContainerCreate(ctx, cfg, host, netCfg, nil, name)
	if err != nil {
		return nil, fmt.Errorf("criar proxy para %s:%d: %w", req.Node, req.Port, err)
	}

	// A segunda perna precisa entrar antes do start: o socat resolve o nome
	// do alvo assim que sobe.
	if err := m.Docker.ConnectNetwork(ctx, targetNet, created.ID); err != nil {
		if rErr := m.Docker.RemoveContainer(ctx, created.ID); rErr != nil {
			m.Log.Error("remover proxy após falha de rede", "error", rErr)
		}
		return nil, err
	}

	if err := m.Docker.StartContainer(ctx, created.ID); err != nil {
		// Proxy criado mas não iniciado só ocupa espaço e o nome.
		if rErr := m.Docker.RemoveContainer(ctx, created.ID); rErr != nil {
			m.Log.Error("remover proxy que não iniciou", "error", rErr)
		}
		return nil, err
	}

	e := store.Exposure{
		LabID:     req.LabID,
		Slug:      req.Slug,
		Node:      req.Node,
		Port:      req.Port,
		Mode:      store.ExposeSidecar,
		HostPort:  hostPort,
		ProxyID:   created.ID,
		CreatedBy: req.UserID,
	}
	id, err := m.Store.CreateExposure(ctx, e)
	if err != nil {
		if rErr := m.Docker.RemoveContainer(ctx, created.ID); rErr != nil {
			m.Log.Error("remover proxy após falha de registro", "error", rErr)
		}
		return nil, err
	}
	e.ID = id

	m.Log.Info("exposição por proxy criada",
		"lab", req.Slug, "node", req.Node, "porta", req.Port, "host_port", hostPort)

	return &Result{Exposure: e, Address: m.addressOf(e)}, nil
}

// firstNetworkOf devolve o ID da primeira rede a que o container pertence.
func (m *Manager) firstNetworkOf(ctx context.Context, containerID string) (string, error) {
	info, err := m.Docker.InspectContainer(ctx, containerID)
	if err != nil {
		return "", err
	}
	if info.NetworkSettings == nil || len(info.NetworkSettings.Networks) == 0 {
		return "", fmt.Errorf("o container não está em nenhuma rede")
	}
	for _, ep := range info.NetworkSettings.Networks {
		return ep.NetworkID, nil
	}
	return "", fmt.Errorf("o container não está em nenhuma rede")
}
