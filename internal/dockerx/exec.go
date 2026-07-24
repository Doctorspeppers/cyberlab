package dockerx

import (
	"context"
	"fmt"
	"io"
	"net"
	"time"

	"github.com/docker/docker/api/types"
	"github.com/docker/docker/api/types/container"
)

// ExecSpec descreve um comando a rodar dentro de um container.
type ExecSpec struct {
	ContainerID string
	Cmd         []string
	Env         []string
	User        string
	// TTY liga o pseudo-terminal. Com TTY, stdout e stderr vêm no mesmo
	// fluxo, sem o cabeçalho de multiplexação do Docker.
	TTY bool
}

// ExecSession é uma execução ligada a um terminal.
type ExecSession struct {
	ID   string
	conn types.HijackedResponse
	api  *Client
}

// Conn devolve o fluxo bidirecional com o processo.
func (s *ExecSession) Conn() net.Conn { return s.conn.Conn }

// Reader devolve a saída do processo.
func (s *ExecSession) Reader() io.Reader { return s.conn.Reader }

// Write envia dados para o stdin do processo.
func (s *ExecSession) Write(p []byte) (int, error) { return s.conn.Conn.Write(p) }

// Resize ajusta as dimensões do pseudo-terminal. Sem isso, programas de tela
// cheia como o vim desenham fora do lugar.
func (s *ExecSession) Resize(ctx context.Context, rows, cols uint) error {
	if rows == 0 || cols == 0 {
		return nil
	}
	err := s.api.API.ContainerExecResize(ctx, s.ID, container.ResizeOptions{
		Height: rows,
		Width:  cols,
	})
	if err != nil {
		return fmt.Errorf("redimensionar terminal: %w", err)
	}
	return nil
}

// ExitCode devolve o código de saída do processo, ou -1 se ainda estiver
// rodando.
func (s *ExecSession) ExitCode(ctx context.Context) int {
	info, err := s.api.API.ContainerExecInspect(ctx, s.ID)
	if err != nil || info.Running {
		return -1
	}
	return info.ExitCode
}

// Close encerra a sessão.
func (s *ExecSession) Close() {
	s.conn.Close()
}

// Exec cria e anexa uma execução. O chamador é dono da sessão e precisa
// fechá-la.
func (c *Client) Exec(ctx context.Context, spec ExecSpec) (*ExecSession, error) {
	created, err := c.API.ContainerExecCreate(ctx, spec.ContainerID, container.ExecOptions{
		AttachStdin:  true,
		AttachStdout: true,
		AttachStderr: true,
		Tty:          spec.TTY,
		Cmd:          spec.Cmd,
		Env:          spec.Env,
		User:         spec.User,
	})
	if err != nil {
		return nil, fmt.Errorf("criar exec no container %s: %w", spec.ContainerID, err)
	}

	conn, err := c.API.ContainerExecAttach(ctx, created.ID, container.ExecAttachOptions{
		Tty: spec.TTY,
	})
	if err != nil {
		return nil, fmt.Errorf("anexar ao exec %s: %w", created.ID, err)
	}

	return &ExecSession{ID: created.ID, conn: conn, api: c}, nil
}

// PickShell escolhe o primeiro shell disponível no container.
//
// Imagens mínimas costumam ter apenas /bin/sh; distribuições completas trazem
// bash. Tentar na ordem evita exigir que cada template declare o shell certo,
// e evita o erro críptico do Docker quando o binário não existe.
func (c *Client) PickShell(ctx context.Context, containerID string, preferred string) string {
	candidates := []string{preferred, "/bin/bash", "/bin/sh"}

	for _, sh := range candidates {
		if sh == "" {
			continue
		}
		if c.hasExecutable(ctx, containerID, sh) {
			return sh
		}
	}
	// Último recurso: deixa o Docker reclamar com a mensagem dele.
	return "/bin/sh"
}

func (c *Client) hasExecutable(ctx context.Context, containerID, path string) bool {
	created, err := c.API.ContainerExecCreate(ctx, containerID, container.ExecOptions{
		Cmd:          []string{path, "-c", "exit 0"},
		AttachStdout: false,
		AttachStderr: false,
	})
	if err != nil {
		return false
	}
	if err := c.API.ContainerExecStart(ctx, created.ID, container.ExecStartOptions{}); err != nil {
		return false
	}

	// O start é assíncrono. Espera curta e limitada: se o shell não
	// respondeu em meio segundo, tratar como ausente e cair para o próximo
	// candidato é melhor que travar a abertura do terminal.
	for i := 0; i < 25; i++ {
		info, err := c.API.ContainerExecInspect(ctx, created.ID)
		if err != nil {
			return false
		}
		if !info.Running {
			return info.ExitCode == 0
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(20 * time.Millisecond):
		}
	}
	return false
}
