// Package store abre o banco PostgreSQL e mantém o schema em dia.
//
// As migrations são embutidas no binário: o cyberlabd sobe num host sem
// ferramenta de migração instalada e ainda assim garante o schema correto.
package store

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"sort"
	"strings"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib" // driver database/sql sobre o pgx
)

//go:embed migrations/*.sql
var migrationFS embed.FS

// Store embrulha a conexão com o banco.
type Store struct {
	DB *sql.DB
}

// connectTimeout é quanto esperamos o banco aceitar conexões na subida.
//
// Não é generoso à toa: num compose, o cyberlabd sobe junto com o Postgres e
// costuma chegar primeiro. Falhar de imediato faria o container reiniciar em
// laço até o banco abrir, poluindo o log com um erro que não é erro.
const connectTimeout = 60 * time.Second

// Open conecta ao Postgres, espera ele aceitar conexões e aplica as migrations
// pendentes.
func Open(ctx context.Context, dsn string) (*Store, error) {
	if dsn == "" {
		return nil, fmt.Errorf("DSN do banco não informado (CYBERLAB_DB)")
	}

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, fmt.Errorf("abrir conexão com o banco: %w", err)
	}

	// A carga é modesta — dezenas de alunos —, e um teto baixo evita esgotar
	// as conexões do Postgres com dois processos falando com ele.
	db.SetMaxOpenConns(20)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(time.Hour)

	if err := waitForDB(ctx, db); err != nil {
		db.Close()
		return nil, err
	}

	s := &Store{DB: db}
	if err := s.migrate(ctx); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

// waitForDB tenta conectar até o banco responder ou o prazo acabar.
func waitForDB(ctx context.Context, db *sql.DB) error {
	deadline := time.Now().Add(connectTimeout)
	var last error

	for {
		pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		last = db.PingContext(pingCtx)
		cancel()

		if last == nil {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("banco não respondeu em %s: %w", connectTimeout, last)
		}

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second):
		}
	}
}

// Close fecha a conexão.
func (s *Store) Close() error { return s.DB.Close() }

// Health confirma que o banco responde. Usado pelo /healthz.
func (s *Store) Health(ctx context.Context) error {
	var one int
	if err := s.DB.QueryRowContext(ctx, "SELECT 1").Scan(&one); err != nil {
		return fmt.Errorf("banco não responde: %w", err)
	}
	return nil
}

// migrate aplica, em ordem lexical, as migrations ainda não registradas.
//
// Cada uma roda dentro de uma transação junto com o próprio registro, então
// uma falha no meio não deixa o schema num estado parcial. No Postgres isso
// vale inclusive para DDL, ao contrário de outros bancos.
func (s *Store) migrate(ctx context.Context) error {
	const createTable = `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			name       TEXT PRIMARY KEY,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
		)`
	if _, err := s.DB.ExecContext(ctx, createTable); err != nil {
		return fmt.Errorf("criar tabela de controle de migrations: %w", err)
	}

	// Um lock consultivo impede que duas instâncias subindo ao mesmo tempo
	// apliquem a mesma migration em paralelo — o cyberlabd e o bastion sobem
	// juntos no compose.
	if _, err := s.DB.ExecContext(ctx, `SELECT pg_advisory_lock(4132025)`); err != nil {
		return fmt.Errorf("obter lock de migração: %w", err)
	}
	defer func() {
		_, _ = s.DB.ExecContext(context.WithoutCancel(ctx), `SELECT pg_advisory_unlock(4132025)`)
	}()

	applied, err := s.appliedMigrations(ctx)
	if err != nil {
		return err
	}

	names, err := migrationNames()
	if err != nil {
		return err
	}

	for _, name := range names {
		if applied[name] {
			continue
		}
		body, err := migrationFS.ReadFile("migrations/" + name)
		if err != nil {
			return fmt.Errorf("ler migration %s: %w", name, err)
		}
		if err := s.applyOne(ctx, name, string(body)); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) applyOne(ctx context.Context, name, body string) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("iniciar transação da migration %s: %w", name, err)
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, body); err != nil {
		return fmt.Errorf("aplicar migration %s: %w", name, err)
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO schema_migrations (name) VALUES ($1)", name); err != nil {
		return fmt.Errorf("registrar migration %s: %w", name, err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("confirmar migration %s: %w", name, err)
	}
	return nil
}

func (s *Store) appliedMigrations(ctx context.Context) (map[string]bool, error) {
	rows, err := s.DB.QueryContext(ctx, "SELECT name FROM schema_migrations")
	if err != nil {
		return nil, fmt.Errorf("listar migrations aplicadas: %w", err)
	}
	defer rows.Close()

	applied := make(map[string]bool)
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, fmt.Errorf("ler migration aplicada: %w", err)
		}
		applied[name] = true
	}
	return applied, rows.Err()
}

func migrationNames() ([]string, error) {
	entries, err := fs.ReadDir(migrationFS, "migrations")
	if err != nil {
		return nil, fmt.Errorf("listar migrations embutidas: %w", err)
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".sql") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	return names, nil
}
