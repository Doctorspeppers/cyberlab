package lab

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strings"

	"github.com/google/uuid"

	"github.com/Doctorspeppers/cyberlab/internal/dockerx"
)

// Provisioner cria e destrói labs no Docker.
type Provisioner struct {
	Docker *dockerx.Client
	Prefix string
	Log    *slog.Logger

	// Catalog é opcional e serve só para enriquecer a topologia com as
	// descrições declaradas no template. Sem ele o lab funciona igual.
	Catalog *Catalog
}

// ProvisionRequest descreve o lab a criar.
type ProvisionRequest struct {
	Template *Template
	OwnerID  string
	// Slug opcional; vazio sorteia um novo.
	Slug string
}

// Provisioned é o resultado de um provisionamento bem-sucedido.
type Provisioned struct {
	LabID    string
	Slug     string
	Template string
	OwnerID  string
	Networks map[string]string // nome lógico -> ID no Docker
	Nodes    map[string]string // nome do nó   -> ID do container
}

// Provision monta o lab inteiro: baixa as imagens que faltam, cria as redes,
// cria e conecta os containers e os inicia.
//
// Falha em qualquer etapa desfaz o que já foi criado. Um lab meio construído é
// pior que nenhum: ocupa nome, sub-rede e recursos sem servir para nada.
func (p *Provisioner) Provision(ctx context.Context, req ProvisionRequest) (result *Provisioned, err error) {
	t := req.Template
	if t == nil {
		return nil, fmt.Errorf("provisionar lab: template não informado")
	}
	if req.OwnerID == "" {
		return nil, fmt.Errorf("provisionar lab: dono não informado")
	}

	slug := req.Slug
	if slug == "" {
		if slug, err = NewSlug(); err != nil {
			return nil, err
		}
	}

	labID := uuid.NewString()
	namer := Namer{Prefix: p.Prefix, Slug: slug}
	log := p.Log.With("lab", slug, "template", t.Name)

	// A partir daqui tudo que for criado precisa sumir se algo der errado.
	defer func() {
		if err != nil {
			log.Warn("provisionamento falhou, desfazendo o que foi criado", "error", err)
			if rbErr := p.Destroy(context.WithoutCancel(ctx), labID); rbErr != nil {
				log.Error("rollback incompleto: podem ter sobrado objetos órfãos", "error", rbErr)
			}
		}
	}()

	if err = p.ensureImages(ctx, t, log); err != nil {
		return nil, err
	}

	networks, err := p.createNetworks(ctx, t, namer, labID, slug, req.OwnerID, log)
	if err != nil {
		return nil, err
	}

	nodes, err := p.createNodes(ctx, t, namer, labID, slug, req.OwnerID, networks, log)
	if err != nil {
		return nil, err
	}

	for _, node := range t.Nodes {
		if err = p.Docker.StartContainer(ctx, nodes[node.Name]); err != nil {
			return nil, err
		}
	}

	log.Info("lab provisionado", "nodes", len(nodes), "networks", len(networks))

	return &Provisioned{
		LabID:    labID,
		Slug:     slug,
		Template: t.Name,
		OwnerID:  req.OwnerID,
		Networks: networks,
		Nodes:    nodes,
	}, nil
}

// ensureImages baixa as imagens ausentes. Feito antes de criar qualquer objeto
// para que um erro de imagem não deixe redes órfãs para trás.
func (p *Provisioner) ensureImages(ctx context.Context, t *Template, log *slog.Logger) error {
	seen := make(map[string]bool)
	var refs []string
	for _, n := range t.Nodes {
		if !seen[n.Image] {
			seen[n.Image] = true
			refs = append(refs, n.Image)
		}
	}
	sort.Strings(refs) // ordem estável deixa o log previsível

	for _, ref := range refs {
		has, err := p.Docker.HasImage(ctx, ref)
		if err != nil {
			return err
		}
		if has {
			continue
		}
		log.Info("baixando imagem", "image", ref)
		if err := p.Docker.EnsureImage(ctx, ref, nil); err != nil {
			return err
		}
	}
	return nil
}

