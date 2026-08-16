package expose

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"regexp"
	"strconv"

	"github.com/Doctorspeppers/cyberlab/internal/dockerx"
	"github.com/Doctorspeppers/cyberlab/internal/lab"
	"github.com/Doctorspeppers/cyberlab/internal/store"
)

// ErrNoPortAvailable é devolvido quando a faixa de portas de host acabou.
var ErrNoPortAvailable = errors.New("não há porta de host livre na faixa configurada")

// subdomainRE valida o rótulo DNS informado pelo usuário.
var subdomainRE = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,30}[a-z0-9])?$`)

// Manager publica e despublica serviços de um lab.
//
// writeTraefikConfig (traefik.go) REGENERA o arquivo de configuração
// dinâmica inteiro a cada chamada — inclusive as rotas estáticas do painel e
// do registry, que só entram se Domain/PanelService/RegistryDomain/
// RegistryService estiverem preenchidos NESTA instância. Qualquer código que
// monte um Manager próprio (uma CLI, um script de manutenção, um teste) e
// deixe algum desses campos vazio, ao chamar Create/Remove/Sync, sobrescreve
// o arquivo compartilhado e **derruba o painel e o registry para todo
// mundo** — não é um efeito colateral raro, já aconteceu (a CLI `cyberlab
// expose add` ficou meses sem esses campos). Se for construir um Manager
// fora de cmd/cyberlabd/main.go, copie os mesmos campos de lá, sem exceção.
type Manager struct {
	Docker *dockerx.Client
	Store  *store.Store
	Labs   *lab.Manager
	Log    *slog.Logger

	// Prefix é o mesmo prefixo usado nos objetos do lab.
	Prefix string

	// Domain é o domínio base dos labs, ex. labs.exemplo.com.
	Domain string

	// CertResolver é o resolvedor ACME configurado no Traefik.
	CertResolver string

	// DynamicConfigPath é o arquivo de configuração dinâmica do Traefik.
	// Vazio desliga o modo HTTP.
	DynamicConfigPath string

	// TraefikContainer é o nome do container do Traefik, que precisa ser
	// conectado à rede de borda de cada lab que exponha HTTP.
	TraefikContainer string

	// PanelService é host:porta do próprio painel na rede do control plane,
	// para o Traefik roteá-lo no domínio raiz. Vazio não publica o painel.
	PanelService string

	// RegistryDomain e RegistryService seguem o mesmo par que Domain/
	// PanelService, mas para o registry Docker privado (fase 13). Vazio não
	// publica o registry.
	RegistryDomain  string
	RegistryService string

	// ForceHTTP1 faz os roteadores anunciarem apenas http/1.1 no ALPN.
	//
	// WebSocket sobre HTTP/2 depende do CONNECT estendido do RFC 8441, que o
	// Traefik não implementa: com h2 negociado, o navegador tenta e a conexão
	// morre. Forçar http/1.1 resolve — mas nem toda rede lida bem com um
	// servidor que não oferece h2, então isto fica desligado por padrão e é
	// ligado só onde comprovadamente ajuda.
	ForceHTTP1 bool

	// PortMin e PortMax delimitam a faixa de portas de host para os modos
	// TCP. Uma faixa dedicada mantém previsível o que precisa ser liberado
	// no firewall.
	PortMin int
	PortMax int
}

// Namer devolve o nomeador dos objetos de um lab.
func (m *Manager) Namer(slug string) lab.Namer {
	return lab.Namer{Prefix: m.Prefix, Slug: slug}
}

// Hostname monta o endereço público de uma exposição HTTP.
func (m *Manager) Hostname(subdomain, slug string) string {
	return fmt.Sprintf("%s-%s.%s", subdomain, slug, m.Domain)
}

// Request descreve uma exposição a criar.
type Request struct {
	LabID  string
	Slug   string
	Node   string
	Port   int
	Mode   string
	UserID string

	// Subdomain vale só no modo http; vazio deriva do nome do nó.
	Subdomain string
}

// Result descreve a exposição criada, com o endereço para o aluno usar.
type Result struct {
	store.Exposure
	// Address é o que se digita para alcançar o serviço.
	Address string
}

