package api

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/Doctorspeppers/cyberlab/internal/auth"
	"github.com/Doctorspeppers/cyberlab/internal/store"
)

type userView struct {
	ID          string `json:"id"`
	Email       string `json:"email"`
	DisplayName string `json:"display_name"`
	Role        string `json:"role"`
	MaxLabs     int    `json:"max_labs"`
}

func toUserView(u store.User) userView {
	return userView{
		ID:          u.ID,
		Email:       u.Email,
		DisplayName: u.DisplayName,
		Role:        u.Role,
		MaxLabs:     u.MaxLabs,
	}
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}

	req.Email = strings.TrimSpace(strings.ToLower(req.Email))

	user, err := s.Store.GetUserByEmail(r.Context(), req.Email)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		s.Log.Error("consultar usuário no login", "error", err)
		writeError(w, http.StatusInternalServerError, "erro ao entrar")
		return
	}

	// A mesma resposta para conta inexistente, senha errada, conta desativada
	// e conta que ainda não aceitou o convite: distinguir os casos permitiria
	// descobrir quais e-mails existem.
	ok := err == nil &&
		!user.Disabled &&
		user.PasswordHash != "" &&
		auth.VerifyPassword(user.PasswordHash, req.Password)
	if !ok {
		writeError(w, http.StatusUnauthorized, "e-mail ou senha incorretos")
		return
	}

	token, hashed, err := auth.NewToken()
	if err != nil {
		s.Log.Error("gerar token de sessão", "error", err)
		writeError(w, http.StatusInternalServerError, "erro ao entrar")
		return
	}
	if err := s.Store.CreateSession(r.Context(), hashed, user.ID, r.UserAgent(), store.SessionTTL); err != nil {
		s.Log.Error("criar sessão", "error", err)
		writeError(w, http.StatusInternalServerError, "erro ao entrar")
		return
	}

	s.setSessionCookie(w, token, int(store.SessionTTL.Seconds()))
	writeJSON(w, http.StatusOK, toUserView(user))
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil && c.Value != "" {
		if err := s.Store.DeleteSession(r.Context(), auth.HashToken(c.Value)); err != nil {
			s.Log.Error("encerrar sessão", "error", err)
		}
	}
	s.clearSessionCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, toUserView(userFrom(r)))
}

// handleCreateInvite gera um convite. Só o instrutor pode chamar.
func (s *Server) handleCreateInvite(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email string `json:"email"`
		Role  string `json:"role"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}

	req.Email = strings.TrimSpace(strings.ToLower(req.Email))
	if req.Email == "" || !strings.Contains(req.Email, "@") {
		writeError(w, http.StatusBadRequest, "informe um e-mail válido")
		return
	}
	if req.Role == "" {
		req.Role = store.RoleStudent
	}
	if req.Role != store.RoleStudent && req.Role != store.RoleInstructor {
		writeError(w, http.StatusBadRequest, "papel deve ser student ou instructor")
		return
	}

	if _, err := s.Store.GetUserByEmail(r.Context(), req.Email); err == nil {
		writeError(w, http.StatusConflict, "já existe uma conta com esse e-mail")
		return
	} else if !errors.Is(err, store.ErrNotFound) {
		s.Log.Error("verificar e-mail do convite", "error", err)
		writeError(w, http.StatusInternalServerError, "erro ao criar o convite")
		return
	}

	token, hashed, err := auth.NewToken()
	if err != nil {
		s.Log.Error("gerar token de convite", "error", err)
		writeError(w, http.StatusInternalServerError, "erro ao criar o convite")
		return
	}

	inviter := userFrom(r)
	if err := s.Store.CreateInvite(r.Context(), hashed, req.Email, req.Role, inviter.ID, store.InviteTTL); err != nil {
		s.Log.Error("criar convite", "error", err)
		writeError(w, http.StatusInternalServerError, "erro ao criar o convite")
		return
	}

	s.Log.Info("convite criado", "email", req.Email, "role", req.Role, "por", inviter.Email)

	// O token em claro aparece uma única vez, aqui. O banco só tem o hash.
	writeJSON(w, http.StatusCreated, map[string]any{
		"email":      req.Email,
		"role":       req.Role,
		"token":      token,
		"url":        s.inviteURL(token),
		"expires_in": int(store.InviteTTL.Hours()),
	})
}

// handleAcceptInvite cria a conta a partir de um convite e já deixa a pessoa
// logada — pedir para entrar logo depois de definir a senha é atrito à toa.
func (s *Server) handleAcceptInvite(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token       string `json:"token"`
		Password    string `json:"password"`
		DisplayName string `json:"display_name"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.Token == "" {
		writeError(w, http.StatusBadRequest, "convite não informado")
		return
	}

	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	user, err := s.Store.AcceptInvite(r.Context(), auth.HashToken(req.Token), strings.TrimSpace(req.DisplayName), hash)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "convite inválido, expirado ou já usado")
			return
		}
		s.Log.Error("aceitar convite", "error", err)
		writeError(w, http.StatusInternalServerError, "erro ao aceitar o convite")
		return
	}

	token, hashed, err := auth.NewToken()
	if err == nil {
		err = s.Store.CreateSession(r.Context(), hashed, user.ID, r.UserAgent(), store.SessionTTL)
	}
	if err != nil {
		// A conta existe; só a sessão falhou. Basta entrar normalmente.
		s.Log.Error("criar sessão após aceite de convite", "error", err)
		writeJSON(w, http.StatusCreated, toUserView(user))
		return
	}

	s.setSessionCookie(w, token, int(store.SessionTTL.Seconds()))
	s.Log.Info("convite aceito", "email", user.Email)
	writeJSON(w, http.StatusCreated, toUserView(user))
}