func (p *Provisioner) createNetworks(
	ctx context.Context, t *Template, namer Namer,
	labID, slug, ownerID string, log *slog.Logger,
) (map[string]string, error) {
	networks := make(map[string]string, len(t.Networks)+1)

	for _, n := range t.Networks {
		if n.Shared {
			id, err := p.ensureSharedNetwork(ctx, namer, n, log)
			if err != nil {
				return nil, err
			}
			networks[n.Name] = id
			continue
		}

		labels := dockerx.BaseLabels(labID, slug, ownerID, t.Name, dockerx.RoleNode)
		spec := dockerx.NetworkSpec{
			Name:     namer.Network(n.Name),
			Subnet:   n.Subnet,
			Internal: n.Internal,
			Labels:   labels,
		}

		id, err := p.Docker.CreateNetwork(ctx, spec)

		// A sub-rede do template é preferência, não exigência. Sem isso, dois
		// alunos não conseguiriam subir o mesmo cenário ao mesmo tempo: a
		// segunda instância colidiria com a primeira, e multi-instância é
		// justamente o ponto da plataforma.
		//
		// O IP previsível é bom para a aula, então tentamos honrá-lo; quando
		// não dá, o Docker escolhe e o lab sobe do mesmo jeito.
		if err != nil && spec.Subnet != "" && isSubnetConflict(err) {
			log.Info("sub-rede do template já está em uso; deixando o Docker escolher",
				"network", n.Name, "subnet", spec.Subnet)
			spec.Subnet = ""
			id, err = p.Docker.CreateNetwork(ctx, spec)
		}
		if err != nil {
			return nil, err
		}

		networks[n.Name] = id
		log.Debug("rede criada", "network", n.Name, "internal", n.Internal)
	}

	// A rede de egress não é internal — é justamente ela que dá NAT para a
	// internet aos nós que declararam precisar.
	if t.UsesEgress() {
		labels := dockerx.BaseLabels(labID, slug, ownerID, t.Name, dockerx.RoleEgress)
		id, err := p.Docker.CreateNetwork(ctx, dockerx.NetworkSpec{
			Name:     namer.EgressNetwork(),
			Internal: false,
			Labels:   labels,
		})
		if err != nil {
			return nil, err
		}
		networks[egressNetworkName] = id
		log.Debug("rede de egress criada")
	}

	return networks, nil
}

// ensureSharedNetwork devolve a rede compartilhada, criando-a se ainda não
// existir. É o único ponto do provisionamento que reusa um objeto Docker em vez
// de criar um novo, e há duas sutilezas que justificam o cuidado.
//
// A primeira é a corrida: numa aula, os alunos apertam "criar lab" ao mesmo
// tempo, e dois provisionamentos podem passar pela busca antes de qualquer um
// criar a rede. Quem perde a corrida recebe erro de nome duplicado, e a
// resposta certa é buscar de novo — não falhar.
//
// A segunda são os labels. A rede recebe `managed` e `role=shared`, mas
// deliberadamente **não** recebe `lab.id`: Destroy remove redes via
// ListLabNetworks, que filtra por esse label, então a ausência dele é o que faz
// um aluno destruir o próprio lab sem derrubar a rede da turma.
func (p *Provisioner) ensureSharedNetwork(
	ctx context.Context, namer Namer, n NetworkSpec, log *slog.Logger,
) (string, error) {
	name := namer.SharedNetwork(n.Name)

	if id, err := p.Docker.FindNetworkByName(ctx, name); err != nil {
		return "", err
	} else if id != "" {
		log.Debug("rede compartilhada reusada", "network", n.Name, "docker_name", name)
		return id, nil
	}

	id, err := p.Docker.CreateNetwork(ctx, dockerx.NetworkSpec{
		Name:     name,
		Subnet:   n.Subnet,
		Internal: n.Internal,
		Labels: map[string]string{
			dockerx.LabelManaged: "true",
			dockerx.LabelRole:    dockerx.RoleShared,
		},
	})
	if err == nil {
		log.Info("rede compartilhada criada", "network", n.Name, "subnet", n.Subnet)
		return id, nil
	}

	// Perdemos a corrida para outro lab: a rede que queríamos criar já existe,
	// que é exatamente o estado desejado.
	if existing, ferr := p.Docker.FindNetworkByName(ctx, name); ferr == nil && existing != "" {
		log.Debug("rede compartilhada criada em paralelo por outro lab", "network", n.Name)
		return existing, nil
	}

	// Diferente das redes por lab, aqui não há fallback de sub-rede: a faixa é
	// combinada com quem varre a rede, então deixar o Docker escolher outra
	// quebraria a descoberta sem nenhum sinal visível.
	return "", err
}

