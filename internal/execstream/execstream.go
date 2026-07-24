// Package execstream é o caminho único de acesso a um shell dentro de um
// container.
//
// O terminal do navegador e o bastion SSH passam os dois por aqui, o que
// garante que a checagem de autorização é literalmente a mesma nos dois —
// duplicá-la seria convidar as duas cópias a divergirem.
package execstream

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"

	"github.com/Doctorspeppers/cyberlab/internal/dockerx"
	"github.com/Doctorspeppers/cyberlab/internal/lab"
	"github.com/Doctorspeppers/cyberlab/internal/store"
)

// ErrDenied é devolvido quando o usuário não pode acessar aquele nó. É
// deliberadamente indistinguível de "não existe": confirmar a existência de um
// lab alheio já é informação demais.
var ErrDenied = errors.New("lab ou nó não encontrado")

// Target é um destino já autorizado.
type Target struct {
	LabID       string
	Slug        string
	Node        string
	ContainerID string
	Shell       string
}

// Streamer resolve destinos e abre sessões.
type Streamer struct {
	Docker  *dockerx.Client
	Store   *store.Store
	Manager *lab.Manager
	Log     *slog.Logger
}

// Resolve confirma que o usuário pode abrir um shell naquele nó e devolve o
// destino. É o único ponto onde essa decisão é tomada.
func (s *Streamer) Resolve(ctx context.Context, userID, slug, node string) (Target, error) {
	l, err := s.Store.GetLabBySlug(ctx, slug)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return Target{}, ErrDenied
		}
		return Target{}, err
	}

	user, err := s.Store.GetUser(ctx, userID)
	if err != nil {
		return Target{}, err
	}
	if !user.IsInstructor() && l.OwnerID != userID {
		return Target{}, ErrDenied
	}

	containers, err := s.Docker.ListLabContainers(ctx, l.ID)
	if err != nil {
		return Target{}, err
	}

	for _, c := range containers {
		if c.Labels[dockerx.LabelNode] != node {
			continue
		}
		if c.State != "running" {
			return Target{}, fmt.Errorf("o nó %q não está no ar (%s)", node, c.State)
		}

		shell := s.preferredShell(ctx, l.Template, node)
		return Target{
			LabID:       l.ID,
			Slug:        l.Slug,
			Node:        node,
			ContainerID: c.ID,
			Shell:       s.Docker.PickShell(ctx, c.ID, shell),
		}, nil
	}

	return Target{}, ErrDenied
}

// ListNodes devolve os nós que o usuário pode acessar num lab. É o que
// alimenta o menu do bastion.
func (s *Streamer) ListNodes(ctx context.Context, userID, slug string) ([]string, error) {
	l, err := s.Store.GetLabBySlug(ctx, slug)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, ErrDenied
		}
		return nil, err
	}

	user, err := s.Store.GetUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	if !user.IsInstructor() && l.OwnerID != userID {
		return nil, ErrDenied
	}

	top, err := s.Manager.Topology(ctx, l.ID)
	if err != nil {
		return nil, err
	}

	out := make([]string, 0, len(top.Nodes))
	for _, n := range top.Nodes {
		out = append(out, n.Name)
	}
	return out, nil
}

// preferredShell devolve o shell declarado pelo template para aquele nó.
func (s *Streamer) preferredShell(ctx context.Context, template, node string) string {
	_ = ctx
	t, err := s.Manager.Catalog.Get(template)
	if err != nil {
		return ""
	}
	for _, n := range t.Nodes {
		if n.Name == node {
			return n.Shell
		}
	}
	return ""
}

// Size são as dimensões do terminal.
type Size struct{ Rows, Cols uint }

// Attach abre um shell no destino e liga os fluxos ao cliente.
//
// Bloqueia até o processo terminar, o cliente desconectar ou o contexto ser
// cancelado. Interagir com o lab conta como uso, então a expiração é adiada.
func (s *Streamer) Attach(
	ctx context.Context,
	target Target,
	client io.ReadWriter,
	resize <-chan Size,
	initial Size,
) error {
	if err := s.Store.TouchLab(ctx, target.LabID); err != nil && !errors.Is(err, store.ErrNotFound) {
		s.Log.Error("renovar atividade do lab", "lab", target.Slug, "error", err)
	}

	sess, err := s.Docker.Exec(ctx, dockerx.ExecSpec{
		ContainerID: target.ContainerID,
		Cmd:         []string{target.Shell},
		TTY:         true,
		Env:         []string{"TERM=xterm-256color"},
	})
	if err != nil {
		return err
	}
	defer sess.Close()

	if initial.Rows > 0 {
		if err := sess.Resize(ctx, initial.Rows, initial.Cols); err != nil {
			s.Log.Warn("dimensionar terminal", "error", err)
		}
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	done := make(chan struct{})

	// Container -> cliente. Só este lado encerra a sessão: o fluxo de saída
	// acabar significa que o processo terminou.
	//
	// Deixar o lado da entrada encerrar também seria um erro sutil: com stdin
	// vindo de um pipe (`echo cmd | ssh ...`), a entrada acaba de imediato e
	// a sessão morreria antes de o shell chegar a escrever a resposta.
	go func() {
		defer close(done)
		_, _ = io.Copy(client, sess.Reader())
	}()

	// Cliente -> container.
	//
	// Não fechamos a metade de escrita quando a entrada acaba. A conexão do
	// exec é sequestrada do HTTP e não tem canal separado para stdin: um
	// CloseWrite é lido pelo daemon como desanexar, e ele encerra o exec na
	// hora — a saída do comando se perderia. Quem digitou `echo cmd | ssh`
	// receberia silêncio.
	//
	// O shell termina sozinho ao processar o que recebeu, e o defer sess.Close
	// cobre o caso de o cliente sumir sem isso.
	go func() {
		_, _ = io.Copy(sess, client)
	}()

	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case size, ok := <-resize:
				if !ok {
					return
				}
				if err := sess.Resize(ctx, size.Rows, size.Cols); err != nil {
					s.Log.Debug("redimensionar terminal", "error", err)
				}
			}
		}
	}()

	select {
	case <-done:
	case <-ctx.Done():
	}

	s.Log.Info("sessão de terminal encerrada",
		"lab", target.Slug, "node", target.Node, "exit_code", sess.ExitCode(context.WithoutCancel(ctx)))
	return nil
}
