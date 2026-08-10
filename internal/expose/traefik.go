// Package expose publica serviços de um lab para fora.
package expose

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"gopkg.in/yaml.v3"

	"github.com/Doctorspeppers/cyberlab/internal/store"
)

// Estrutura da configuração dinâmica do Traefik, no subconjunto que usamos.
type traefikConfig struct {
	HTTP traefikHTTP    `yaml:"http"`
	TLS  *traefikTLSTop `yaml:"tls,omitempty"`
}

type traefikTLSTop struct {
	Options map[string]traefikTLSOption `yaml:"options"`
}

type traefikTLSOption struct {
	ALPNProtocols []string `yaml:"alpnProtocols"`
}

// tlsOptionName é a opção de TLS que força HTTP/1.1 no ALPN.
const tlsOptionName = "cyberlab-h1"

type traefikHTTP struct {
	Routers  map[string]traefikRouter  `yaml:"routers,omitempty"`
	Services map[string]traefikService `yaml:"services,omitempty"`
}

type traefikRouter struct {
	Rule        string      `yaml:"rule"`
	Service     string      `yaml:"service"`
	EntryPoints []string    `yaml:"entryPoints"`
	TLS         *traefikTLS `yaml:"tls,omitempty"`
}

type traefikTLS struct {
	CertResolver string `yaml:"certResolver,omitempty"`
	Options      string `yaml:"options,omitempty"`
}

type traefikService struct {
	LoadBalancer traefikLB `yaml:"loadBalancer"`
}

type traefikLB struct {
	Servers []traefikServer `yaml:"servers"`
}

type traefikServer struct {
	URL string `yaml:"url"`
}

// tlsBlock devolve a configuração de TLS dos roteadores.
//
// Options aponta para uma opção que anuncia apenas http/1.1 no ALPN. Isso
// existe por causa do WebSocket: o painel usa WS para a topologia ao vivo e
// para o terminal, e WebSocket sobre HTTP/2 depende do CONNECT estendido do
// RFC 8441, que o Traefik não implementa. Com h2 negociado, o Firefox tenta e
// falha; anunciar só http/1.1 mantém o upgrade funcionando.
func (m *Manager) tlsBlock() *traefikTLS {
	t := &traefikTLS{CertResolver: m.CertResolver}
	if m.ForceHTTP1 {
		t.Options = tlsOptionName
	}
	return t
}

// writeTraefikConfig regenera o arquivo de configuração dinâmica a partir das
// exposições HTTP registradas.
//
// O Traefik não recebe o socket do Docker: em vez do provider nativo, o
// cyberlabd escreve este arquivo e o Traefik faz watch. Some a superfície de
// ataque mais óbvia, e as regras de roteamento ficam auditáveis.
func (m *Manager) writeTraefikConfig(ctx context.Context) error {
	if m.DynamicConfigPath == "" {
		return nil // Traefik não configurado nesta instalação
	}

	all, err := m.Store.ListAllExposures(ctx)
	if err != nil {
		return err
	}

	cfg := traefikConfig{
		HTTP: traefikHTTP{
			Routers:  map[string]traefikRouter{},
			Services: map[string]traefikService{},
		},
	}
	if m.ForceHTTP1 {
		cfg.TLS = &traefikTLSTop{Options: map[string]traefikTLSOption{
			tlsOptionName: {ALPNProtocols: []string{"http/1.1"}},
		}}
	}

	// O painel entra na mesma configuração em vez de num arquivo à parte: o
	// cyberlabd já sabe o domínio e o próprio endereço, e um segundo arquivo
	// montado dentro do mesmo volume seria uma fonte extra de erro no deploy.
	if m.PanelService != "" && m.Domain != "" {
		cfg.HTTP.Routers["cyberlab-painel"] = traefikRouter{
			Rule:        fmt.Sprintf("Host(`%s`)", m.Domain),
			Service:     "cyberlab-painel",
			EntryPoints: []string{"websecure"},
			TLS:         m.tlsBlock(),
		}
		cfg.HTTP.Services["cyberlab-painel"] = traefikService{
			LoadBalancer: traefikLB{
				Servers: []traefikServer{{URL: "http://" + m.PanelService}},
			},
		}
	}

	// O registry privado (fase 13) entra pelo mesmo motivo do painel: uma
	// rota estática, sempre presente, que não vem de uma linha na tabela de
	// exposições. Nenhum middleware de buffer aqui — camada de imagem tem
	// centenas de MB, e bufferizar em disco antes de repassar estoura o
	// container do Traefik.
	if m.RegistryDomain != "" && m.RegistryService != "" {
		cfg.HTTP.Routers["cyberlab-registry"] = traefikRouter{
			Rule:        fmt.Sprintf("Host(`%s`)", m.RegistryDomain),
			Service:     "cyberlab-registry",
			EntryPoints: []string{"websecure"},
			TLS:         m.tlsBlock(),
		}
		cfg.HTTP.Services["cyberlab-registry"] = traefikService{
			LoadBalancer: traefikLB{
				Servers: []traefikServer{{URL: "http://" + m.RegistryService}},
			},
		}
	}

	// Ordem estável para o arquivo não mudar sem que nada tenha mudado, o que
	// faria o Traefik recarregar à toa.
	sort.Slice(all, func(i, j int) bool { return all[i].ID < all[j].ID })

	for _, e := range all {
		if e.Mode != store.ExposeHTTP || e.Subdomain == "" {
			continue
		}

		name := fmt.Sprintf("cyberlab-%s-%s-%d", e.Slug, e.Node, e.Port)
		host := m.Hostname(e.Subdomain, e.Slug)

		cfg.HTTP.Routers[name] = traefikRouter{
			Rule:        fmt.Sprintf("Host(`%s`)", host),
			Service:     name,
			EntryPoints: []string{"websecure"},
			TLS:         m.tlsBlock(),
		}

		// O Traefik alcança o container pelo nome dele na rede do lab, à qual
		// foi conectado no momento da exposição.
		cfg.HTTP.Services[name] = traefikService{
			LoadBalancer: traefikLB{
				Servers: []traefikServer{{
					URL: fmt.Sprintf("http://%s:%d", m.Namer(e.Slug).Container(e.Node), e.Port),
				}},
			},
		}
	}

	data, err := yaml.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("gerar configuração do Traefik: %w", err)
	}

	header := []byte("# Gerado pelo cyberlabd. Edições manuais são sobrescritas.\n")
	data = append(header, data...)

	if err := os.MkdirAll(filepath.Dir(m.DynamicConfigPath), 0o755); err != nil {
		return fmt.Errorf("criar diretório da configuração do Traefik: %w", err)
	}

	// Escrita atômica: o Traefik faz watch do arquivo e leria um estado
	// truncado se escrevêssemos por cima diretamente.
	tmp := m.DynamicConfigPath + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return fmt.Errorf("escrever configuração do Traefik: %w", err)
	}
	if err := os.Rename(tmp, m.DynamicConfigPath); err != nil {
		return fmt.Errorf("publicar configuração do Traefik: %w", err)
	}

	m.Log.Debug("configuração do Traefik regenerada",
		"path", m.DynamicConfigPath, "routers", len(cfg.HTTP.Routers))
	return nil
}
