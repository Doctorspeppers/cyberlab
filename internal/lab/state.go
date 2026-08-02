package lab

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/docker/docker/api/types/network"

	"github.com/Doctorspeppers/cyberlab/internal/dockerx"
)

// Topology é o estado observado de um lab. É montada lendo o Docker, nunca o
// banco: as labels são a fonte da verdade, então o que o painel mostra é
// sempre o que existe de fato.
type Topology struct {
	LabID    string         `json:"lab_id"`
	Slug     string         `json:"slug"`
	Template string         `json:"template"`
	OwnerID  string         `json:"owner_id"`
	Nodes    []NodeState    `json:"nodes"`
	Networks []NetworkState `json:"networks"`
}

// NodeState é um container do lab.
type NodeState struct {
	Name        string        `json:"name"`
	ContainerID string        `json:"container_id"`
	Image       string        `json:"image"`
	State       string        `json:"state"`  // running, exited, created...
	Status      string        `json:"status"` // texto legível vindo do Docker
	Networks    []NodeNetwork `json:"networks"`
}

// NodeNetwork é a participação de um nó numa rede.
type NodeNetwork struct {
	Name string `json:"name"` // nome lógico, sem prefixo nem slug
	IPv4 string `json:"ipv4"`
}

// NetworkState é uma rede do lab.
type NetworkState struct {
	Name string `json:"name"` // nome lógico
	// Description vem do template, ou do texto padrão quando a rede é criada
	// pela própria plataforma.
	Description string `json:"description"`
	ID          string `json:"id"`
	Subnet      string `json:"subnet"`
	Internal    bool   `json:"internal"`
	// Shared marca a rede que é compartilhada com labs de outros alunos. O
	// painel precisa distinguir: é a única rede da topologia onde os vizinhos
	// não são do próprio lab.
	Shared  bool     `json:"shared"`
	Members []string `json:"members"` // nomes dos nós conectados
}

// describeNetwork explica o papel de uma rede.
//
// As redes de egress e de borda não estão no template — a plataforma as cria
// quando um nó pede saída ou quando um serviço é publicado. Sem explicação,
// elas aparecem na topologia como caixas misteriosas justamente no diagrama
// que a aula usa para ensinar segmentação.
func describeNetwork(name string, fromTemplate string, internal, shared bool) string {
	// O aviso de rede compartilhada é acrescentado mesmo quando o template já
	// traz descrição, em vez de substituí-la. Ele não é um detalhe do cenário:
	// é a exceção ao isolamento da plataforma, e quem escreveu o template pode
	// simplesmente ter esquecido de mencionar.
	const avisoCompartilhada = "Esta rede é COMPARTILHADA com os labs dos outros alunos: " +
		"o que está aqui alcança as máquinas da turma inteira, e elas alcançam você. " +
		"É a única rede da plataforma sem isolamento por aluno."

	if fromTemplate != "" {
		if shared {
			return fromTemplate + " — " + avisoCompartilhada
		}
		return fromTemplate
	}
	if shared {
		return avisoCompartilhada
	}

	switch name {
	case egressNetworkName:
		// O texto é neutro de propósito: a mesma rede serve o atacante que
		// baixa ferramenta e o aluno que roda `npm install`. Dizer "atacante"
		// aqui confundiria quem está num cenário de desenvolvimento.
		return "Saída para a internet. Criada pela plataforma para os nós que " +
			"declaram precisar dela — é por aqui que o container baixa " +
			"ferramentas e dependências."
	case edgeNetworkName:
		return "Rede de borda. Criada quando um serviço é publicado: é por ela " +
			"que o tráfego de fora chega ao container, já que o Docker não " +
			"publica porta de rede isolada."
	}

	if internal {
		return "Rede isolada: alcança apenas quem está nela. Sem saída para a " +
			"internet nem para a rede do servidor."
	}
	return "Rede com saída para a internet."
}

