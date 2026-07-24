package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/Doctorspeppers/cyberlab/internal/auth"
	"github.com/Doctorspeppers/cyberlab/internal/store"
)

// sessionCookie é o nome do cookie de sessão do painel.
const sessionCookie = "cyberlab_session"

type ctxKey int

const userCtxKey ctxKey = iota

// requireAuth exige uma sessão válida e coloca o usuário no contexto.
func (s *Server) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(sessionCookie)
		if err != nil || c.Value == "" {
			writeError(w, http.StatusUnauthorized, "faça login para continuar")
			return
		}

		user, err := s.Store.UserBySession(r.Context(), auth.HashToken(c.Value))
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				// Sessão inválida ou vencida: limpa o cookie para o
				// navegador não insistir num token morto.
				s.clearSessionCookie(w)
				writeError(w, http.StatusUnauthorized, "sua sessão expirou")
				return
			}
			s.Log.Error("consultar sessão", "error", err)
			writeError(w, http.StatusInternalServerError, "erro ao validar a sessão")
			return
		}

		ctx := context.WithValue(r.Context(), userCtxKey, user)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// requireInstructor restringe a rota a instrutores.
func (s *Server) requireInstructor(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !userFrom(r).IsInstructor() {
			writeError(w, http.StatusForbidden, "esta ação é restrita a instrutores")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// userFrom devolve o usuário da requisição. Só é válido depois de requireAuth.
func userFrom(r *http.Request) store.User {
	u, _ := r.Context().Value(userCtxKey).(store.User)
	return u
}

func (s *Server) setSessionCookie(w http.ResponseWriter, token string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		// Lax deixa o link do convite funcionar vindo do e-mail, e ainda
		// bloqueia envio de credencial em requisição cruzada de terceiros.
		SameSite: http.SameSiteLaxMode,
		Secure:   s.SecureCookies,
		MaxAge:   maxAge,
	})
}

func (s *Server) clearSessionCookie(w http.ResponseWriter) {
	s.setSessionCookie(w, "", -1)
}
