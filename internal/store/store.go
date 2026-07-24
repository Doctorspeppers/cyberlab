// Package store abre o banco SQLite e mantém o schema em dia.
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
	"os"
	"path/filepath"
	"sort"
	"strings"

	_ "modernc.org/sqlite" // driver em Go puro — mantém o binário estático
)

//go:embed migrations/*.sql
var migrationFS embed.FS

// Store embrulha a conexão com o banco.
type Store struct {
	DB *sql.DB
}

// Open abre (ou cria) o banco em path, aplica os PRAGMAs e roda as migrations
// pendentes. O diretório do arquivo é criado se não existir.
func Open(ctx context.Context, path string) (*Store, error) {
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o750); err != nil {
			return nil, fmt.Errorf("criar diretório do banco %s: %w", dir, err)
		}
	}

	// WAL permite leitura concorrente com escrita, que é o padrão de acesso
	// do painel; busy_timeout evita "database is locked" sob concorrência.
	dsn := path + "?_pragma=journal_mode(WAL)" +
		"&_pragma=busy_timeout(5000)" +
		"&_pragma=foreign_keys(ON)" +
		"&_pragma=synchronous(NORMAL)"

	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("abrir banco %s: %w", path, err)
	}

	// SQLite não ganha nada com muitas conexões de escrita; limitar evita
	// contenção desnecessária.
	db.SetMaxOpenConns(4)
	db.SetMaxIdleConns(4)

	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("conectar ao banco %s: %w", path, err)
	}

	s := &Store{DB: db}
	if err := s.migrate(ctx); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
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
// Cada uma roda dentro de uma transação junto com o próprio registro, então
// uma falha no meio não deixa o schema num estado parcial.
func (s *Store) migrate(ctx context.Context) error {
	const createTable = `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			name       TEXT PRIMARY KEY,
			applied_at TEXT NOT NULL DEFAULT (datetime('now'))
		)`
	if _, err := s.DB.ExecContext(ctx, createTable); err != nil {
		return fmt.Errorf("criar tabela de controle de migrations: %w", err)
	}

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
	if _, err := tx.ExecContext(ctx, "INSERT INTO schema_migrations (name) VALUES (?)", name); err != nil {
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
