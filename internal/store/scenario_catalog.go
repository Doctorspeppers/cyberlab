package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// Estados possíveis de um cenário.
type ScenarioState string

const (
	ScenarioDraft     ScenarioState = "rascunho"
	ScenarioPublished ScenarioState = "publicado"
	ScenarioArchived  ScenarioState = "arquivado"
)

// Scenario é um cenário de aula autorado pelo painel — o catálogo híbrido
// (internal/lab.Catalog) mescla os publicados aqui com os .yml do disco.
type Scenario struct {
	ID           string
	Slug         string
	Nome         string
	Descricao    string
	AutorID      string
	Estado       ScenarioState
	VersaoAtual  int
	CriadoEm     time.Time
	AtualizadoEm time.Time
}

// ScenarioVersion é uma revisão do YAML de um cenário. Publicar um cenário só
// troca qual versão é a corrente — as anteriores continuam recuperáveis.
type ScenarioVersion struct {
	ID         string
	ScenarioID string
	Versao     int
	YAML       string
	Notas      string
	CriadoPor  string
	CriadoEm   time.Time
}

// CreateScenario cria um cenário novo, como rascunho, com sua primeira
// versão. As duas linhas nascem juntas — um cenário sem nenhuma versão não
// tem o que editar nem o que testar.
func (s *Store) CreateScenario(ctx context.Context, autorID, slug, nome, descricao, yamlInicial, notas string) (Scenario, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Scenario{}, fmt.Errorf("iniciar criação do cenário %s: %w", slug, err)
	}
	defer tx.Rollback()

	sc := Scenario{
		ID:          newID(),
		Slug:        slug,
		Nome:        nome,
		Descricao:   descricao,
		AutorID:     autorID,
		Estado:      ScenarioDraft,
		VersaoAtual: 1,
	}
	// RETURNING em vez de preencher os carimbos de tempo à mão: são colunas
	// DEFAULT now() do Postgres, e devolver um horário calculado no Go
	// divergiria do que realmente foi gravado.
	err = tx.QueryRowContext(ctx,
		`INSERT INTO scenarios (id, slug, nome, descricao, autor_id, estado, versao_atual)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)
		 RETURNING criado_em, atualizado_em`,
		sc.ID, sc.Slug, sc.Nome, sc.Descricao, sc.AutorID, sc.Estado, sc.VersaoAtual,
	).Scan(&sc.CriadoEm, &sc.AtualizadoEm)
	if err != nil {
		return Scenario{}, fmt.Errorf("criar cenário %s: %w", slug, err)
	}

	if _, err := tx.ExecContext(ctx,
		`INSERT INTO scenario_versions (id, scenario_id, versao, yaml, notas, criado_por)
		 VALUES ($1, $2, 1, $3, $4, $5)`,
		newID(), sc.ID, yamlInicial, notas, autorID); err != nil {
		return Scenario{}, fmt.Errorf("gravar primeira versão do cenário %s: %w", slug, err)
	}

	if err := tx.Commit(); err != nil {
		return Scenario{}, fmt.Errorf("confirmar criação do cenário %s: %w", slug, err)
	}
	return sc, nil
}

const scenarioColumns = `SELECT id, slug, nome, descricao, autor_id, estado, versao_atual, criado_em, atualizado_em FROM scenarios`

// GetScenario busca um cenário pelo ID.
func (s *Store) GetScenario(ctx context.Context, id string) (Scenario, error) {
	return scanScenarioRow(s.DB.QueryRowContext(ctx, scenarioColumns+" WHERE id = $1", id))
}

// GetScenarioBySlug busca um cenário pelo slug, que é o nome que ele assume
// no catálogo quando publicado.
func (s *Store) GetScenarioBySlug(ctx context.Context, slug string) (Scenario, error) {
	return scanScenarioRow(s.DB.QueryRowContext(ctx, scenarioColumns+" WHERE slug = $1", slug))
}

// ListScenarios devolve todos os cenários, qualquer estado — visão do
// instrutor.
func (s *Store) ListScenarios(ctx context.Context) ([]Scenario, error) {
	return queryScenarios(ctx, s.DB, scenarioColumns+" ORDER BY atualizado_em DESC")
}

