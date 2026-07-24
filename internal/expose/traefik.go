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
	HTTP traefikHTTP `yaml:"http"`
}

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

	cfg := traefikConfig{HTTP: traefikHTTP{
		Routers:  map[string]traefikRouter{},
		Services: map[string]traefikService{},
	}}

	// Ordem estável para o arquivo não mudar sem que nada tenha mudado, o que
	// faria o Traefik recarregar à toa.
	sort.Slice(all, func(i, j int) bool { return all[i].ID < all[j].ID })

	for _, e := range all {
		if e.Mode != store.ExposeHTTP || e.Subdomain == "" {
			continue
		}

		name := fmt.Sprintf("cyberlab-%s-%s-%d", e.Slug, e.Node, e.Port)
		host := m.Hostname(e.Subdomain, e.Slug)

		router := traefikRouter{
			Rule:        fmt.Sprintf("Host(`%s`)", host),
			Service:     name,
			EntryPoints: []string{"websecure"},
		}
		if m.CertResolver != "" {
			router.TLS = &traefikTLS{CertResolver: m.CertResolver}
		}
		cfg.HTTP.Routers[name] = router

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