// Inspect monta a topologia atual de um lab.
func (p *Provisioner) Inspect(ctx context.Context, labID string) (*Topology, error) {
	containers, err := p.Docker.ListLabContainers(ctx, labID)
	if err != nil {
		return nil, err
	}
	if len(containers) == 0 {
		return nil, fmt.Errorf("lab %s não tem containers: já foi destruído?", labID)
	}

	// Listas nascem vazias, nunca nil: o Go serializa slice nil como null, e
	// um cliente que confia no contrato "isto é uma lista" quebra ao iterar.
	top := &Topology{
		LabID:    labID,
		Nodes:    []NodeState{},
		Networks: []NetworkState{},
	}

	// Os metadados do lab vêm das labels de qualquer container — todos
	// carregam os mesmos valores.
	first := containers[0].Labels
	top.Slug = first[dockerx.LabelLabSlug]
	top.Template = first[dockerx.LabelTemplate]
	top.OwnerID = first[dockerx.LabelOwnerID]

	namer := Namer{Prefix: p.Prefix, Slug: top.Slug}
	// Do ID da rede para o nome lógico, para traduzir o que o container
	// reporta.
	netNameByID := map[string]string{}

	// As descrições vêm do template de origem, quando ele ainda existe no
	// catálogo. Um lab de um template removido continua funcionando; só perde
	// o texto explicativo.
	descriptions := map[string]string{}
	sharedNets := map[string]bool{}
	if p.Catalog != nil {
		if t, err := p.Catalog.Get(top.Template); err == nil {
			for _, n := range t.Networks {
				descriptions[n.Name] = n.Description
				sharedNets[n.Name] = n.Shared
			}
		}
	}

	networks, err := p.Docker.ListLabNetworks(ctx, labID)
	if err != nil {
		return nil, err
	}

	// As redes compartilhadas não têm label de lab — é justamente o que as
	// protege da destruição — e por isso não vêm em ListLabNetworks. Sem
	// buscá-las à parte, a rede onde a turma inteira conversa some da
	// topologia, e o nó apareceria conectado a nada.
	for name, isShared := range sharedNets {
		if !isShared {
			continue
		}
		id, err := p.Docker.FindNetworkByName(ctx, namer.SharedNetwork(name))
		if err != nil {
			return nil, err
		}
		if id != "" {
			networks = append(networks, network.Summary{ID: id, Name: namer.SharedNetwork(name)})
		}
	}

	for _, n := range networks {
		logical := logicalNetworkName(n.Name, namer)
		netNameByID[n.ID] = logical

		detail, err := p.Docker.InspectNetwork(ctx, n.ID)
		if err != nil {
			return nil, err
		}

		isShared := sharedNets[logical]
		state := NetworkState{
			Name:        logical,
			Description: describeNetwork(logical, descriptions[logical], detail.Internal, isShared),
			ID:          n.ID,
			Internal:    detail.Internal,
			Shared:      isShared,
			Members:     []string{},
		}
		if len(detail.IPAM.Config) > 0 {
			state.Subnet = detail.IPAM.Config[0].Subnet
		}
		for _, member := range detail.Containers {
			if node := namer.NodeFromContainer(member.Name); node != "" {
				state.Members = append(state.Members, node)
				continue
			}
			// Numa rede compartilhada os vizinhos são de outros labs, então
			// NodeFromContainer não os reconhece. Mostrá-los é o ponto do
			// cenário — descobrir quem mais está na sala —, e o nome com slug
			// é o mesmo apelido que responde no DNS.
			if isShared {
				if peer := peerFromContainer(member.Name, namer); peer != "" {
					state.Members = append(state.Members, peer)
				}
			}
		}
		sort.Strings(state.Members)
		top.Networks = append(top.Networks, state)
	}
	sort.Slice(top.Networks, func(i, j int) bool { return top.Networks[i].Name < top.Networks[j].Name })

	for _, c := range containers {
		node := c.Labels[dockerx.LabelNode]
		if node == "" {
			continue // sidecars e outros papéis não são nós do lab
		}

		ns := NodeState{
			Name:        node,
			ContainerID: c.ID,
			Image:       c.Image,
			State:       c.State,
			Status:      c.Status,
			Networks:    []NodeNetwork{},
		}
		if c.NetworkSettings != nil {
			for _, ep := range c.NetworkSettings.Networks {
				logical, ok := netNameByID[ep.NetworkID]
				if !ok {
					continue // rede fora do lab (ex. a de borda do Traefik)
				}
				ns.Networks = append(ns.Networks, NodeNetwork{Name: logical, IPv4: ep.IPAddress})
			}
		}
		sort.Slice(ns.Networks, func(i, j int) bool { return ns.Networks[i].Name < ns.Networks[j].Name })
		top.Nodes = append(top.Nodes, ns)
	}
	sort.Slice(top.Nodes, func(i, j int) bool { return top.Nodes[i].Name < top.Nodes[j].Name })

	return top, nil
}

// Summary é a visão resumida de um lab, para listagens.
type Summary struct {
	LabID    string `json:"lab_id"`
	Slug     string `json:"slug"`
	Template string `json:"template"`
	OwnerID  string `json:"owner_id"`
	Nodes    int    `json:"nodes"`
	Running  int    `json:"running"`
}

