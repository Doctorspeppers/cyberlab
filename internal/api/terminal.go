package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/coder/websocket"

	"github.com/Doctorspeppers/cyberlab/internal/execstream"
)

// handleTerminal liga um terminal do navegador a um shell dentro do container.
//
// O protocolo é simples porque só precisa de duas coisas: bytes do terminal e
// mudança de tamanho. Mensagens binárias são a entrada e a saída do shell;
// mensagens de texto são JSON de controle. Assim o caminho comum — teclas
// digitadas — não paga nenhum custo de codificação.
func (s *Server) handleTerminal(w http.ResponseWriter, r *http.Request) {
	if s.Exec == nil {
		writeError(w, http.StatusServiceUnavailable, "terminal indisponível")
		return
	}

	user := userFrom(r)
	slug := pathParam(r, "slug")
	node := pathParam(r, "node")

	target, err := s.Exec.Resolve(r.Context(), user.ID, slug, node)
	if err != nil {
		if errors.Is(err, execstream.ErrDenied) {
			writeError(w, http.StatusNotFound, "lab ou nó não encontrado")
			return
		}
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		s.Log.Warn("abrir WebSocket do terminal", "error", err)
		return
	}
	defer conn.CloseNow()

	// Um shell interativo pode ficar em silêncio por horas; o limite padrão
	// de leitura por mensagem não se aplica ao fluxo inteiro, mas o tempo sim.
	ctx := r.Context()

	s.Log.Info("terminal aberto",
		"lab", target.Slug, "node", target.Node, "shell", target.Shell, "por", user.Email)

	resize := make(chan execstream.Size, 4)
	bridge := &wsBridge{conn: conn, ctx: ctx, resize: resize}

	if err := s.Exec.Attach(ctx, target, bridge, resize, execstream.Size{}); err != nil {
		s.Log.Error("sessão de terminal", "lab", target.Slug, "node", target.Node, "error", err)
	}

	conn.Close(websocket.StatusNormalClosure, "sessão encerrada")
}

// wsBridge apresenta o WebSocket como um io.ReadWriter, que é o que o
// execstream espera — o mesmo formato que o bastion SSH entrega.
type wsBridge struct {
	conn   *websocket.Conn
	ctx    context.Context
	resize chan<- execstream.Size

	// pending guarda o que sobrou de uma mensagem maior que o buffer do
	// leitor, para não perder bytes entre chamadas de Read.
	pending []byte
}

type controlMsg struct {
	Type string `json:"type"`
	Rows uint   `json:"rows"`
	Cols uint   `json:"cols"`
}

func (b *wsBridge) Read(p []byte) (int, error) {
	for {
		if len(b.pending) > 0 {
			n := copy(p, b.pending)
			b.pending = b.pending[n:]
			return n, nil
		}

		typ, data, err := b.conn.Read(b.ctx)
		if err != nil {
			return 0, io.EOF
		}

		// Texto é controle; binário é entrada do terminal.
		if typ == websocket.MessageText {
			var msg controlMsg
			if json.Unmarshal(data, &msg) == nil && msg.Type == "resize" {
				select {
				case b.resize <- execstream.Size{Rows: msg.Rows, Cols: msg.Cols}:
				default:
					// Redimensionamentos se acumulam quando o usuário
					// arrasta a janela; descartar os intermediários é
					// correto, só o último importa.
				}
			}
			continue
		}

		b.pending = data
	}
}

func (b *wsBridge) Write(p []byte) (int, error) {
	if err := b.conn.Write(b.ctx, websocket.MessageBinary, p); err != nil {
		return 0, err
	}
	return len(p), nil
}