// ListPublishedScenarios devolve só os cenários publicados — é a fonte que o
// catálogo híbrido mescla com os .yml do disco. Rascunho nunca passa por
// aqui, o que já garante que aluno não os vê.
func (s *Store) ListPublishedScenarios(ctx context.Context) ([]Scenario, error) {
	return queryScenarios(ctx, s.DB,
		scenarioColumns+" WHERE estado = $1 ORDER BY slug", ScenarioPublished)
}

// UpdateScenarioMeta atualiza nome e descrição, sem tocar em versão ou
// estado.
func (s *Store) UpdateScenarioMeta(ctx context.Context, id, nome, descricao string) error {
	res, err := s.DB.ExecContext(ctx,
		`UPDATE scenarios SET nome = $1, descricao = $2, atualizado_em = now() WHERE id = $3`,
		nome, descricao, id)
	if err != nil {
		return fmt.Errorf("atualizar cenário %s: %w", id, err)
	}
	return expectOneRow(res, "cenário", id)
}

// AddScenarioVersion grava uma nova versão do YAML. Nunca mexe em
// versao_atual — publicar é o único jeito de trocar o que está no ar, então
// salvar um rascunho nunca afeta quem já está usando a versão publicada.
func (s *Store) AddScenarioVersion(ctx context.Context, scenarioID, yamlBody, notas, criadoPor string) (ScenarioVersion, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return ScenarioVersion{}, fmt.Errorf("iniciar nova versão do cenário %s: %w", scenarioID, err)
	}
	defer tx.Rollback()

	// Trava a linha do cenário até o commit, pra duas gravações concorrentes
	// não calcularem o mesmo número de versão.
	if _, err := tx.ExecContext(ctx, `SELECT id FROM scenarios WHERE id = $1 FOR UPDATE`, scenarioID); err != nil {
		return ScenarioVersion{}, fmt.Errorf("travar cenário %s: %w", scenarioID, err)
	}

	v := ScenarioVersion{
		ID:         newID(),
		ScenarioID: scenarioID,
		Notas:      notas,
		CriadoPor:  criadoPor,
	}
	err = tx.QueryRowContext(ctx,
		`SELECT COALESCE(MAX(versao), 0) + 1 FROM scenario_versions WHERE scenario_id = $1`, scenarioID,
	).Scan(&v.Versao)
	if err != nil {
		return ScenarioVersion{}, fmt.Errorf("calcular próxima versão do cenário %s: %w", scenarioID, err)
	}

	if err := tx.QueryRowContext(ctx,
		`INSERT INTO scenario_versions (id, scenario_id, versao, yaml, notas, criado_por)
		 VALUES ($1, $2, $3, $4, $5, $6)
		 RETURNING criado_em`,
		v.ID, v.ScenarioID, v.Versao, yamlBody, v.Notas, v.CriadoPor,
	).Scan(&v.CriadoEm); err != nil {
		return ScenarioVersion{}, fmt.Errorf("gravar versão do cenário %s: %w", scenarioID, err)
	}

	if _, err := tx.ExecContext(ctx,
		`UPDATE scenarios SET atualizado_em = now() WHERE id = $1`, scenarioID); err != nil {
		return ScenarioVersion{}, fmt.Errorf("atualizar cenário %s: %w", scenarioID, err)
	}

	if err := tx.Commit(); err != nil {
		return ScenarioVersion{}, fmt.Errorf("confirmar versão do cenário %s: %w", scenarioID, err)
	}
	v.YAML = yamlBody
	return v, nil
}

