package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// Capture é o registro de uma captura de tráfego de um nó (fase 7). O pcap
// em si vive no filesystem do container de captura (ContainerID), não aqui
// — ele é o armazenamento até o lab ser destruído.
type Capture struct {
	ID          string
	LabID       string
	Node        string
	ContainerID string
	StartedAt   time.Time
	// StoppedAt fica zerado enquanto a captura ainda está rodando.
	StoppedAt time.Time
	CreatedBy string
}

// Running informa se a captura ainda não foi parada.
func (c Capture) Running() bool { return c.StoppedAt.IsZero() }

// CreateCapture registra uma captura recém-iniciada. RETURNING em vez de
// preencher started_at à mão: é uma coluna DEFAULT now() do Postgres, e
// devolver um horário calculado no Go divergiria do que foi gravado de
// verdade.
func (s *Store) CreateCapture(ctx context.Context, c Capture) (Capture, error) {
	if c.ID == "" {
		c.ID = newID()
	}
	err := s.DB.QueryRowContext(ctx,
		`INSERT INTO captures (id, lab_id, node, container_id, created_by)
		 VALUES ($1, $2, $3, $4, $5)
		 RETURNING started_at`,
		c.ID, c.LabID, c.Node, c.ContainerID, c.CreatedBy,
	).Scan(&c.StartedAt)
	if err != nil {
		return Capture{}, fmt.Errorf("registrar captura do nó %s: %w", c.Node, err)
	}
	return c, nil
}

// GetCapture busca uma captura pelo ID.
func (s *Store) GetCapture(ctx context.Context, id string) (Capture, error) {
	row := s.DB.QueryRowContext(ctx, captureColumns+" WHERE id = $1", id)
	return scanCapture(row)
}

// ListCaptures devolve as capturas de um lab, mais recente primeiro.
func (s *Store) ListCaptures(ctx context.Context, labID string) ([]Capture, error) {
	rows, err := s.DB.QueryContext(ctx, captureColumns+" WHERE lab_id = $1 ORDER BY started_at DESC", labID)
	if err != nil {
		return nil, fmt.Errorf("listar capturas do lab %s: %w", labID, err)
	}
	defer rows.Close()

	var out []Capture
	for rows.Next() {
		c, err := scanCaptureRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// StopCapture marca a captura como parada. Idempotente: chamar de novo numa
// já parada, ou numa que não existe, não é erro — o timer automático e um
// clique manual podem correr em paralelo.
func (s *Store) StopCapture(ctx context.Context, id string) error {
	if _, err := s.DB.ExecContext(ctx,
		`UPDATE captures SET stopped_at = now() WHERE id = $1 AND stopped_at IS NULL`, id); err != nil {
		return fmt.Errorf("parar captura %s: %w", id, err)
	}
	return nil
}

const captureColumns = `SELECT id, lab_id, node, container_id, started_at, stopped_at, created_by FROM captures`

func scanCapture(row *sql.Row) (Capture, error) {
	c, err := scanCaptureRow(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Capture{}, ErrNotFound
	}
	return c, err
}

func scanCaptureRow(row scanner) (Capture, error) {
	var c Capture
	var stopped sql.NullTime

	err := row.Scan(&c.ID, &c.LabID, &c.Node, &c.ContainerID, &c.StartedAt, &stopped, &c.CreatedBy)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Capture{}, err
		}
		return Capture{}, fmt.Errorf("ler captura: %w", err)
	}

	c.StoppedAt = stopped.Time
	return c, nil
}