// Create publica uma porta de um nó, no modo pedido.
func (m *Manager) Create(ctx context.Context, req Request) (*Result, error) {
	if req.Port < 1 || req.Port > 65535 {
		return nil, fmt.Errorf("porta %d fora da faixa válida", req.Port)
	}

	containerID, err := m.containerFor(ctx, req.LabID, req.Node)
	if err != nil {
		return nil, err
	}

	switch req.Mode {
	case store.ExposeHTTP:
		return m.createHTTP(ctx, req, containerID)
	case store.ExposeSidecar:
		return m.createSidecar(ctx, req, containerID)
	case store.ExposeNative:
		return m.createNative(ctx, req, containerID)
	default:
		return nil, fmt.Errorf("modo de exposição %q desconhecido: use http, sidecar ou native", req.Mode)
	}
}

func (m *Manager) createHTTP(ctx context.Context, req Request, containerID string) (*Result, error) {
	if m.DynamicConfigPath == "" {
		return nil, errors.New("o modo http exige o Traefik configurado nesta instalação")
	}
	if m.Domain == "" {
		return nil, errors.New("o modo http exige CYBERLAB_DOMAIN configurado")
	}

	subdomain := req.Subdomain
	if subdomain == "" {
		subdomain = req.Node
	}
	if !subdomainRE.MatchString(subdomain) {
		return nil, fmt.Errorf("subdomínio %q inválido: use minúsculas, dígitos e hífen", subdomain)
	}

	// O Traefik precisa alcançar o container, e o container precisa estar
	// numa rede não-internal para receber tráfego de fora.
	edge, err := m.ensureEdge(ctx, req.LabID, req.Slug)
	if err != nil {
		return nil, err
	}
	m.attachToEdge(ctx, edge, containerID, req.Node)
	if m.TraefikContainer != "" {
		m.attachToEdge(ctx, edge, m.TraefikContainer)
	}

	e := store.Exposure{
		LabID:     req.LabID,
		Slug:      req.Slug,
		Node:      req.Node,
		Port:      req.Port,
		Mode:      store.ExposeHTTP,
		Subdomain: subdomain,
		CreatedBy: req.UserID,
	}
	id, err := m.Store.CreateExposure(ctx, e)
	if err != nil {
		return nil, err
	}
	e.ID = id

	if err := m.writeTraefikConfig(ctx); err != nil {
		// O registro existe mas o roteamento não saiu; desfazer evita uma
		// exposição fantasma que aparece na lista e não funciona.
		if dErr := m.Store.DeleteExposure(ctx, id); dErr != nil {
			m.Log.Error("desfazer exposição após falha de configuração", "error", dErr)
		}
		return nil, err
	}

	m.Log.Info("exposição HTTP criada",
		"lab", req.Slug, "node", req.Node, "porta", req.Port, "host", m.Hostname(subdomain, req.Slug), "rede", edge)

	return &Result{Exposure: e, Address: "https://" + m.Hostname(subdomain, req.Slug)}, nil
}

// Remove desfaz uma exposição, limpando o que ela tiver criado.
func (m *Manager) Remove(ctx context.Context, id string) error {
	e, err := m.Store.GetExposure(ctx, id)
	if err != nil {
		return err
	}

	switch e.Mode {
	case store.ExposeSidecar:
		if e.ProxyID != "" {
			if err := m.Docker.RemoveContainer(ctx, e.ProxyID); err != nil {
				return err
			}
		}
	case store.ExposeNative:
		// Desfazer um binding nativo exige recriar o container de novo, sem
		// aquela porta.
		if err := m.recreateWithout(ctx, e); err != nil {
			return err
		}
	}

	if err := m.Store.DeleteExposure(ctx, id); err != nil {
		return err
	}

	if e.Mode == store.ExposeHTTP {
		if err := m.writeTraefikConfig(ctx); err != nil {
			return err
		}
	}

	m.Log.Info("exposição removida", "lab", e.Slug, "node", e.Node, "porta", e.Port, "modo", e.Mode)
	return nil
}