// ListLabs enumera os labs existentes no Docker, agrupando os containers pelo
// ID do lab. Não consulta o banco — é assim que o cyberlabd reconstrói o
// estado depois de um restart.
func (p *Provisioner) ListLabs(ctx context.Context) ([]Summary, error) {
	containers, err := p.Docker.ListManagedContainers(ctx)
	if err != nil {
		return nil, err
	}

	byLab := map[string]*Summary{}
	for _, c := range containers {
		labID := c.Labels[dockerx.LabelLabID]
		if labID == "" || c.Labels[dockerx.LabelNode] == "" {
			continue
		}
		s, ok := byLab[labID]
		if !ok {
			s = &Summary{
				LabID:    labID,
				Slug:     c.Labels[dockerx.LabelLabSlug],
				Template: c.Labels[dockerx.LabelTemplate],
				OwnerID:  c.Labels[dockerx.LabelOwnerID],
			}
			byLab[labID] = s
		}
		s.Nodes++
		if c.State == "running" {
			s.Running++
		}
	}

	out := make([]Summary, 0, len(byLab))
	for _, s := range byLab {
		out = append(out, *s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Slug < out[j].Slug })
	return out, nil
}

// ConnectNode liga um nó a uma rede do lab, ao vivo. É o gesto didático
// central: demonstrar segmentação e pivoting sem recriar nada.
//
// Conectar um nó que já está na rede é sucesso, não erro. O daemon recusa com
// "endpoint with name ... already exists", mas do ponto de vista de quem
// arrastou o nó no painel o estado desejado já é o atual — e receber um erro
// vermelho por isso, no meio da aula, é ruído sem informação.
func (p *Provisioner) ConnectNode(ctx context.Context, labID, node, networkName string) error {
	containerID, networkID, nodeName, err := p.resolve(ctx, labID, node, networkName)
	if err != nil {
		return err
	}

	err = p.Docker.ConnectNetwork(ctx, networkID, containerID, nodeName)
	if err != nil && isAlreadyConnected(err) {
		return nil
	}
	return err
}

// DisconnectNode desliga um nó de uma rede do lab. Também é idempotente:
// desconectar de uma rede em que o nó não está já entrega o estado pedido.
func (p *Provisioner) DisconnectNode(ctx context.Context, labID, node, networkName string) error {
	containerID, networkID, _, err := p.resolve(ctx, labID, node, networkName)
	if err != nil {
		return err
	}

	err = p.Docker.DisconnectNetwork(ctx, networkID, containerID)
	if err != nil && isNotConnected(err) {
		return nil
	}
	return err
}

// O daemon não expõe código para estes dois casos, só a mensagem.
func isAlreadyConnected(err error) bool {
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "already exists in network") ||
		strings.Contains(msg, "endpoint with name")
}

func isNotConnected(err error) bool {
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "is not connected to network") ||
		strings.Contains(msg, "is not connected to the network")
}

// resolve traduz nomes lógicos (nó, rede) para os IDs do Docker, confirmando
// que ambos pertencem ao lab informado. É a checagem que impede uma operação
// de atravessar a fronteira entre labs.
func (p *Provisioner) resolve(ctx context.Context, labID, node, networkName string) (containerID, networkID, nodeName string, err error) {
	containers, err := p.Docker.ListLabContainers(ctx, labID)
	if err != nil {
		return "", "", "", err
	}
	for _, c := range containers {
		if c.Labels[dockerx.LabelNode] == node {
			containerID = c.ID
			nodeName = node
			break
		}
	}
	if containerID == "" {
		return "", "", "", fmt.Errorf("nó %q não existe no lab %s", node, labID)
	}

	networks, err := p.Docker.ListLabNetworks(ctx, labID)
	if err != nil {
		return "", "", "", err
	}
	slug := containers[0].Labels[dockerx.LabelLabSlug]
	namer := Namer{Prefix: p.Prefix, Slug: slug}
	for _, n := range networks {
		if stripPrefix(n.Name, namer) == networkName {
			networkID = n.ID
			break
		}
	}
	if networkID == "" {
		return "", "", "", fmt.Errorf("rede %q não existe no lab %s", networkName, labID)
	}

	return containerID, networkID, nodeName, nil
}

// stripPrefix devolve o nome lógico de uma rede, removendo prefixo e slug.
func stripPrefix(name string, n Namer) string {
	return strings.TrimPrefix(name, fmt.Sprintf("%s-%s-", n.Prefix, n.Slug))
}

// logicalNetworkName desfaz o nome Docker de uma rede, seja ela do lab
// (`cl-<slug>-<rede>`) ou compartilhada (`cl-shared-<rede>`).
func logicalNetworkName(name string, n Namer) string {
	if sharedPrefix := fmt.Sprintf("%s-%s-", n.Prefix, sharedNetworkInfix); strings.HasPrefix(name, sharedPrefix) {
		return strings.TrimPrefix(name, sharedPrefix)
	}
	return stripPrefix(name, n)
}

// peerFromContainer extrai `<slug>-<nó>` do nome de um container de outro lab.
// É o nome pelo qual esse vizinho responde no DNS da rede compartilhada.
func peerFromContainer(name string, n Namer) string {
	name = strings.TrimPrefix(name, "/") // a API devolve os nomes com barra
	prefix := n.Prefix + "-"
	if !strings.HasPrefix(name, prefix) {
		return ""
	}
	return strings.TrimPrefix(name, prefix)
}
