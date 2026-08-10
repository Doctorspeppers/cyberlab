package lab

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/Doctorspeppers/cyberlab/internal/store"
)

// CatalogProblem descreve um item do catálogo que falhou ao carregar — de
// disco ou do banco. Fica registrado, nunca silenciado, mas não derruba o
// resto do catálogo.
type CatalogProblem struct {
	Source string // "disco" ou "banco"
	Name   string // nome do arquivo, ou slug do cenário
	Err    error
}

// Catalog é o conjunto de templates disponíveis, mesclando os .yml do
// diretório (versionados no git, exemplos que ninguém apaga por engano) com
// os cenários publicados no banco (autorados pelo editor, fase 15).
type Catalog struct {
	dir   string
	store *store.Store // nil: modo somente-disco, usado pelos testes

	mu        sync.RWMutex
	templates map[string]*Template
	problems  []CatalogProblem
}

// LoadCatalog monta o catálogo inicial. st pode ser nil para operar só com o
// diretório de disco — é o caso dos testes deste pacote.
func LoadCatalog(ctx context.Context, dir string, st *store.Store) (*Catalog, error) {
	c := &Catalog{dir: dir, store: st, templates: map[string]*Template{}}
	if err := c.Reload(ctx); err != nil {
		return nil, err
	}
	return c, nil
}

// Reload relê o diretório e, se houver banco configurado, os cenários
// publicados nele. Cada item carrega isoladamente: um YAML quebrado — em
// disco ou digitado numa tela — vira um CatalogProblem e some da lista de
// templates, sem derrubar os demais. É o que torna seguro autorar um cenário
// em produção: o pior caso de um erro de indentação é aquele cenário sumir,
// não o catálogo da turma inteira.
func (c *Catalog) Reload(ctx context.Context) error {
	entries, err := os.ReadDir(c.dir)
	if err != nil {
		return fmt.Errorf("ler catálogo em %s: %w", c.dir, err)
	}

	loaded := make(map[string]*Template)
	var problems []CatalogProblem

	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		ext := strings.ToLower(filepath.Ext(e.Name()))
		if ext != ".yml" && ext != ".yaml" {
			continue
		}

		path := filepath.Join(c.dir, e.Name())
		data, err := os.ReadFile(path)
		if err != nil {
			problems = append(problems, CatalogProblem{"disco", e.Name(), fmt.Errorf("ler %s: %w", path, err)})
			continue
		}

		t, err := ParseTemplate(data)
		if err != nil {
			problems = append(problems, CatalogProblem{"disco", e.Name(), err})
			continue
		}
		if _, dup := loaded[t.Name]; dup {
			problems = append(problems, CatalogProblem{"disco", e.Name(),
				fmt.Errorf("template %q já declarado em outro arquivo", t.Name)})
			continue
		}

		if roteiro, err := readRoteiro(path); err != nil {
			problems = append(problems, CatalogProblem{"disco", e.Name(), err})
		} else {
			t.Roteiro = roteiro
		}

		loaded[t.Name] = t
	}

	if c.store != nil {
		scenarios, err := c.store.ListPublishedScenarios(ctx)
		if err != nil {
			return fmt.Errorf("listar cenários publicados: %w", err)
		}

		for _, sc := range scenarios {
			v, err := c.store.GetScenarioVersion(ctx, sc.ID, sc.VersaoAtual)
			if err != nil {
				problems = append(problems, CatalogProblem{"banco", sc.Slug, err})
				continue
			}

			t, err := ParseTemplate([]byte(v.YAML))
			if err != nil {
				problems = append(problems, CatalogProblem{"banco", sc.Slug, err})
				continue
			}
			if t.Name != sc.Slug {
				problems = append(problems, CatalogProblem{"banco", sc.Slug,
					fmt.Errorf("nome do template (%q) não bate com o slug do cenário (%q)", t.Name, sc.Slug)})
				continue
			}

			// O banco sempre vence um nome repetido em disco — mas o
			// conflito é registrado, nunca silenciado.
			if _, dup := loaded[t.Name]; dup {
				problems = append(problems, CatalogProblem{"banco", sc.Slug,
					fmt.Errorf("nome %q também existe em disco; o cenário do banco prevalece", t.Name)})
			}
			loaded[t.Name] = t
		}
	}

	if len(loaded) == 0 {
		return fmt.Errorf("nenhum template encontrado em %s nem no banco", c.dir)
	}

	c.mu.Lock()
	c.templates = loaded
	c.problems = problems
	c.mu.Unlock()
	return nil
}

// Problems devolve os itens que falharam na última carga.
func (c *Catalog) Problems() []CatalogProblem {
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := make([]CatalogProblem, len(c.problems))
	copy(out, c.problems)
	return out
}

// roteiroSuffix é o sufixo do arquivo irmão que guarda o roteiro da aula.
// `cenario.yml` procura por `cenario.roteiro.md`.
const roteiroSuffix = ".roteiro.md"

// readRoteiro lê o roteiro que acompanha um template, se existir. A ausência
// não é erro: a maioria dos cenários não tem aula escrita.
func readRoteiro(templatePath string) (string, error) {
	base := strings.TrimSuffix(templatePath, filepath.Ext(templatePath))
	path := base + roteiroSuffix

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", fmt.Errorf("ler roteiro %s: %w", path, err)
	}
	return string(data), nil
}

// Get devolve um template pelo nome.
func (c *Catalog) Get(name string) (*Template, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	t, ok := c.templates[name]
	if !ok {
		return nil, fmt.Errorf("template %q não existe no catálogo", name)
	}
	return t, nil
}

// List devolve todos os templates, ordenados por nome.
func (c *Catalog) List() []*Template {
	c.mu.RLock()
	defer c.mu.RUnlock()

	out := make([]*Template, 0, len(c.templates))
	for _, t := range c.templates {
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}
