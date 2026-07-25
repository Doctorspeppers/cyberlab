package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// SSHKey é uma chave pública cadastrada por um usuário. O bastion resolve
// quem está conectando pela impressão digital.
type SSHKey struct {
	ID          string
	UserID      string
	Label       string
	PublicKey   string
	Fingerprint string
	CreatedAt   time.Time
}

// AddSSHKey cadastra uma chave. A impressão digital é única no sistema
// inteiro: duas contas com a mesma chave tornariam a identidade do bastion
// ambígua.
func (s *Store) AddSSHKey(ctx context.Context, k SSHKey) (string, error) {
	if k.ID == "" {
		k.ID = newID()
	}
	if k.Label == "" {
		k.Label = "sem rótulo"
	}

	_, err := s.DB.ExecContext(ctx,
		`INSERT INTO ssh_keys (id, user_id, label, public_key, fingerprint) VALUES ($1, $2, $3, $4, $5)`,
		k.ID, k.UserID, k.Label, k.PublicKey, k.Fingerprint)
	if err != nil {
		return "", fmt.Errorf("cadastrar chave SSH: %w", err)
	}
	return k.ID, nil
}

// ListSSHKeys devolve as chaves de um usuário.
func (s *Store) ListSSHKeys(ctx context.Context, userID string) ([]SSHKey, error) {
	rows, err := s.DB.QueryContext(ctx,
		`SELECT id, user_id, label, public_key, fingerprint, created_at
		   FROM ssh_keys WHERE user_id = $1 ORDER BY created_at`, userID)
	if err != nil {
		return nil, fmt.Errorf("listar chaves SSH: %w", err)
	}
	defer rows.Close()

	var out []SSHKey
	for rows.Next() {
		var k SSHKey
		if err := rows.Scan(&k.ID, &k.UserID, &k.Label, &k.PublicKey, &k.Fingerprint, &k.CreatedAt); err != nil {
			return nil, fmt.Errorf("ler chave SSH: %w", err)
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

// DeleteSSHKey remove uma chave, confirmando que ela pertence ao usuário. Sem
// essa checagem, saber o ID de uma chave bastaria para apagar a de outra
// pessoa.
func (s *Store) DeleteSSHKey(ctx context.Context, userID, keyID string) error {
	res, err := s.DB.ExecContext(ctx,
		`DELETE FROM ssh_keys WHERE id = $1 AND user_id = $2`, keyID, userID)
	if err != nil {
		return fmt.Errorf("remover chave SSH: %w", err)
	}
	return expectOneRow(res, "chave SSH", keyID)
}

// UserByFingerprint resolve o dono de uma chave. É o caminho de autenticação
// do bastion SSH.
func (s *Store) UserByFingerprint(ctx context.Context, fingerprint string) (User, error) {
	row := s.DB.QueryRowContext(ctx,
		`SELECT u.id, u.email, u.display_name, u.password_hash, u.role, u.max_labs, u.disabled_at, u.created_at
		   FROM ssh_keys k
		   JOIN users u ON u.id = k.user_id
		  WHERE k.fingerprint = $1`, fingerprint)

	u, err := s.scanUser(row)
	if err != nil {
		return User{}, err
	}
	if u.Disabled {
		return User{}, ErrNotFound
	}
	return u, nil
}

// SSHKeyExists informa se uma impressão digital já está cadastrada.
func (s *Store) SSHKeyExists(ctx context.Context, fingerprint string) (bool, error) {
	var id string
	err := s.DB.QueryRowContext(ctx, `SELECT id FROM ssh_keys WHERE fingerprint = $1`, fingerprint).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("consultar chave SSH: %w", err)
	}
	return true, nil
}
