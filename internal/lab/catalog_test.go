package lab

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

const templateMinimo = `
name: cenario
description: cenário de teste
networks:
  - name: rede
    subnet: 10.77.0.0/24
    internal: true
nodes:
  - name: host
    image: alpine:3.22
    networks: [rede]
`

// escreverCatalogo monta um diretório de catálogo com os arquivos dados.
func escreverCatalogo(t *testing.T, arquivos map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for nome, conteudo := range arquivos {
		if err := os.WriteFile(filepath.Join(dir, nome), []byte(conteudo), 0o600); err != nil {
			t.Fatalf("escrever %s: %v", nome, err)
		}
	}
	return dir
}

// TestCatalogoCarregaRoteiro cobre o caminho normal: um template com o arquivo
// irmão de roteiro.
func TestCatalogoCarregaRoteiro(t *testing.T) {
	const roteiro = "# AULA\n\nPrimeiro bloco.\n"
	dir := escreverCatalogo(t, map[string]string{
		"cenario.yml":        templateMinimo,
		"cenario.roteiro.md": roteiro,
	})

	c, err := LoadCatalog(context.Background(), dir, nil)
	if err != nil {
		t.Fatalf("LoadCatalog falhou: %v", err)
	}

	tmpl, err := c.Get("cenario")
	if err != nil {
		t.Fatalf("Get falhou: %v", err)
	}
	if tmpl.Roteiro != roteiro {
		t.Errorf("roteiro = %q, esperado %q", tmpl.Roteiro, roteiro)
	}
}

// TestCatalogoSemRoteiro garante que a ausência do arquivo não é erro: a
// maioria dos cenários não tem aula escrita.
func TestCatalogoSemRoteiro(t *testing.T) {
	dir := escreverCatalogo(t, map[string]string{"cenario.yml": templateMinimo})

	c, err := LoadCatalog(context.Background(), dir, nil)
	if err != nil {
		t.Fatalf("LoadCatalog falhou sem roteiro: %v", err)
	}

	tmpl, err := c.Get("cenario")
	if err != nil {
		t.Fatalf("Get falhou: %v", err)
	}
	if tmpl.Roteiro != "" {
		t.Errorf("roteiro deveria estar vazio, veio %q", tmpl.Roteiro)
	}
}

// TestRoteiroNaoViraTemplate confirma que o .md não é interpretado como
// cenário. O carregador filtra por extensão, e um roteiro tratado como YAML
// faria a carga inteira falhar — derrubando o serviço na subida.
func TestRoteiroNaoViraTemplate(t *testing.T) {
	dir := escreverCatalogo(t, map[string]string{
		"cenario.yml":        templateMinimo,
		"cenario.roteiro.md": "# não sou YAML\n",
	})

	c, err := LoadCatalog(context.Background(), dir, nil)
	if err != nil {
		t.Fatalf("LoadCatalog falhou: %v", err)
	}
	if n := len(c.List()); n != 1 {
		t.Errorf("catálogo tem %d templates, esperado 1", n)
	}
}

// TestCatalogoRealTemAulaSegmentacao trava o cenário da aula: se alguém
// renomear o template ou o roteiro, o teste acusa antes de a aula começar.
func TestCatalogoRealTemAulaSegmentacao(t *testing.T) {
	c, err := LoadCatalog(context.Background(), "../../templates", nil)
	if err != nil {
		t.Fatalf("carregar o catálogo do repositório: %v", err)
	}

	tmpl, err := c.Get("aula-segmentacao")
	if err != nil {
		t.Fatalf("template da aula de segmentação sumiu do catálogo: %v", err)
	}
	if tmpl.Roteiro == "" {
		t.Error("aula-segmentacao ficou sem roteiro: o painel não teria o que mostrar ao instrutor")
	}
	if len(tmpl.Networks) != 2 {
		t.Errorf("a aula depende de exatamente duas redes, encontrei %d", len(tmpl.Networks))
	}
}