// handleListSSHKeys lista as chaves do usuário logado.
func (s *Server) handleListSSHKeys(w http.ResponseWriter, r *http.Request) {
	keys, err := s.Store.ListSSHKeys(r.Context(), userFrom(r).ID)
	if err != nil {
		s.Log.Error("listar chaves SSH", "error", err)
		writeError(w, http.StatusInternalServerError, "erro ao listar as chaves")
		return
	}

	out := make([]map[string]string, 0, len(keys))
	for _, k := range keys {
		out = append(out, map[string]string{
			"id":          k.ID,
			"label":       k.Label,
			"fingerprint": k.Fingerprint,
			"created_at":  k.CreatedAt.Format(time.RFC3339),
		})
	}
	writeJSON(w, http.StatusOK, out)
}

// handleAddSSHKey cadastra uma chave pública para uso no bastion.
func (s *Server) handleAddSSHKey(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Label     string `json:"label"`
		PublicKey string `json:"public_key"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}

	parsed, fingerprint, err := auth.ParsePublicKey(req.PublicKey)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	exists, err := s.Store.SSHKeyExists(r.Context(), fingerprint)
	if err != nil {
		s.Log.Error("consultar chave SSH", "error", err)
		writeError(w, http.StatusInternalServerError, "erro ao cadastrar a chave")
		return
	}
	if exists {
		writeError(w, http.StatusConflict, "essa chave já está cadastrada")
		return
	}

	user := userFrom(r)
	id, err := s.Store.AddSSHKey(r.Context(), store.SSHKey{
		UserID:      user.ID,
		Label:       strings.TrimSpace(req.Label),
		PublicKey:   parsed,
		Fingerprint: fingerprint,
	})
	if err != nil {
		s.Log.Error("cadastrar chave SSH", "error", err)
		writeError(w, http.StatusInternalServerError, "erro ao cadastrar a chave")
		return
	}

	writeJSON(w, http.StatusCreated, map[string]string{"id": id, "fingerprint": fingerprint})
}

// handleDeleteSSHKey remove uma chave do usuário logado.
func (s *Server) handleDeleteSSHKey(w http.ResponseWriter, r *http.Request) {
	id := pathParam(r, "id")
	if err := s.Store.DeleteSSHKey(r.Context(), userFrom(r).ID, id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "chave não encontrada")
			return
		}
		s.Log.Error("remover chave SSH", "error", err)
		writeError(w, http.StatusInternalServerError, "erro ao remover a chave")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
