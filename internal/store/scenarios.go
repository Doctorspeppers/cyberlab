package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// Scenario é o metadado de um bundle de cenário enviado por um instrutor. O
// conteúdo em si vive no MinIO, em ChaveObjeto.
type Scenario struct {
	ID           string
	Nome         string
	Versao       string
	AutorID      string
	ChaveObjeto  string
	TamanhoBytes int64
	SHA256       string
	CriadoEm     time.Time
}

// CreateScenario registra o metadado de um upload já concluído. Chamar isto
// antes do objeto estar de fato gravado no MinIO deixaria um registro
// apontando para nada.
func (s *Store) CreateScenario(ctx context.Context, sc Scenario) (string, error) {
	if sc.ID == "" {
		sc.ID = newID()
	}

	_, err := s.DB.ExecContext(ctx,
		`INSERT INTO scenarios (id, nome, versao, autor_id, chave_objeto, tamanho_bytes, sha256)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		sc.ID, sc.Nome, sc.Versao, sc.AutorID, sc.ChaveObjeto, sc.TamanhoBytes, sc.SHA256)
	if err != nil {
		return "", fmt.Errorf("registrar cenário: %w", err)
	}
	return sc.ID, nil
}

// GetScenario busca um cenário pelo ID.
func (s *Store) GetScenario(ctx context.Context, id string) (Scenario, error) {
	row := s.DB.QueryRowContext(ctx,
		`SELECT id, nome, versao, autor_id, chave_objeto, tamanho_bytes, sha256, criado_em
		   FROM scenarios WHERE id = $1`, id)
	return scanScenario(row)
}

// ListScenarios devolve os cenários cadastrados, mais recentes primeiro.
func (s *Store) ListScenarios(ctx context.Context) ([]Scenario, error) {
	rows, err := s.DB.QueryContext(ctx,
		`SELECT id, nome, versao, autor_id, chave_objeto, tamanho_bytes, sha256, criado_em
		   FROM scenarios ORDER BY criado_em DESC`)
	if err != nil {
		return nil, fmt.Errorf("listar cenários: %w", err)
	}
	defer rows.Close()

	var out []Scenario
	for rows.Next() {
		var sc Scenario
		if err := rows.Scan(&sc.ID, &sc.Nome, &sc.Versao, &sc.AutorID, &sc.ChaveObjeto,
			&sc.TamanhoBytes, &sc.SHA256, &sc.CriadoEm); err != nil {
			return nil, fmt.Errorf("ler cenário: %w", err)
		}
		out = append(out, sc)
	}
	return out, rows.Err()
}

func scanScenario(row *sql.Row) (Scenario, error) {
	var sc Scenario
	err := row.Scan(&sc.ID, &sc.Nome, &sc.Versao, &sc.AutorID, &sc.ChaveObjeto,
		&sc.TamanhoBytes, &sc.SHA256, &sc.CriadoEm)
	if errors.Is(err, sql.ErrNoRows) {
		return Scenario{}, ErrNotFound
	}
	if err != nil {
		return Scenario{}, fmt.Errorf("consultar cenário: %w", err)
	}
	return sc, nil
}