// List devolve as exposições de um lab, já com o endereço montado.
func (m *Manager) List(ctx context.Context, labID string) ([]Result, error) {
	items, err := m.Store.ListExposures(ctx, labID)
	if err != nil {
		return nil, err
	}

	out := make([]Result, 0, len(items))
	for _, e := range items {
		out = append(out, Result{Exposure: e, Address: m.addressOf(e)})
	}
	return out, nil
}

// Sync regenera a configuração do Traefik. Chamado na subida do cyberlabd,
// para o roteamento refletir o que sobreviveu ao restart.
func (m *Manager) Sync(ctx context.Context) error {
	return m.writeTraefikConfig(ctx)
}

// CleanupLab apaga os registros de exposição de um lab destruído e regenera o
// roteamento.
//
// Os containers de proxy não precisam de tratamento: carregam as labels da
// plataforma, então a destruição do lab já os leva junto.
func (m *Manager) CleanupLab(ctx context.Context, labID string) error {
	if err := m.Store.DeleteLabExposures(ctx, labID); err != nil {
		return err
	}
	return m.writeTraefikConfig(ctx)
}

func (m *Manager) addressOf(e store.Exposure) string {
	switch e.Mode {
	case store.ExposeHTTP:
		return "https://" + m.Hostname(e.Subdomain, e.Slug)
	default:
		host := m.Domain
		if host == "" {
			host = "127.0.0.1"
		}
		return net.JoinHostPort(host, strconv.Itoa(e.HostPort))
	}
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

// allocatePort escolhe uma porta livre na faixa configurada.
//
// Consulta o banco e também tenta abrir a porta: outro processo do host pode
// tê-la tomado sem passar por aqui, e descobrir isso agora é melhor que
// descobrir quando o Docker recusar o binding.
func (m *Manager) allocatePort(ctx context.Context) (int, error) {
	min, max := m.PortMin, m.PortMax
	if min <= 0 || max <= 0 || max < min {
		min, max = 30000, 32000
	}

	used, err := m.Store.UsedHostPorts(ctx)
	if err != nil {
		return 0, err
	}

	for p := min; p <= max; p++ {
		if used[p] {
			continue
		}
		ln, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(p)))
		if err != nil {
			continue
		}
		ln.Close()
		return p, nil
	}
	return 0, fmt.Errorf("%w (%d-%d)", ErrNoPortAvailable, min, max)
}

// ensureEdge garante que existe a rede de borda do lab e devolve seu ID.
//
// Ela é a única rede do lab que não é internal, e por um motivo que não é
// escolha nossa: o Docker não consegue publicar porta de container que esteja
// apenas em redes internal — a regra de DNAT não tem por onde entregar o
// tráfego. Qualquer forma de expor um serviço, seja pelo Traefik ou por porta
// de host, passa por aqui.
//
// Ser por lab, e não compartilhada, é o que impede que expor um serviço abra
// caminho entre labs de alunos diferentes.
func (m *Manager) ensureEdge(ctx context.Context, labID, slug string) (string, error) {
	namer := m.Namer(slug)
	name := namer.EdgeNetwork()

	networks, err := m.Docker.ListLabNetworks(ctx, labID)
	if err != nil {
		return "", err
	}
	for _, n := range networks {
		if n.Name == name {
			return n.ID, nil
		}
	}

	labels := map[string]string{
		dockerx.LabelManaged: "true",
		dockerx.LabelLabID:   labID,
		dockerx.LabelLabSlug: slug,
		dockerx.LabelRole:    "edge",
	}
	netID, err := m.Docker.CreateNetwork(ctx, dockerx.NetworkSpec{Name: name, Labels: labels})
	if err != nil {
		return "", err
	}

	m.Log.Info("rede de borda criada para o lab", "lab", slug, "rede", name)
	return netID, nil
}

// attachToEdge liga um container à rede de borda do lab. Conectar duas vezes
// devolve erro do Docker, que aqui não é problema.
func (m *Manager) attachToEdge(ctx context.Context, netID, containerID string, aliases ...string) {
	if err := m.Docker.ConnectNetwork(ctx, netID, containerID, aliases...); err != nil {
		m.Log.Debug("conectar à rede de borda", "error", err)
	}
}
