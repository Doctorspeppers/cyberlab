package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// ScenarioUpload é o metadado de um bundle enviado por um instrutor via
// /api/uploads. O conteúdo em si vive no MinIO, em ChaveObjeto. Não é o
// catálogo de cenários (veja scenario_catalog.go) — é só o registro de um
// arquivo que subiu, sem estado nem versionamento de template.
type ScenarioUpload struct {
	ID           string
	Nome         string
	Versao       string
	AutorID      string
	ChaveObjeto  string
	TamanhoBytes int64
	SHA256       string
	CriadoEm     time.Time
}

// CreateScenarioUpload registra o metadado de um upload já concluído. Chamar
// isto antes do objeto estar de fato gravado no MinIO deixaria um registro
// apontando para nada.
func (s *Store) CreateScenarioUpload(ctx context.Context, sc ScenarioUpload) (string, error) {
	if sc.ID == "" {
		sc.ID = newID()
	}

	_, err := s.DB.ExecContext(ctx,
		`INSERT INTO scenario_uploads (id, nome, versao, autor_id, chave_objeto, tamanho_bytes, sha256)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		sc.ID, sc.Nome, sc.Versao, sc.AutorID, sc.ChaveObjeto, sc.TamanhoBytes, sc.SHA256)
	if err != nil {
		return "", fmt.Errorf("registrar upload: %w", err)
	}
	return sc.ID, nil
}

// GetScenarioUpload busca um upload pelo ID.
func (s *Store) GetScenarioUpload(ctx context.Context, id string) (ScenarioUpload, error) {
	row := s.DB.QueryRowContext(ctx,
		`SELECT id, nome, versao, autor_id, chave_objeto, tamanho_bytes, sha256, criado_em
		   FROM scenario_uploads WHERE id = $1`, id)
	return scanScenarioUpload(row)
}

// ListScenarioUploads devolve os uploads cadastrados, mais recentes primeiro.
func (s *Store) ListScenarioUploads(ctx context.Context) ([]ScenarioUpload, error) {
	rows, err := s.DB.QueryContext(ctx,
		`SELECT id, nome, versao, autor_id, chave_objeto, tamanho_bytes, sha256, criado_em
		   FROM scenario_uploads ORDER BY criado_em DESC`)
	if err != nil {
		return nil, fmt.Errorf("listar uploads: %w", err)
	}
	defer rows.Close()

	var out []ScenarioUpload
	for rows.Next() {
		var sc ScenarioUpload
		if err := rows.Scan(&sc.ID, &sc.Nome, &sc.Versao, &sc.AutorID, &sc.ChaveObjeto,
			&sc.TamanhoBytes, &sc.SHA256, &sc.CriadoEm); err != nil {
			return nil, fmt.Errorf("ler upload: %w", err)
		}
		out = append(out, sc)
	}
	return out, rows.Err()
}

func scanScenarioUpload(row *sql.Row) (ScenarioUpload, error) {
	var sc ScenarioUpload
	err := row.Scan(&sc.ID, &sc.Nome, &sc.Versao, &sc.AutorID, &sc.ChaveObjeto,
		&sc.TamanhoBytes, &sc.SHA256, &sc.CriadoEm)
	if errors.Is(err, sql.ErrNoRows) {
		return ScenarioUpload{}, ErrNotFound
	}
	if err != nil {
		return ScenarioUpload{}, fmt.Errorf("consultar upload: %w", err)
	}
	return sc, nil
}
