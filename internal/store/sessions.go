package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// SessionTTL é quanto tempo uma sessão do painel vale.
const SessionTTL = 7 * 24 * time.Hour

// Session é uma sessão ativa do painel.
type Session struct {
	TokenHash string
	UserID    string
	UserAgent string
	ExpiresAt string
	CreatedAt string
}

// CreateSession grava uma sessão. Recebe o hash do token, nunca o token.
func (s *Store) CreateSession(ctx context.Context, tokenHash, userID, userAgent string, ttl time.Duration) error {
	if ttl <= 0 {
		ttl = SessionTTL
	}
	expires := time.Now().UTC().Add(ttl).Format("2006-01-02 15:04:05")

	_, err := s.DB.ExecContext(ctx,
		`INSERT INTO sessions (token, user_id, user_agent, expires_at) VALUES (?, ?, ?, ?)`,
		tokenHash, userID, userAgent, expires)
	if err != nil {
		return fmt.Errorf("criar sessão: %w", err)
	}
	return nil
}

// UserBySession devolve o dono de uma sessão válida. Sessão expirada é tratada
// como inexistente — a limpeza de fato fica para PurgeExpiredSessions.
func (s *Store) UserBySession(ctx context.Context, tokenHash string) (User, error) {
	row := s.DB.QueryRowContext(ctx,
		`SELECT u.id, u.email, u.display_name, u.password_hash, u.role, u.max_labs, u.disabled_at, u.created_at
		   FROM sessions s
		   JOIN users u ON u.id = s.user_id
		  WHERE s.token = ? AND s.expires_at > datetime('now')`, tokenHash)

	u, err := s.scanUser(row)
	if err != nil {
		return User{}, err
	}
	if u.Disabled {
		return User{}, ErrNotFound
	}
	return u, nil
}

// DeleteSession encerra uma sessão. Ausência não é erro: sair duas vezes é
// comportamento normal de quem tem duas abas abertas.
func (s *Store) DeleteSession(ctx context.Context, tokenHash string) error {
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM sessions WHERE token = ?`, tokenHash); err != nil {
		return fmt.Errorf("encerrar sessão: %w", err)
	}
	return nil
}

// DeleteUserSessions encerra todas as sessões de um usuário, usado ao trocar
// senha ou desativar a conta.
func (s *Store) DeleteUserSessions(ctx context.Context, userID string) error {
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ?`, userID); err != nil {
		return fmt.Errorf("encerrar sessões do usuário %s: %w", userID, err)
	}
	return nil
}

// PurgeExpiredSessions remove sessões vencidas e devolve quantas saíram.
func (s *Store) PurgeExpiredSessions(ctx context.Context) (int64, error) {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at <= datetime('now')`)
	if err != nil {
		return 0, fmt.Errorf("limpar sessões expiradas: %w", err)
	}
	return res.RowsAffected()
}

// Invite é um convite pendente ou já aceito.
type Invite struct {
	TokenHash  string
	Email      string
	Role       string
	CreatedBy  string
	ExpiresAt  string
	AcceptedAt string
	CreatedAt  string
}

// InviteTTL é a validade padrão de um convite.
const InviteTTL = 7 * 24 * time.Hour

// CreateInvite grava um convite. Recebe o hash do token.
func (s *Store) CreateInvite(ctx context.Context, tokenHash, email, role, createdBy string, ttl time.Duration) error {
	if role != RoleInstructor && role != RoleStudent {
		return fmt.Errorf("papel %q inválido", role)
	}
	if ttl <= 0 {
		ttl = InviteTTL
	}
	expires := time.Now().UTC().Add(ttl).Format("2006-01-02 15:04:05")

	_, err := s.DB.ExecContext(ctx,
		`INSERT INTO invites (token, email, role, created_by, expires_at) VALUES (?, ?, ?, ?, ?)`,
		tokenHash, email, role, createdBy, expires)
	if err != nil {
		return fmt.Errorf("criar convite para %s: %w", email, err)
	}
	return nil
}

// PendingInvite busca um convite ainda válido e não aceito.
func (s *Store) PendingInvite(ctx context.Context, tokenHash string) (Invite, error) {
	var inv Invite
	var accepted sql.NullString

	err := s.DB.QueryRowContext(ctx,
		`SELECT token, email, role, created_by, expires_at, accepted_at, created_at
		   FROM invites
		  WHERE token = ? AND accepted_at IS NULL AND expires_at > datetime('now')`, tokenHash).
		Scan(&inv.TokenHash, &inv.Email, &inv.Role, &inv.CreatedBy, &inv.ExpiresAt, &accepted, &inv.CreatedAt)

	if errors.Is(err, sql.ErrNoRows) {
		return Invite{}, ErrNotFound
	}
	if err != nil {
		return Invite{}, fmt.Errorf("ler convite: %w", err)
	}
	inv.AcceptedAt = accepted.String
	return inv, nil
}

// AcceptInvite cria a conta e marca o convite como usado, numa transação só.
//
// Sem a transação, uma falha no meio deixaria ou uma conta sem convite gasto —
// permitindo reuso do link — ou um convite gasto sem conta, trancando a pessoa
// para fora.
func (s *Store) AcceptInvite(ctx context.Context, tokenHash, displayName, passwordHash string) (User, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return User{}, fmt.Errorf("iniciar transação do convite: %w", err)
	}
	defer tx.Rollback()

	var email, role string
	err = tx.QueryRowContext(ctx,
		`SELECT email, role FROM invites
		  WHERE token = ? AND accepted_at IS NULL AND expires_at > datetime('now')`, tokenHash).
		Scan(&email, &role)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, fmt.Errorf("ler convite: %w", err)
	}

	u := User{
		ID:           newID(),
		Email:        email,
		DisplayName:  displayName,
		PasswordHash: passwordHash,
		Role:         role,
		MaxLabs:      2,
	}
	if u.DisplayName == "" {
		u.DisplayName = email
	}

	_, err = tx.ExecContext(ctx,
		`INSERT INTO users (id, email, display_name, password_hash, role, max_labs)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		u.ID, u.Email, u.DisplayName, u.PasswordHash, u.Role, u.MaxLabs)
	if err != nil {
		return User{}, fmt.Errorf("criar conta a partir do convite: %w", err)
	}

	_, err = tx.ExecContext(ctx,
		`UPDATE invites SET accepted_at = datetime('now'), accepted_by = ? WHERE token = ?`, u.ID, tokenHash)
	if err != nil {
		return User{}, fmt.Errorf("marcar convite como aceito: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return User{}, fmt.Errorf("confirmar aceite do convite: %w", err)
	}
	return u, nil
}
