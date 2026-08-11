// Package capture inicia e gerencia sidecars efêmeros de captura de tráfego
// (fase 7).
//
// Cada captura compartilha o namespace de rede do nó-alvo
// (NetworkMode: container:<id>) — é a única forma de enxergar o tráfego real
// de um container numa rede bridge do Docker, que se comporta como switch e
// não espelha pacotes unicast pra containers vizinhos. CAP_NET_RAW/NET_ADMIN
// ficam só neste container efêmero, nunca no cyberlabd.
//
// O pcap não é guardado em volume: fica no filesystem do próprio container de
// captura, parado (não removido) depois que a captura termina. Ele só é
// limpo quando o lab é destruído, na mesma varredura por label de sempre.
package capture

import (
	"context"
	"fmt"
	"io"
	"log/slog"

	"github.com/docker/docker/api/types/container"
	"github.com/google/uuid"

	"github.com/Doctorspeppers/cyberlab/internal/dockerx"
	"github.com/Doctorspeppers/cyberlab/internal/store"
)

// defaultTCPDumpImage é o nome local, sem prefixo de registry — usado quando
// nenhum registry está configurado (a imagem então precisa já existir no
// host, buildada à mão).
const defaultTCPDumpImage = "cyberlab/tcpdump:1"

// capturePath é onde o pcap é gravado dentro do container de captura.
const capturePath = "/capture/output.pcap"

// maxDurationSeconds é o teto de uma captura — trava sozinha mesmo que
// ninguém clique em "parar". Se precisar de mais, é só iniciar outra.
const maxDurationSeconds = 600

// Manager cria, para e serve o download das capturas.
type Manager struct {
	Docker *dockerx.Client
	Store  *store.Store
	Prefix string
	Log    *slog.Logger

	// TCPDumpImage é a referência completa da imagem do sidecar de captura.
	// Vazio usa defaultTCPDumpImage — funciona só no host que a buildou à
	// mão. Com um registry configurado, deve apontar pra lá
	// (CYBERLAB_REGISTRY_DOMAIN + "/cyberlab/tcpdump:1"), senão um host novo
	// nunca consegue puxá-la, do mesmo jeito que as imagens de lab.
	TCPDumpImage string
}

func (m *Manager) tcpdumpImage() string {
	if m.TCPDumpImage != "" {
		return m.TCPDumpImage
	}
	return defaultTCPDumpImage
}

// Request descreve uma captura a iniciar.
type Request struct {
	LabID  string
	Slug   string
	Node   string
	UserID string
}

// Create inicia uma captura no nó indicado.
func (m *Manager) Create(ctx context.Context, req Request) (*store.Capture, error) {
	targetID, err := m.containerFor(ctx, req.LabID, req.Node)
	if err != nil {
		return nil, err
	}

	image := m.tcpdumpImage()
	if err := m.Docker.EnsureImage(ctx, image, nil); err != nil {
		return nil, err
	}

	// O ID nasce aqui, não no INSERT: o nome do container precisa ser único
	// por captura, não só por nó — sem isso, uma segunda captura no mesmo nó
	// bateria de frente com o container (parado, guardando o pcap) da
	// primeira.
	id := uuid.NewString()
	name := fmt.Sprintf("%s-%s-%s-capture-%s", m.Prefix, req.Slug, req.Node, id[:8])

	labels := dockerx.BaseLabels(req.LabID, req.Slug, "", "", dockerx.RoleSidecar)
	labels[dockerx.LabelNode] = "" // não é nó do lab; fica fora da topologia

	cfg := &container.Config{
		Image:  image,
		Labels: labels,
		Cmd: []string{"sh", "-c",
			// -y LINUX_SLL força o formato de captura "cooked" v1 em vez do
			// v2 (padrão do libpcap novo pro dispositivo "any"): o parser de
			// fluxos (gopacket) só decodifica o v1.
			fmt.Sprintf("timeout %d tcpdump -i any -y LINUX_SLL -w %s", maxDurationSeconds, capturePath)},
	}
	host := &container.HostConfig{
		SecurityOpt: []string{"no-new-privileges:true"},
		CapAdd:      []string{"NET_RAW", "NET_ADMIN"},
		// Compartilha o namespace de rede do alvo em vez de entrar como mais
		// um membro da rede — só assim o tráfego real dele fica visível.
		NetworkMode: container.NetworkMode("container:" + targetID),
	}

	created, err := m.Docker.API.ContainerCreate(ctx, cfg, host, nil, nil, name)
	if err != nil {
		return nil, fmt.Errorf("criar captura no nó %s: %w", req.Node, err)
	}

	if err := m.Docker.StartContainer(ctx, created.ID); err != nil {
		if rErr := m.Docker.RemoveContainer(ctx, created.ID); rErr != nil {
			m.Log.Error("remover captura que não iniciou", "error", rErr)
		}
		return nil, err
	}

	c, err := m.Store.CreateCapture(ctx, store.Capture{
		ID: id, LabID: req.LabID, Node: req.Node, ContainerID: created.ID, CreatedBy: req.UserID,
	})
	if err != nil {
		if rErr := m.Docker.RemoveContainer(ctx, created.ID); rErr != nil {
			m.Log.Error("remover captura após falha de registro", "error", rErr)
		}
		return nil, err
	}

	m.Log.Info("captura iniciada", "lab", req.Slug, "node", req.Node, "por", req.UserID)
	return &c, nil
}

// Stop para a captura. O container não é removido — vira a fonte do pcap
// até o lab ser destruído.
func (m *Manager) Stop(ctx context.Context, id string) error {
	c, err := m.Store.GetCapture(ctx, id)
	if err != nil {
		return err
	}
	if err := m.Docker.StopContainer(ctx, c.ContainerID); err != nil {
		return err
	}
	return m.Store.StopCapture(ctx, id)
}

// Download devolve o conteúdo do pcap, direto do filesystem do container —
// funciona parado ou ainda rodando.
func (m *Manager) Download(ctx context.Context, id string) (io.ReadCloser, error) {
	c, err := m.Store.GetCapture(ctx, id)
	if err != nil {
		return nil, err
	}
	return m.Docker.CopyFromContainer(ctx, c.ContainerID, capturePath)
}

// List devolve as capturas de um lab.
func (m *Manager) List(ctx context.Context, labID string) ([]store.Capture, error) {
	return m.Store.ListCaptures(ctx, labID)
}

// containerFor resolve o container de um nó dentro do lab.
func (m *Manager) containerFor(ctx context.Context, labID, node string) (string, error) {
	containers, err := m.Docker.ListLabContainers(ctx, labID)
	if err != nil {
		return "", err
	}
	for _, c := range containers {
		if c.Labels[dockerx.LabelNode] == node {
			return c.ID, nil
		}
	}
	return "", fmt.Errorf("nó %q não existe neste lab", node)
}
