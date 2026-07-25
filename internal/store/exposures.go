package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// Modos de exposição.
const (
	ExposeHTTP    = "http"    // roteado pelo Traefik, sem consumir porta de host
	ExposeSidecar = "sidecar" // proxy socat publicando uma porta de host
	ExposeNative  = "native"  // binding nativo, obtido recriando o container
)

// Exposure é um serviço publicado a partir de um lab.
type Exposure struct {
	ID        string
	LabID     string
	Slug      string
	Node      string
	Port      int
	Mode      string
	Subdomain string
	HostPort  int
	ProxyID   string
	CreatedBy string
	CreatedAt time.Time
}

// CreateExposure registra uma exposição.
func (s *Store) CreateExposure(ctx context.Context, e Exposure) (string, error) {
	if e.ID == "" {
		e.ID = newID()
	}

	_, err := s.DB.ExecContext(ctx,
		`INSERT INTO exposures (id, lab_id, slug, node, port, mode, subdomain, host_port, proxy_id, created_by)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
		e.ID, e.LabID, e.Slug, e.Node, e.Port, e.Mode,
		nullable(e.Subdomain), nullableInt(e.HostPort), nullable(e.ProxyID), e.CreatedBy)
	if err != nil {
		return "", fmt.Errorf("registrar exposição de %s:%d: %w", e.Node, e.Port, err)
	}
	return e.ID, nil
}

// GetExposure busca uma exposição pelo ID.
func (s *Store) GetExposure(ctx context.Context, id string) (Exposure, error) {
	row := s.DB.QueryRowContext(ctx, exposureColumns+" WHERE id = $1", id)
	return scanExposure(row)
}

// ListExposures devolve as exposições de um lab.
func (s *Store) ListExposures(ctx context.Context, labID string) ([]Exposure, error) {
	return s.queryExposures(ctx, exposureColumns+" WHERE lab_id = $1 ORDER BY node, port", labID)
}

// ListAllExposures devolve as exposições de labs ainda ativos. É o que
// alimenta a regeneração da configuração do Traefik na subida do serviço.
func (s *Store) ListAllExposures(ctx context.Context) ([]Exposure, error) {
	return s.queryExposures(ctx,
		`SELECT e.id, e.lab_id, e.slug, e.node, e.port, e.mode, e.subdomain, e.host_port,
		        e.proxy_id, e.created_by, e.created_at
		   FROM exposures e
		   JOIN labs l ON l.id = e.lab_id
		  WHERE l.destroyed_at IS NULL
		  ORDER BY e.slug, e.node, e.port`)
}

// DeleteExposure remove o registro de uma exposição.
func (s *Store) DeleteExposure(ctx context.Context, id string) error {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM exposures WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("remover exposição %s: %w", id, err)
	}
	return expectOneRow(res, "exposição", id)
}

// DeleteLabExposures remove todas as exposições de um lab, usado na
// destruição.
func (s *Store) DeleteLabExposures(ctx context.Context, labID string) error {
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM exposures WHERE lab_id = $1`, labID); err != nil {
		return fmt.Errorf("remover exposições do lab %s: %w", labID, err)
	}
	return nil
}

// UsedHostPorts devolve as portas de host já alocadas, para escolher a
// próxima livre.
func (s *Store) UsedHostPorts(ctx context.Context) (map[int]bool, error) {
	rows, err := s.DB.QueryContext(ctx,
		`SELECT host_port FROM exposures WHERE host_port IS NOT NULL`)
	if err != nil {
		return nil, fmt.Errorf("listar portas em uso: %w", err)
	}
	defer rows.Close()

	used := map[int]bool{}
	for rows.Next() {
		var p int
		if err := rows.Scan(&p); err != nil {
			return nil, fmt.Errorf("ler porta em uso: %w", err)
		}
		used[p] = true
	}
	return used, rows.Err()
}

const exposureColumns = `SELECT id, lab_id, slug, node, port, mode, subdomain, host_port, proxy_id, created_by, created_at FROM exposures`

func (s *Store) queryExposures(ctx context.Context, query string, args ...any) ([]Exposure, error) {
	rows, err := s.DB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("listar exposições: %w", err)
	}
	defer rows.Close()

	var out []Exposure
	for rows.Next() {
		e, err := scanExposureRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

type scanner interface {
	Scan(dest ...any) error
}

func scanExposure(row *sql.Row) (Exposure, error) {
	e, err := scanExposureRow(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Exposure{}, ErrNotFound
	}
	return e, err
}

func scanExposureRow(row scanner) (Exposure, error) {
	var e Exposure
	var subdomain, proxyID sql.NullString
	var hostPort sql.NullInt64

	err := row.Scan(&e.ID, &e.LabID, &e.Slug, &e.Node, &e.Port, &e.Mode,
		&subdomain, &hostPort, &proxyID, &e.CreatedBy, &e.CreatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Exposure{}, err
		}
		return Exposure{}, fmt.Errorf("ler exposição: %w", err)
	}

	e.Subdomain = subdomain.String
	e.HostPort = int(hostPort.Int64)
	e.ProxyID = proxyID.String
	return e, nil
}

func nullableInt(n int) any {
	if n == 0 {
		return nil
	}
	return n
}
