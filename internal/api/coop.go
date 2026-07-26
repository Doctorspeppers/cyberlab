package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/coder/websocket"

	"github.com/Doctorspeppers/cyberlab/internal/execstream"
)

type sessionView struct {
	ID           string                   `json:"id"`
	JoinCode     string                   `json:"join_code"`
	Slug         string                   `json:"slug"`
	Node         string                   `json:"node"`
	OwnerID      string                   `json:"owner_id"`
	Driver       string                   `json:"driver"`
	StartedAt    string                   `json:"started_at"`
	Participants []execstream.Participant `json:"participants"`
}

func toSessionView(s *execstream.SharedSession) sessionView {
	return sessionView{
		ID:           s.ID,
		JoinCode:     s.JoinCode,
		Slug:         s.Slug,
		Node:         s.Node,
		OwnerID:      s.OwnerID,
		Driver:       s.DriverID(),
		StartedAt:    s.Started.Format(time.RFC3339),
		Participants: s.Participants(),
	}
}

// handleShareTerminal abre — ou devolve, se já existir — a sessão
// compartilhada de um nó.
func (s *Server) handleShareTerminal(w http.ResponseWriter, r *http.Request) {
	if s.Coop == nil {
		writeError(w, http.StatusServiceUnavailable, "modo cooperativo indisponível")
		return
	}

	user := userFrom(r)
	sess, err := s.Coop.Open(r.Context(), user.ID, pathParam(r, "slug"), pathParam(r, "node"))
	if err != nil {
		if errors.Is(err, execstream.ErrDenied) {
			writeError(w, http.StatusNotFound, "lab ou nó não encontrado")
			return
		}
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	writeJSON(w, http.StatusCreated, toSessionView(sess))
}

// handleListSessions lista as sessões que quem pediu pode acompanhar.
func (s *Server) handleListSessions(w http.ResponseWriter, r *http.Request) {
	if s.Coop == nil {
		writeJSON(w, http.StatusOK, []sessionView{})
		return
	}

	user := userFrom(r)
	sessions := s.Coop.List(r.Context(), user.ID, user.IsInstructor())

	out := make([]sessionView, 0, len(sessions))
	for _, sess := range sessions {
		out = append(out, toSessionView(sess))
	}
	writeJSON(w, http.StatusOK, out)
}

// handleResolveSession devolve a sessão correspondente a um código de entrada.
//
// É o que permite entrar por código sem estar na lista: quem foi convidado
// ainda não é participante, então a listagem normal não o mostraria. O código é
// o convite — quem o tem, entra.
func (s *Server) handleResolveSession(w http.ResponseWriter, r *http.Request) {
	if s.Coop == nil {
		writeError(w, http.StatusServiceUnavailable, "modo cooperativo indisponível")
		return
	}

	code := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("code")))
	if code == "" {
		writeError(w, http.StatusBadRequest, "informe o código de entrada")
		return
	}

	sess, ok := s.Coop.ByCode(code)
	if !ok {
		writeError(w, http.StatusNotFound, "código inválido ou sessão já encerrada")
		return
	}

	writeJSON(w, http.StatusOK, toSessionView(sess))
}

// handleCloseSession encerra o compartilhamento. Só o dono e instrutores.
func (s *Server) handleCloseSession(w http.ResponseWriter, r *http.Request) {
	if s.Coop == nil {
		writeError(w, http.StatusServiceUnavailable, "modo cooperativo indisponível")
		return
	}

	user := userFrom(r)
	sess, ok := s.Coop.Get(pathParam(r, "id"))
	if !ok {
		writeError(w, http.StatusNotFound, "sessão não encontrada")
		return
	}
	if sess.OwnerID != user.ID && !user.IsInstructor() {
		writeError(w, http.StatusForbidden, "só quem abriu a sessão pode encerrá-la")
		return
	}

	s.Coop.Close(sess.ID, "o compartilhamento foi encerrado")
	w.WriteHeader(http.StatusNoContent)
}