// ListScenarioVersions devolve o histórico, mais recente primeiro.
func (s *Store) ListScenarioVersions(ctx context.Context, scenarioID string) ([]ScenarioVersion, error) {
	rows, err := s.DB.QueryContext(ctx,
		`SELECT id, scenario_id, versao, yaml, notas, criado_por, criado_em
		   FROM scenario_versions WHERE scenario_id = $1 ORDER BY versao DESC`, scenarioID)
	if err != nil {
		return nil, fmt.Errorf("listar versões do cenário %s: %w", scenarioID, err)
	}
	defer rows.Close()

	var out []ScenarioVersion
	for rows.Next() {
		v, err := scanScenarioVersionRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// GetScenarioVersion busca uma versão específica.
func (s *Store) GetScenarioVersion(ctx context.Context, scenarioID string, versao int) (ScenarioVersion, error) {
	row := s.DB.QueryRowContext(ctx,
		`SELECT id, scenario_id, versao, yaml, notas, criado_por, criado_em
		   FROM scenario_versions WHERE scenario_id = $1 AND versao = $2`, scenarioID, versao)
	return scanScenarioVersionSingle(row)
}

// GetLatestScenarioVersion devolve a versão mais recente salva — a que o
// editor deve carregar. Não é necessariamente a publicada: um instrutor pode
// ter rascunhos além do que está no ar.
func (s *Store) GetLatestScenarioVersion(ctx context.Context, scenarioID string) (ScenarioVersion, error) {
	row := s.DB.QueryRowContext(ctx,
		`SELECT id, scenario_id, versao, yaml, notas, criado_por, criado_em
		   FROM scenario_versions WHERE scenario_id = $1 ORDER BY versao DESC LIMIT 1`, scenarioID)
	return scanScenarioVersionSingle(row)
}

// PublishScenario torna uma versão a corrente e o cenário visível no
// catálogo. Também é o mecanismo de rollback: publicar uma versão anterior à
// que está no ar volta atrás sem apagar nada.
func (s *Store) PublishScenario(ctx context.Context, id string, versao int) error {
	var exists bool
	err := s.DB.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM scenario_versions WHERE scenario_id = $1 AND versao = $2)`,
		id, versao).Scan(&exists)
	if err != nil {
		return fmt.Errorf("confirmar versão %d do cenário %s: %w", versao, id, err)
	}
	if !exists {
		return ErrNotFound
	}

	res, err := s.DB.ExecContext(ctx,
		`UPDATE scenarios SET estado = $1, versao_atual = $2, atualizado_em = now() WHERE id = $3`,
		ScenarioPublished, versao, id)
	if err != nil {
		return fmt.Errorf("publicar cenário %s: %w", id, err)
	}
	return expectOneRow(res, "cenário", id)
}

// ArchiveScenario tira o cenário do catálogo sem apagar suas versões. Não
// mexe em versao_atual: arquivar e depois publicar de novo retoma de onde
// parou.
func (s *Store) ArchiveScenario(ctx context.Context, id string) error {
	res, err := s.DB.ExecContext(ctx,
		`UPDATE scenarios SET estado = $1, atualizado_em = now() WHERE id = $2`,
		ScenarioArchived, id)
	if err != nil {
		return fmt.Errorf("arquivar cenário %s: %w", id, err)
	}
	return expectOneRow(res, "cenário", id)
}

func queryScenarios(ctx context.Context, db *sql.DB, query string, args ...any) ([]Scenario, error) {
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("listar cenários: %w", err)
	}
	defer rows.Close()

	var out []Scenario
	for rows.Next() {
		sc, err := scanScenario(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, sc)
	}
	return out, rows.Err()
}

func scanScenario(row scanner) (Scenario, error) {
	var sc Scenario
	err := row.Scan(&sc.ID, &sc.Slug, &sc.Nome, &sc.Descricao, &sc.AutorID,
		&sc.Estado, &sc.VersaoAtual, &sc.CriadoEm, &sc.AtualizadoEm)
	if err != nil {
		return Scenario{}, fmt.Errorf("ler cenário: %w", err)
	}
	return sc, nil
}

func scanScenarioRow(row *sql.Row) (Scenario, error) {
	sc, err := scanScenario(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Scenario{}, ErrNotFound
	}
	return sc, err
}

func scanScenarioVersion(row scanner) (ScenarioVersion, error) {
	var v ScenarioVersion
	err := row.Scan(&v.ID, &v.ScenarioID, &v.Versao, &v.YAML, &v.Notas, &v.CriadoPor, &v.CriadoEm)
	if err != nil {
		return ScenarioVersion{}, fmt.Errorf("ler versão de cenário: %w", err)
	}
	return v, nil
}

func scanScenarioVersionRow(row scanner) (ScenarioVersion, error) {
	return scanScenarioVersion(row)
}

func scanScenarioVersionSingle(row *sql.Row) (ScenarioVersion, error) {
	v, err := scanScenarioVersion(row)
	if errors.Is(err, sql.ErrNoRows) {
		return ScenarioVersion{}, ErrNotFound
	}
	return v, err
}
