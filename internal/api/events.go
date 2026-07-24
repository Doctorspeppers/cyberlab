package api

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/coder/websocket"

	"github.com/Doctorspeppers/cyberlab/internal/store"
)

// handleEvents transmite mudanças dos labs por WebSocket, para o painel
// refletir a topologia ao vivo sem ficar consultando a API.
//
// Cada assinante recebe apenas o que pode ver: o aluno, os próprios labs; o
// instrutor, todos.
func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	if s.Reconciler == nil {
		writeError(w, http.StatusServiceUnavailable, "o fluxo de eventos não está disponível")
		return
	}

	user := userFrom(r)

	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		// O painel é servido pelo mesmo host, então a verificação de origem
		// padrão basta e não precisa ser afrouxada.
		CompressionMode: websocket.CompressionDisabled,
	})
	if err != nil {
		s.Log.Warn("abrir WebSocket", "error", err)
		return
	}
	defer conn.CloseNow()

	ctx := r.Context()
	changes, unsubscribe := s.Reconciler.Subscribe()
	defer unsubscribe()

	// Uma leitura em paralelo detecta o fechamento pelo cliente; sem ela, só
	// descobriríamos na próxima escrita, que pode demorar.
	go func() {
		for {
			if _, _, err := conn.Read(ctx); err != nil {
				return
			}
		}
	}()

	// Ping periódico derruba conexões mortas por NAT ou proxy silencioso.
	ping := time.NewTicker(30 * time.Second)
	defer ping.Stop()

	visible := s.visibilityFilter(ctx, user)

	for {
		select {
		case <-ctx.Done():
			return

		case <-ping.C:
			pingCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
			err := conn.Ping(pingCtx)
			cancel()
			if err != nil {
				return
			}

		case change, ok := <-changes:
			if !ok {
				return
			}
			if !visible(change.LabID) {
				continue
			}

			payload, err := json.Marshal(change)
			if err != nil {
				continue
			}

			writeCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
			err = conn.Write(writeCtx, websocket.MessageText, payload)
			cancel()
			if err != nil {
				return
			}
		}
	}
}

// visibilityFilter devolve um teste de "este usuário pode ver este lab".
//
// Para o aluno, a lista de labs próprios é consultada sob demanda e guardada
// em cache: um lab criado depois da conexão precisa passar a aparecer, mas
// consultar o banco a cada evento seria desperdício.
func (s *Server) visibilityFilter(ctx context.Context, user store.User) func(labID string) bool {
	if user.IsInstructor() {
		return func(string) bool { return true }
	}

	owned := map[string]bool{}
	var refreshedAt time.Time

	refresh := func() {
		labs, err := s.Store.ListLabsByOwner(ctx, user.ID)
		if err != nil {
			s.Log.Error("listar labs do usuário para o fluxo de eventos", "error", err)
			return
		}
		owned = make(map[string]bool, len(labs))
		for _, l := range labs {
			owned[l.ID] = true
		}
		refreshedAt = time.Now()
	}
	refresh()

	return func(labID string) bool {
		if owned[labID] {
			return true
		}
		// Desconhecido: pode ser um lab recém-criado. Reconsulta, no
		// máximo uma vez a cada poucos segundos.
		if time.Since(refreshedAt) > 5*time.Second {
			refresh()
		}
		return owned[labID]
	}
}