// handleTakeDriver passa o teclado para quem pediu.
//
// O dono pode retomar a qualquer momento; o instrutor pode assumir. Todos os
// participantes recebem o aviso — teclado que troca de mão em silêncio faria o
// aluno achar que o terminal enlouqueceu.
func (s *Server) handleTakeDriver(w http.ResponseWriter, r *http.Request) {
	if s.Coop == nil {
		writeError(w, http.StatusServiceUnavailable, "modo cooperativo indisponível")
		return
	}

	user := userFrom(r)
	sess, ok := s.Coop.Get(pathParam(r, "id"))
	if !ok {
		writeError(w, http.StatusNotFound, "sessão não encontrada")
		return
	}
	if sess.OwnerID != user.ID && !user.IsInstructor() {
		writeError(w, http.StatusForbidden, "você não pode assumir o teclado desta sessão")
		return
	}

	sess.SetDriver(user.ID, user.DisplayName)
	writeJSON(w, http.StatusOK, toSessionView(sess))
}

// handleAttachSession liga um participante à sessão compartilhada.
//
// Mesmo protocolo do terminal solo — binário é o fluxo do terminal, texto é
// controle —, com dois acréscimos: o servidor manda eventos de participantes e
// de troca de teclado, e a entrada de quem não tem o teclado é ignorada em vez
// de derrubar a conexão.
func (s *Server) handleAttachSession(w http.ResponseWriter, r *http.Request) {
	if s.Coop == nil {
		writeError(w, http.StatusServiceUnavailable, "modo cooperativo indisponível")
		return
	}

	user := userFrom(r)
	sess, ok := s.Coop.Get(pathParam(r, "id"))
	if !ok {
		writeError(w, http.StatusNotFound, "sessão não encontrada")
		return
	}

	// Quem pode acompanhar: o dono, um instrutor, ou alguém que já foi
	// convidado com o código. O código é o convite; validá-lo aqui evita que
	// saber o ID de uma sessão baste para assistir.
	canJoin := sess.OwnerID == user.ID || user.IsInstructor() ||
		r.URL.Query().Get("code") == sess.JoinCode
	if !canJoin {
		writeError(w, http.StatusNotFound, "sessão não encontrada")
		return
	}
	canDrive := sess.OwnerID == user.ID || user.IsInstructor()

	out, events, scrollback, detach, err := s.Coop.Attach(sess.ID, user.ID, user.DisplayName, canDrive)
	if err != nil {
		writeError(w, http.StatusNotFound, "sessão não encontrada")
		return
	}
	defer detach()

	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		s.Log.Warn("abrir WebSocket da sessão compartilhada", "error", err)
		return
	}
	defer conn.CloseNow()

	ctx := r.Context()
	s.Log.Info("participante anexado",
		"sessao", sess.ID, "lab", sess.Slug, "node", sess.Node, "usuario", user.Email)

	// O scrollback vai antes de qualquer coisa: é o que faz o professor chegar
	// vendo o que o aluno fez, não uma tela preta.
	if len(scrollback) > 0 {
		wctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		err := conn.Write(wctx, websocket.MessageBinary, scrollback)
		cancel()
		if err != nil {
			return
		}
	}

	viewerID := 0
	done := make(chan struct{})

	// Leitura: entrada do terminal e mensagens de controle.
	go func() {
		defer close(done)
		for {
			typ, data, err := conn.Read(ctx)
			if err != nil {
				return
			}

			if typ == websocket.MessageText {
				var msg struct {
					Type string `json:"type"`
					Rows uint   `json:"rows"`
					Cols uint   `json:"cols"`
				}
				if json.Unmarshal(data, &msg) == nil && msg.Type == "resize" {
					s.Coop.Resize(ctx, sess.ID, viewerID, msg.Rows, msg.Cols)
				}
				continue
			}

			// Entrada de quem não tem o teclado é descartada em silêncio: a
			// interface já mostra que a pessoa está assistindo, e devolver
			// erro a cada tecla encheria o log sem ajudar ninguém.
			_ = sess.Write(user.ID, data)
		}
	}()

	for {
		select {
		case <-ctx.Done():
			return
		case <-done:
			return

		case chunk, ok := <-out:
			if !ok {
				return
			}
			wctx, cancel := context.WithTimeout(ctx, 15*time.Second)
			err := conn.Write(wctx, websocket.MessageBinary, chunk)
			cancel()
			if err != nil {
				return
			}

		case ev, ok := <-events:
			if !ok {
				return
			}
			payload, err := json.Marshal(ev)
			if err != nil {
				continue
			}
			wctx, cancel := context.WithTimeout(ctx, 10*time.Second)
			err = conn.Write(wctx, websocket.MessageText, payload)
			cancel()
			if err != nil {
				return
			}
			if ev.Type == "closed" {
				conn.Close(websocket.StatusNormalClosure, ev.Text)
				return
			}
		}
	}
}
