// Command cyberlab-ssh é o bastion: um servidor SSH que autentica o aluno
// pela chave cadastrada no painel e o leva direto ao container do lab dele.
//
// O bastion não fala SSH com o container — ele termina a conexão do aluno e
// faz docker exec. A consequência prática é grande: nenhuma imagem de lab
// precisa de sshd instalado, e qualquer imagem serve, até alpine puro.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/charmbracelet/ssh"
	"github.com/charmbracelet/wish"
	"github.com/charmbracelet/wish/logging"

	"github.com/Doctorspeppers/cyberlab/internal/auth"
	"github.com/Doctorspeppers/cyberlab/internal/config"
	"github.com/Doctorspeppers/cyberlab/internal/dockerx"
	"github.com/Doctorspeppers/cyberlab/internal/execstream"
	"github.com/Doctorspeppers/cyberlab/internal/lab"
	"github.com/Doctorspeppers/cyberlab/internal/store"
)

var version = "dev"

// userCtxKey guarda o usuário autenticado na sessão SSH.
const userCtxKey = "cyberlab.user"

func main() {
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(log)

	if err := run(log); err != nil {
		log.Error("cyberlab-ssh encerrou com erro", "error", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Load()
	if err != nil {
		return err
	}

	st, err := store.Open(ctx, cfg.DBDSN)
	if err != nil {
		return err
	}
	defer st.Close()

	dc, err := dockerx.New(ctx, cfg.DockerHost)
	if err != nil {
		return err
	}
	defer dc.Close()

	catalog, err := lab.LoadCatalog(ctx, cfg.TemplatesDir, st)
	if err != nil {
		return err
	}

	manager := &lab.Manager{
		Catalog:     catalog,
		Provisioner: &lab.Provisioner{Docker: dc, Prefix: cfg.LabPrefix, Log: log, Catalog: catalog},
		Store:       st,
		Log:         log,
	}
	streamer := &execstream.Streamer{Docker: dc, Store: st, Manager: manager, Log: log}

	b := &bastion{
		store:      st,
		exec:       streamer,
		log:        log,
		publicHost: cfg.SSHPublicHost,
		publicPort: cfg.SSHPublicPort,
	}

	srv, err := wish.NewServer(
		wish.WithAddress(cfg.SSHAddr),
		wish.WithHostKeyPath(cfg.SSHHostKey),
		wish.WithPublicKeyAuth(b.authenticate),
		wish.WithMiddleware(
			b.handler,
			logging.Middleware(),
		),
	)
	if err != nil {
		return fmt.Errorf("montar servidor SSH: %w", err)
	}

	// Uma conexão que abre e fica parada sem autenticar consome um slot; o
	// limite evita que isso vire negação de serviço barata.
	srv.MaxTimeout = 12 * time.Hour
	srv.IdleTimeout = 2 * time.Hour

	errCh := make(chan error, 1)
	go func() {
		log.Info("bastion SSH escutando", "addr", cfg.SSHAddr, "version", version)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, ssh.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		log.Info("sinal recebido, encerrando")
	}
	stop()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}

type bastion struct {
	store *store.Store
	exec  *execstream.Streamer
	log   *slog.Logger

	// publicHost e publicPort são o endereço pelo qual o aluno chega. Não dá
	// para deduzi-los da sessão: dentro do container, LocalAddr é o IP da
	// rede do Docker e a porta é a interna, então o menu sugeriria um comando
	// que não conecta de lugar nenhum.
	publicHost string
	publicPort int
}

// authenticate resolve o usuário pela impressão digital da chave oferecida.
//
// Não há fallback para senha: senha em bastion exposto na internet é alvo de
// força bruta constante, e o painel já cadastra a chave de cada aluno.
func (b *bastion) authenticate(ctx ssh.Context, key ssh.PublicKey) bool {
	fingerprint := auth.FingerprintOf(key)

	user, err := b.store.UserByFingerprint(ctx, fingerprint)
	if err != nil {
		if !errors.Is(err, store.ErrNotFound) {
			b.log.Error("consultar chave SSH", "error", err)
		}
		b.log.Info("chave desconhecida recusada",
			"fingerprint", fingerprint, "remote", ctx.RemoteAddr().String())
		return false
	}

	ctx.SetValue(userCtxKey, user)
	return true
}

// handler decide o que fazer com a sessão já autenticada.
//
// O destino vem no nome de usuário do SSH: `slug-nó` cai direto no container,
// e um nome sem hífen abre o menu com os labs da pessoa. Codificar o destino
// no usuário é o que permite atender todos os labs numa única porta — SSH não
// tem SNI para rotear por hostname.
func (b *bastion) handler(next ssh.Handler) ssh.Handler {
	return func(sess ssh.Session) {
		user, ok := sess.Context().Value(userCtxKey).(store.User)
		if !ok {
			fmt.Fprintln(sess, "sessão sem usuário autenticado")
			sess.Exit(1)
			return
		}

		pty, winCh, isPty := sess.Pty()
		if !isPty {
			fmt.Fprintln(sess.Stderr(),
				"este acesso precisa de um terminal interativo; remova a opção -T do ssh")
			sess.Exit(1)
			return
		}

		slug, node, direct := parseTarget(sess.User())
		if !direct {
			b.menu(sess, user)
			return
		}

		b.attach(sess, user, slug, node, pty, winCh)
	}
}

// parseTarget separa `slug-nó` do nome de usuário. O slug tem tamanho fixo,
// então o primeiro hífen depois dele é o separador.
func parseTarget(login string) (slug, node string, ok bool) {
	i := strings.Index(login, "-")
	if i <= 0 || i == len(login)-1 {
		return "", "", false
	}
	return login[:i], login[i+1:], true
}

func (b *bastion) attach(
	sess ssh.Session, user store.User, slug, node string,
	pty ssh.Pty, winCh <-chan ssh.Window,
) {
	ctx := sess.Context()

	target, err := b.exec.Resolve(ctx, user.ID, slug, node)
	if err != nil {
		if errors.Is(err, execstream.ErrDenied) {
			// Mesma mensagem para inexistente e sem permissão: distinguir
			// permitiria mapear os labs dos outros alunos.
			fmt.Fprintf(sess.Stderr(), "lab %q ou nó %q não encontrado\r\n", slug, node)
		} else {
			fmt.Fprintf(sess.Stderr(), "%v\r\n", err)
		}
		sess.Exit(1)
		return
	}

	b.log.Info("sessão SSH aberta",
		"usuario", user.Email, "lab", target.Slug, "node", target.Node,
		"remote", sess.RemoteAddr().String())

	resize := make(chan execstream.Size, 4)
	go func() {
		defer close(resize)
		for w := range winCh {
			select {
			case resize <- execstream.Size{Rows: uint(w.Height), Cols: uint(w.Width)}:
			default:
			}
		}
	}()

	initial := execstream.Size{Rows: uint(pty.Window.Height), Cols: uint(pty.Window.Width)}
	if err := b.exec.Attach(ctx, target, sess, resize, initial); err != nil {
		b.log.Error("sessão SSH", "usuario", user.Email, "lab", slug, "node", node, "error", err)
		sess.Exit(1)
		return
	}
	sess.Exit(0)
}

// menu lista os labs e nós da pessoa quando ela conecta sem informar destino.
func (b *bastion) menu(sess ssh.Session, user store.User) {
	ctx := sess.Context()

	labs, err := b.store.ListLabsByOwner(ctx, user.ID)
	if err != nil {
		fmt.Fprintf(sess.Stderr(), "erro ao listar seus labs: %v\r\n", err)
		sess.Exit(1)
		return
	}

	fmt.Fprintf(sess, "\r\n  CyberLab — %s\r\n\r\n", user.DisplayName)

	if len(labs) == 0 {
		fmt.Fprint(sess, "  Você não tem nenhum lab no ar.\r\n")
		fmt.Fprint(sess, "  Suba um pelo painel e conecte de novo.\r\n\r\n")
		sess.Exit(0)
		return
	}

	host := b.publicHost
	if host == "" {
		host = "labs.exemplo.com"
	}
	port := b.publicPort
	if port == 0 {
		port = 2222
	}

	for _, l := range labs {
		nodes, err := b.exec.ListNodes(ctx, user.ID, l.Slug)
		if err != nil {
			continue
		}
		fmt.Fprintf(sess, "  %s  (%s)\r\n", l.Slug, l.Template)
		for _, n := range nodes {
			fmt.Fprintf(sess, "    ssh -p %d %s-%s@%s\r\n", port, l.Slug, n, host)
		}
		fmt.Fprint(sess, "\r\n")
	}

	fmt.Fprint(sess, "  Conecte usando uma das linhas acima para cair direto no container.\r\n\r\n")
	sess.Exit(0)
}
