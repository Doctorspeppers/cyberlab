package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// ErrNotFound é devolvido quando um registro procurado não existe.
var ErrNotFound = errors.New("registro não encontrado")

// Papéis possíveis.
const (
	RoleInstructor = "instructor"
	RoleStudent    = "student"
)

// User é uma conta da plataforma.
type User struct {
	ID           string
	Email        string
	DisplayName  string
	PasswordHash string // vazio até o convite ser aceito
	Role         string
	MaxLabs      int
	Disabled     bool
	CreatedAt    time.Time
}

// IsInstructor informa se a conta tem permissão total.
func (u User) IsInstructor() bool { return u.Role == RoleInstructor }

// CreateUser insere uma conta e devolve o ID gerado.
func (s *Store) CreateUser(ctx context.Context, u User) (string, error) {
	if u.ID == "" {
		u.ID = uuid.NewString()
	}
	if u.Role != RoleInstructor && u.Role != RoleStudent {
		return "", fmt.Errorf("papel %q inválido: use %q ou %q", u.Role, RoleInstructor, RoleStudent)
	}
	if u.MaxLabs <= 0 {
		u.MaxLabs = 2
	}

	_, err := s.DB.ExecContext(ctx,
		`INSERT INTO users (id, email, display_name, password_hash, role, max_labs)
		 VALUES ($1, $2, $3, $4, $5, $6)`,
		u.ID, u.Email, u.DisplayName, nullable(u.PasswordHash), u.Role, u.MaxLabs)
	if err != nil {
		return "", fmt.Errorf("criar usuário %s: %w", u.Email, err)
	}
	return u.ID, nil
}

// GetUser busca uma conta pelo ID.
func (s *Store) GetUser(ctx context.Context, id string) (User, error) {
	return s.scanUser(s.DB.QueryRowContext(ctx, userColumns+" WHERE id = $1", id))
}

// GetUserByEmail busca uma conta pelo e-mail.
func (s *Store) GetUserByEmail(ctx context.Context, email string) (User, error) {
	return s.scanUser(s.DB.QueryRowContext(ctx, userColumns+" WHERE email = $1", email))
}

// ListUsers devolve todas as contas, ordenadas por e-mail.
func (s *Store) ListUsers(ctx context.Context) ([]User, error) {
	rows, err := s.DB.QueryContext(ctx, userColumns+" ORDER BY email")
	if err != nil {
		return nil, fmt.Errorf("listar usuários: %w", err)
	}
	defer rows.Close()

	var out []User
	for rows.Next() {
		var u User
		var hash sql.NullString
		var disabledAt sql.NullTime
		if err := rows.Scan(&u.ID, &u.Email, &u.DisplayName, &hash, &u.Role, &u.MaxLabs, &disabledAt, &u.CreatedAt); err != nil {
			return nil, fmt.Errorf("ler usuário: %w", err)
		}
		u.PasswordHash = hash.String
		u.Disabled = disabledAt.Valid
		out = append(out, u)
	}
	return out, rows.Err()
}

// SetPasswordHash grava a senha de uma conta, usado ao aceitar um convite.
func (s *Store) SetPasswordHash(ctx context.Context, userID, hash string) error {
	res, err := s.DB.ExecContext(ctx,
		`UPDATE users SET password_hash = $1, updated_at = now() WHERE id = $2`, hash, userID)
	if err != nil {
		return fmt.Errorf("gravar senha do usuário %s: %w", userID, err)
	}
	return expectOneRow(res, "usuário", userID)
}

const userColumns = `SELECT id, email, display_name, password_hash, role, max_labs, disabled_at, created_at FROM users`

func (s *Store) scanUser(row *sql.Row) (User, error) {
	var u User
	var hash sql.NullString
	var disabledAt sql.NullTime

	err := row.Scan(&u.ID, &u.Email, &u.DisplayName, &hash, &u.Role, &u.MaxLabs, &disabledAt, &u.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, fmt.Errorf("ler usuário: %w", err)
	}

	u.PasswordHash = hash.String
	u.Disabled = disabledAt.Valid
	return u, nil
}

// newID gera o identificador de um registro novo.
func newID() string { return uuid.NewString() }

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func expectOneRow(res sql.Result, kind, id string) error {
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("confirmar atualização de %s %s: %w", kind, id, err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}
