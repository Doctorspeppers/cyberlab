package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// Estados possíveis de um lab.
const (
	LabProvisioning = "provisioning"
	LabRunning      = "running"
	LabStopped      = "stopped"
	LabFailed       = "failed"
	LabDestroying   = "destroying"
)

// Tipos de lab. Um lab de teste nasce do editor de cenários (fase 15), a
// partir de um rascunho ainda não publicado — kind existe só pra badge na
// listagem do instrutor; TTL curto e invisibilidade pro aluno já vêm de graça
// do TTLHours baixo e do modelo de posse existente.
const (
	LabKindNormal = "lab"
	LabKindTest   = "test"
)

// Lab é o registro de um lab provisionado. O estado real dos containers e
// redes vive nas labels do Docker; aqui fica só o que não cabe em label.
type Lab struct {
	ID         string
	Slug       string
	OwnerID    string
	Template   string
	Status     string
	Kind       string
	TTLHours   int
	LastSeenAt time.Time
	CreatedAt  time.Time
	// DestroyedAt fica zerado enquanto o lab está ativo.
	DestroyedAt time.Time
}

// Active informa se o lab ainda não foi destruído.
func (l Lab) Active() bool { return l.DestroyedAt.IsZero() }

// CreateLab registra um lab recém-provisionado.
func (s *Store) CreateLab(ctx context.Context, l Lab) error {
	if l.Status == "" {
		l.Status = LabProvisioning
	}
	if l.Kind == "" {
		l.Kind = LabKindNormal
	}
	if l.TTLHours <= 0 {
		l.TTLHours = 8
	}

	_, err := s.DB.ExecContext(ctx,
		`INSERT INTO labs (id, slug, owner_id, template, status, ttl_hours, kind)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		l.ID, l.Slug, l.OwnerID, l.Template, l.Status, l.TTLHours, l.Kind)
	if err != nil {
		return fmt.Errorf("registrar lab %s: %w", l.Slug, err)
	}
	return nil
}

// GetLab busca um lab pelo ID.
func (s *Store) GetLab(ctx context.Context, id string) (Lab, error) {
	return s.scanLab(s.DB.QueryRowContext(ctx, labColumns+" WHERE id = $1", id))
}

// GetLabBySlug busca um lab pelo slug, que é o identificador visível ao aluno.
func (s *Store) GetLabBySlug(ctx context.Context, slug string) (Lab, error) {
	return s.scanLab(s.DB.QueryRowContext(ctx, labColumns+" WHERE slug = $1", slug))
}

// ListActiveLabs devolve os labs ainda não destruídos.
func (s *Store) ListActiveLabs(ctx context.Context) ([]Lab, error) {
	return s.queryLabs(ctx, labColumns+" WHERE destroyed_at IS NULL ORDER BY created_at DESC")
}

// ListLabsByOwner devolve os labs ativos de um usuário.
func (s *Store) ListLabsByOwner(ctx context.Context, ownerID string) ([]Lab, error) {
	return s.queryLabs(ctx,
		labColumns+" WHERE owner_id = $1 AND destroyed_at IS NULL ORDER BY created_at DESC", ownerID)
}

// CountActiveLabsByOwner conta os labs ativos de um usuário, para aplicar a
// quota antes de provisionar mais um.
func (s *Store) CountActiveLabsByOwner(ctx context.Context, ownerID string) (int, error) {
	var n int
	err := s.DB.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM labs WHERE owner_id = $1 AND destroyed_at IS NULL`, ownerID).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("contar labs ativos de %s: %w", ownerID, err)
	}
	return n, nil
}

// ListExpiredLabs devolve os labs ativos cujo TTL já passou. A conta é feita
// no SQL para não depender do fuso do processo.
func (s *Store) ListExpiredLabs(ctx context.Context) ([]Lab, error) {
	return s.queryLabs(ctx, labColumns+
		` WHERE destroyed_at IS NULL
		    AND last_seen_at + make_interval(hours => ttl_hours) < now()
		  ORDER BY last_seen_at`)
}

// UpdateLabStatus muda o estado de um lab.
func (s *Store) UpdateLabStatus(ctx context.Context, id, status string) error {
	res, err := s.DB.ExecContext(ctx, `UPDATE labs SET status = $1 WHERE id = $2`, status, id)
	if err != nil {
		return fmt.Errorf("atualizar estado do lab %s: %w", id, err)
	}
	return expectOneRow(res, "lab", id)
}

// TouchLab renova o carimbo de atividade, adiando a expiração. Deve ser
// chamado quando o aluno abre um terminal ou interage com o lab.
func (s *Store) TouchLab(ctx context.Context, id string) error {
	res, err := s.DB.ExecContext(ctx,
		`UPDATE labs SET last_seen_at = now() WHERE id = $1 AND destroyed_at IS NULL`, id)
	if err != nil {
		return fmt.Errorf("renovar atividade do lab %s: %w", id, err)
	}
	return expectOneRow(res, "lab", id)
}

// MarkDestroyed encerra o registro de um lab. É idempotente: marcar duas vezes
// não é erro, já que a destruição pode ser reprocessada.
func (s *Store) MarkDestroyed(ctx context.Context, id string) error {
	_, err := s.DB.ExecContext(ctx,
		`UPDATE labs SET destroyed_at = now(), status = $1
		 WHERE id = $2 AND destroyed_at IS NULL`, LabStopped, id)
	if err != nil {
		return fmt.Errorf("marcar lab %s como destruído: %w", id, err)
	}
	return nil
}

const labColumns = `SELECT id, slug, owner_id, template, status, ttl_hours, kind, last_seen_at, created_at, destroyed_at FROM labs`

func (s *Store) queryLabs(ctx context.Context, query string, args ...any) ([]Lab, error) {
	rows, err := s.DB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("listar labs: %w", err)
	}
	defer rows.Close()

	var out []Lab
	for rows.Next() {
		var l Lab
		var destroyed sql.NullTime
		if err := rows.Scan(&l.ID, &l.Slug, &l.OwnerID, &l.Template, &l.Status,
			&l.TTLHours, &l.Kind, &l.LastSeenAt, &l.CreatedAt, &destroyed); err != nil {
			return nil, fmt.Errorf("ler lab: %w", err)
		}
		l.DestroyedAt = destroyed.Time
		out = append(out, l)
	}
	return out, rows.Err()
}

func (s *Store) scanLab(row *sql.Row) (Lab, error) {
	var l Lab
	var destroyed sql.NullTime

	err := row.Scan(&l.ID, &l.Slug, &l.OwnerID, &l.Template, &l.Status,
		&l.TTLHours, &l.Kind, &l.LastSeenAt, &l.CreatedAt, &destroyed)
	if errors.Is(err, sql.ErrNoRows) {
		return Lab{}, ErrNotFound
	}
	if err != nil {
		return Lab{}, fmt.Errorf("ler lab: %w", err)
	}

	l.DestroyedAt = destroyed.Time
	return l, nil
}