func (p *Provisioner) createNodes(
	ctx context.Context, t *Template, namer Namer,
	labID, slug, ownerID string, networks map[string]string, log *slog.Logger,
) (map[string]string, error) {
	nodes := make(map[string]string, len(t.Nodes))

	// Quais redes são compartilhadas, para decidir o apelido de cada endpoint.
	// Derivado do template aqui, e não recebido pronto, para não existir a
	// possibilidade de chegar dessincronizado do mapa de redes.
	shared := make(map[string]bool, len(t.Networks))
	for _, n := range t.Networks {
		shared[n.Name] = n.Shared
	}

	for _, node := range t.Nodes {
		limits := t.EffectiveLimits(node)
		nanoCPUs, err := limits.NanoCPUs()
		if err != nil {
			return nil, err
		}
		memBytes, err := limits.MemoryBytes()
		if err != nil {
			return nil, err
		}

		// A rede primária entra na criação; as demais são conectadas antes
		// do start. O Docker só aceita um endpoint em ContainerCreate.
		attach := node.Networks
		if node.Egress {
			attach = append(append([]string{}, node.Networks...), egressNetworkName)
		}
		if len(attach) == 0 {
			return nil, fmt.Errorf("nó %q não tem rede para anexar", node.Name)
		}

		labels := dockerx.BaseLabels(labID, slug, ownerID, t.Name, dockerx.RoleNode)
		labels[dockerx.LabelNode] = node.Name

		id, err := p.Docker.CreateContainer(ctx, dockerx.ContainerSpec{
			Name:     namer.Container(node.Name),
			Image:    node.Image,
			Command:  node.Command,
			Env:      envSlice(node.Env),
			Labels:   labels,
			Hostname: node.Name,
			// O apelido de rede é o nome do nó: é o que faz `ping db`
			// funcionar de dentro do lab, apesar do nome real do container
			// carregar prefixo e slug. Em rede compartilhada ele ganha o slug
			// na frente — ver Namer.NetworkAlias.
			PrimaryNetwork: networks[attach[0]],
			Aliases:        []string{namer.NetworkAlias(node.Name, shared[attach[0]])},
			Capabilities:   node.Capabilities,
			NanoCPUs:       nanoCPUs,
			MemoryBytes:    memBytes,
			PidsLimit:      limits.PIDs,
		})
		if err != nil {
			return nil, err
		}
		nodes[node.Name] = id

		for _, netName := range attach[1:] {
			alias := namer.NetworkAlias(node.Name, shared[netName])
			if err := p.Docker.ConnectNetwork(ctx, networks[netName], id, alias); err != nil {
				return nil, err
			}
		}
		log.Debug("nó criado", "node", node.Name, "networks", attach)
	}

	return nodes, nil
}

// Destroy remove todos os containers e redes do lab. É idempotente: rodar
// duas vezes, ou sobre um lab que já não existe, não é erro. Isso importa
// porque a destruição também é o caminho de rollback.
func (p *Provisioner) Destroy(ctx context.Context, labID string) error {
	containers, err := p.Docker.ListLabContainers(ctx, labID)
	if err != nil {
		return err
	}

	// Containers primeiro: uma rede com container conectado não pode ser
	// removida.
	var errs []error
	for _, c := range containers {
		if err := p.Docker.RemoveContainer(ctx, c.ID); err != nil {
			errs = append(errs, err)
		}
	}

	networks, err := p.Docker.ListLabNetworks(ctx, labID)
	if err != nil {
		errs = append(errs, err)
	}
	for _, n := range networks {
		// A rede de borda (role "edge") tem o Traefik conectado a ela — quem
		// fez isso foi o expose.Manager, não o provisionador, então cabe
		// aqui desfazer antes de tentar remover. Sem isso, RemoveNetwork
		// falha com "has active endpoints", o erro sobe até Manager.Destroy
		// e AfterDestroy (que apagaria as exposições e liberaria o
		// subdomínio) nunca chega a rodar — a rede fica pra trás pra sempre,
		// consumindo pool de endereço do Docker, e o subdomínio fica preso
		// no banco, barrando o próximo lab que tentar usar o mesmo nome.
		if detail, err := p.Docker.InspectNetwork(ctx, n.ID); err == nil {
			for containerID := range detail.Containers {
				if disErr := p.Docker.DisconnectNetwork(ctx, n.ID, containerID); disErr != nil {
					errs = append(errs, fmt.Errorf("desconectar %s da rede %s: %w", containerID, n.Name, disErr))
				}
			}
		}
		if err := p.Docker.RemoveNetwork(ctx, n.ID); err != nil {
			errs = append(errs, err)
		}
	}

	if len(errs) > 0 {
		// Devolve todos os erros: saber que dois objetos ficaram para trás
		// é mais útil que saber de um só.
		return fmt.Errorf("destruir lab %s: %w", labID, errors.Join(errs...))
	}
	return nil
}

// isSubnetConflict reconhece a recusa do daemon quando a faixa pedida já está
// alocada. O Docker não expõe um código para este caso, só a mensagem.
func isSubnetConflict(err error) bool {
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "pool overlaps") ||
		strings.Contains(msg, "overlaps with other one") ||
		strings.Contains(msg, "invalid pool request")
}

func envSlice(env map[string]string) []string {
	if len(env) == 0 {
		return nil
	}
	keys := make([]string, 0, len(env))
	for k := range env {
		keys = append(keys, k)
	}
	sort.Strings(keys) // ordem estável evita recriar container por diff de ordem

	out := make([]string, 0, len(env))
	for _, k := range keys {
		out = append(out, k+"="+env[k])
	}
	return out
}
