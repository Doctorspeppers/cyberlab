package lab

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// Catalog é o conjunto de templates disponíveis, carregado de um diretório.
type Catalog struct {
	dir string

	mu        sync.RWMutex
	templates map[string]*Template
}

// LoadCatalog lê todos os .yml/.yaml do diretório. Um template inválido faz a
// carga inteira falhar: é preferível descobrir na subida do serviço a
// descobrir no meio de uma aula.
func LoadCatalog(dir string) (*Catalog, error) {
	c := &Catalog{dir: dir, templates: map[string]*Template{}}
	if err := c.Reload(); err != nil {
		return nil, err
	}
	return c, nil
}

// Reload relê o diretório. Permite editar um template sem reiniciar o serviço.
func (c *Catalog) Reload() error {
	entries, err := os.ReadDir(c.dir)
	if err != nil {
		return fmt.Errorf("ler catálogo em %s: %w", c.dir, err)
	}

	loaded := make(map[string]*Template)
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
			return fmt.Errorf("ler template %s: %w", path, err)
		}

		t, err := ParseTemplate(data)
		if err != nil {
			return fmt.Errorf("template %s: %w", path, err)
		}
		if prev, dup := loaded[t.Name]; dup {
			return fmt.Errorf("template %q declarado em dois arquivos (%s e %s)", t.Name, prev.Name, path)
		}

		roteiro, err := readRoteiro(path)
		if err != nil {
			return err
		}
		t.Roteiro = roteiro

		loaded[t.Name] = t
	}

	if len(loaded) == 0 {
		return fmt.Errorf("nenhum template encontrado em %s", c.dir)
	}

	c.mu.Lock()
	c.templates = loaded
	c.mu.Unlock()
	return nil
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
