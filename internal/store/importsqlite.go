package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"time"
)

// SQLiteImport relata o que a migração trouxe.
type SQLiteImport struct {
	Users     int
	SSHKeys   int
	Invites   int
	Ignorados int
}

// ImportFromSQLite traz contas, chaves SSH e convites do banco SQLite antigo.
//
// Não traz labs: o estado real deles está nas labels do Docker, e o registro é
// só metadado com carimbo de tempo. Recriá-lo do zero é mais honesto que
// importar linhas apontando para containers que talvez já não existam.
//
// É idempotente — registro que já existe no destino é pulado, não sobrescrito.
// Isso permite rodar de novo se algo falhar no meio, que é exatamente quando a
// gente mais precisa rodar de novo.
func (s *Store) ImportFromSQLite(ctx context.Context, path string, open func(string) (*sql.DB, error)) (SQLiteImport, error) {
	var rep SQLiteImport

	if _, err := os.Stat(path); err != nil {
		return rep, fmt.Errorf("banco SQLite %s não encontrado: %w", path, err)
	}

	old, err := open(path)
	if err != nil {
		return rep, fmt.Errorf("abrir SQLite %s: %w", path, err)
	}
	defer old.Close()

	if err := old.PingContext(ctx); err != nil {
		return rep, fmt.Errorf("ler SQLite %s: %w", path, err)
	}

	if rep.Users, rep.Ignorados, err = s.importUsers(ctx, old); err != nil {
		return rep, err
	}
	if rep.SSHKeys, err = s.importKeys(ctx, old); err != nil {
		return rep, err
	}
	if rep.Invites, err = s.importInvites(ctx, old); err != nil {
		return rep, err
	}

	return rep, nil
}

func (s *Store) importUsers(ctx context.Context, old *sql.DB) (imported, skipped int, err error) {
	rows, err := old.QueryContext(ctx,
		`SELECT id, email, display_name, password_hash, role, max_labs, disabled_at, created_at FROM users`)
	if err != nil {
		return 0, 0, fmt.Errorf("ler usuários do SQLite: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var id, email, name, role string
		var hash, disabled, created sql.NullString
		var maxLabs int

		if err := rows.Scan(&id, &email, &name, &hash, &role, &maxLabs, &disabled, &created); err != nil {
			return imported, skipped, fmt.Errorf("ler usuário: %w", err)
		}

		res, err := s.DB.ExecContext(ctx,
			`INSERT INTO users (id, email, display_name, password_hash, role, max_labs, disabled_at, created_at)
			 VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			 ON CONFLICT (email) DO NOTHING`,
			id, email, name, nullable(hash.String), role, maxLabs,
			nullableTime(parseSQLiteTime(disabled.String)), parseSQLiteTimeOr(created.String, time.Now()))
		if err != nil {
			return imported, skipped, fmt.Errorf("inserir usuário %s: %w", email, err)
		}
		if n, _ := res.RowsAffected(); n == 0 {
			skipped++
		} else {
			imported++
		}
	}
	return imported, skipped, rows.Err()
}

func (s *Store) importKeys(ctx context.Context, old *sql.DB) (int, error) {
	rows, err := old.QueryContext(ctx,
		`SELECT id, user_id, label, public_key, fingerprint, created_at FROM ssh_keys`)
	if err != nil {
		// Banco antigo sem a tabela não é erro: pode ser anterior à fase 2.
		return 0, nil
	}
	defer rows.Close()

	n := 0
	for rows.Next() {
		var id, userID, label, pub, fp string
		var created sql.NullString
		if err := rows.Scan(&id, &userID, &label, &pub, &fp, &created); err != nil {
			return n, fmt.Errorf("ler chave SSH: %w", err)
		}

		res, err := s.DB.ExecContext(ctx,
			`INSERT INTO ssh_keys (id, user_id, label, public_key, fingerprint, created_at)
			 VALUES ($1, $2, $3, $4, $5, $6)
			 ON CONFLICT (fingerprint) DO NOTHING`,
			id, userID, label, pub, fp, parseSQLiteTimeOr(created.String, time.Now()))
		if err != nil {
			// Chave de um usuário que não veio junto: registra e segue, em vez
			// de abortar a migração inteira por causa de uma linha órfã.
			if errors.Is(err, sql.ErrNoRows) {
				continue
			}
			return n, fmt.Errorf("inserir chave %s: %w", fp, err)
		}
		if a, _ := res.RowsAffected(); a > 0 {
			n++
		}
	}
	return n, rows.Err()
}

func (s *Store) importInvites(ctx context.Context, old *sql.DB) (int, error) {
	rows, err := old.QueryContext(ctx,
		`SELECT token, email, role, created_by, expires_at, accepted_at, accepted_by, created_at
		   FROM invites WHERE accepted_at IS NULL`)
	if err != nil {
		return 0, nil
	}
	defer rows.Close()

	n := 0
	for rows.Next() {
		var token, email, role, createdBy string
		var expires, accepted, acceptedBy, created sql.NullString
		if err := rows.Scan(&token, &email, &role, &createdBy, &expires, &accepted, &acceptedBy, &created); err != nil {
			return n, fmt.Errorf("ler convite: %w", err)
		}

		res, err := s.DB.ExecContext(ctx,
			`INSERT INTO invites (token, email, role, created_by, expires_at, created_at)
			 VALUES ($1, $2, $3, $4, $5, $6)
			 ON CONFLICT (token) DO NOTHING`,
			token, email, role, createdBy,
			parseSQLiteTimeOr(expires.String, time.Now().Add(24*time.Hour)),
			parseSQLiteTimeOr(created.String, time.Now()))
		if err != nil {
			return n, fmt.Errorf("inserir convite de %s: %w", email, err)
		}
		if a, _ := res.RowsAffected(); a > 0 {
			n++
		}
	}
	return n, rows.Err()
}

// parseSQLiteTime lê o formato que o SQLite gravava com datetime('now').
func parseSQLiteTime(s string) time.Time {
	if s == "" {
		return time.Time{}
	}
	for _, layout := range []string{"2006-01-02 15:04:05", time.RFC3339} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC()
		}
	}
	return time.Time{}
}

func parseSQLiteTimeOr(s string, fallback time.Time) time.Time {
	if t := parseSQLiteTime(s); !t.IsZero() {
		return t
	}
	return fallback
}

func nullableTime(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t
}
