// Command cyberlab opera a plataforma pela linha de comando.
//
// Existe para exercitar a engine antes de haver painel, e continua útil depois
// como ferramenta de administração e de diagnóstico em produção.
package main

import (
	"bufio"
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"text/tabwriter"

	"golang.org/x/term"
	_ "modernc.org/sqlite" // só para o comando migrate-sqlite ler o banco antigo

	"github.com/Doctorspeppers/cyberlab/internal/auth"
	"github.com/Doctorspeppers/cyberlab/internal/config"
	"github.com/Doctorspeppers/cyberlab/internal/dockerx"
	"github.com/Doctorspeppers/cyberlab/internal/expose"
	"github.com/Doctorspeppers/cyberlab/internal/lab"
	"github.com/Doctorspeppers/cyberlab/internal/store"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "erro:", err)
		os.Exit(1)
	}
}

const usage = `cyberlab — administração da plataforma CyberLab

Uso:
  cyberlab <comando> [argumentos]

Catálogo:
  templates                       lista os cenários disponíveis

Contas:
  user add <email> [-nome N] [-papel student|instructor] [-labs N]
  user ls
  passwd <email>                  define a senha (use para o primeiro instrutor)
  invite <email> [-papel P]       gera um link de convite
  key add <email> <arquivo.pub>   cadastra uma chave SSH
  key ls <email>

Labs:
  ls                              lista os labs ativos
  up <template> -dono <email>     provisiona um lab
  show <slug>                     mostra a topologia do lab
  rm <slug>                       destrói o lab
  net connect <slug> <nó> <rede>
  net disconnect <slug> <nó> <rede>

Exposição de portas:
  expose ls <slug>
  expose add <slug> <nó> <porta> [-modo sidecar|native|http] [-sub NOME]
  expose rm <slug> <id>
  reap                            remove agora os labs expirados

Manutenção:
  migrate-sqlite <arquivo.db>     traz contas e chaves do banco SQLite antigo

Ambiente:
  CYBERLAB_DB          DSN do PostgreSQL   (ex. postgres://user:senha@host/db)
  CYBERLAB_TEMPLATES   catálogo            (padrão ./templates)
  CYBERLAB_PREFIX      prefixo dos objetos (padrão cl)
`

func run() error {
	if len(os.Args) < 2 {
		fmt.Print(usage)
		return errors.New("informe um comando")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	switch os.Args[1] {
	case "help", "-h", "--help":
		fmt.Print(usage)
		return nil
	case "templates":
		return cmdTemplates(ctx)
	case "user":
		return cmdUser(ctx, os.Args[2:])
	case "passwd":
		return cmdPasswd(ctx, os.Args[2:])
	case "invite":
		return cmdInvite(ctx, os.Args[2:])
	case "key":
		return cmdKey(ctx, os.Args[2:])
	case "ls":
		return cmdList(ctx)
	case "up":
		return cmdUp(ctx, os.Args[2:])
	case "show":
		return cmdShow(ctx, os.Args[2:])
	case "rm":
		return cmdRemove(ctx, os.Args[2:])
	case "net":
		return cmdNet(ctx, os.Args[2:])
	case "expose":
		return cmdExpose(ctx, os.Args[2:])
	case "migrate-sqlite":
		return cmdMigrateSQLite(ctx, os.Args[2:])
	case "reap":
		return cmdReap(ctx)
	default:
		fmt.Print(usage)
		return fmt.Errorf("comando desconhecido: %s", os.Args[1])
	}
}

// app reúne as dependências que a maioria dos comandos precisa.
type app struct {
	cfg     config.Config
	store   *store.Store
	docker  *dockerx.Client
	manager *lab.Manager
	exposer *expose.Manager
	log     *slog.Logger
}

func (a *app) close() {
	if a.docker != nil {
		a.docker.Close()
	}
	if a.store != nil {
		a.store.Close()
	}
}

// open monta o app. docker=false pula a conexão com o daemon, para comandos
// que só tocam o banco ou o catálogo funcionarem sem Docker no ambiente.
func open(ctx context.Context, withDocker bool) (*app, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, err
	}

	// A CLI fala com o operador, não com um agregador de logs: só avisos e
	// erros, para não poluir a saída dos comandos.
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))

	st, err := store.Open(ctx, cfg.DBDSN)
	if err != nil {
		return nil, err
	}

	a := &app{cfg: cfg, store: st, log: log}

	if withDocker {
		dc, err := dockerx.New(ctx, cfg.DockerHost)
		if err != nil {
			st.Close()
			return nil, err
		}
		if cfg.RegistryUser != "" && cfg.RegistryPassword != "" {
			auth, err := dockerx.EncodeRegistryAuth(cfg.RegistryUser, cfg.RegistryPassword)
			if err != nil {
				dc.Close()
				st.Close()
				return nil, err
			}
			dc.RegistryAuth = auth
			dc.RegistryHost = cfg.RegistryDomain
		}
		catalog, err := lab.LoadCatalog(ctx, cfg.TemplatesDir, st)
		if err != nil {
			dc.Close()
			st.Close()
			return nil, err
		}
		a.docker = dc
		a.manager = &lab.Manager{
			Catalog:     catalog,
			Provisioner: &lab.Provisioner{Docker: dc, Prefix: cfg.LabPrefix, Log: log, Catalog: catalog},
			Store:       st,
			Log:         log,
		}
		a.exposer = &expose.Manager{
			Docker:            dc,
			Store:             st,
			Labs:              a.manager,
			Log:               log,
			Prefix:            cfg.LabPrefix,
			Domain:            cfg.Domain,
			CertResolver:      cfg.TraefikCertResolver,
			DynamicConfigPath: cfg.TraefikDynamicPath,
			TraefikContainer:  cfg.TraefikContainer,
			PanelService:      cfg.PanelService,
			ForceHTTP1:        cfg.ForceHTTP1,
			PortMin:           cfg.PortMin,
			PortMax:           cfg.PortMax,
			RegistryDomain:    cfg.RegistryDomain,
			RegistryService:   cfg.RegistryService,
		}
		a.manager.AfterDestroy = a.exposer.CleanupLab
	}

	return a, nil
}

func cmdTemplates(ctx context.Context) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	st, err := store.Open(ctx, cfg.DBDSN)
	if err != nil {
		return err
	}
	defer st.Close()

	catalog, err := lab.LoadCatalog(ctx, cfg.TemplatesDir, st)
	if err != nil {
		return err
	}

	w := table("TEMPLATE", "NÓS", "REDES", "TTL", "DESCRIÇÃO")
	for _, t := range catalog.List() {
		fmt.Fprintf(w, "%s\t%d\t%d\t%dh\t%s\n", t.Name, len(t.Nodes), len(t.Networks), t.TTLHours, t.Description)
	}
	return w.Flush()
}

func cmdUser(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New("uso: cyberlab user add|ls")
	}

	a, err := open(ctx, false)
	if err != nil {
		return err
	}
	defer a.close()

	switch args[0] {
	case "ls":
		users, err := a.store.ListUsers(ctx)
		if err != nil {
			return err
		}
		w := table("E-MAIL", "NOME", "PAPEL", "QUOTA", "ID")
		for _, u := range users {
			fmt.Fprintf(w, "%s\t%s\t%s\t%d\t%s\n", u.Email, u.DisplayName, u.Role, u.MaxLabs, u.ID)
		}
		return w.Flush()

	case "add":
		pos, rest := splitLeadingPositionals(args[1:], 1)

		fs := flag.NewFlagSet("user add", flag.ContinueOnError)
		name := fs.String("nome", "", "nome de exibição")
		role := fs.String("papel", store.RoleStudent, "student ou instructor")
		maxLabs := fs.Int("labs", 2, "quota de labs ativos simultâneos")
		if err := fs.Parse(rest); err != nil {
			return err
		}

		email := ""
		switch {
		case len(pos) > 0:
			email = pos[0]
		case fs.NArg() > 0:
			email = fs.Arg(0)
		}
		if email == "" {
			return errors.New("uso: cyberlab user add <email> [-nome N] [-papel P] [-labs N]")
		}

		display := *name
		if display == "" {
			display = strings.SplitN(email, "@", 2)[0]
		}

		id, err := a.store.CreateUser(ctx, store.User{
			Email:       email,
			DisplayName: display,
			Role:        *role,
			MaxLabs:     *maxLabs,
		})
		if err != nil {
			return err
		}
		fmt.Printf("usuário criado: %s (%s)\n", email, id)
		return nil

	default:
		return fmt.Errorf("subcomando de user desconhecido: %s", args[0])
	}
}

// cmdPasswd define a senha de uma conta. É o caminho de bootstrap: o primeiro
// instrutor não tem quem o convide.
func cmdPasswd(ctx context.Context, args []string) error {
	if len(args) < 1 {
		return errors.New("uso: cyberlab passwd <email>")
	}

	a, err := open(ctx, false)
	if err != nil {
		return err
	}
	defer a.close()

	user, err := a.store.GetUserByEmail(ctx, args[0])
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return fmt.Errorf("usuário %s não existe", args[0])
		}
		return err
	}

	senha, err := lerSenha(user.Email)
	if err != nil {
		return err
	}

	hash, err := auth.HashPassword(senha)
	if err != nil {
		return err
	}
	if err := a.store.SetPasswordHash(ctx, user.ID, hash); err != nil {
		return err
	}

	// Trocar a senha invalida o que já estava aberto — é o comportamento
	// esperado de quem troca a senha justamente por suspeitar de acesso.
	if err := a.store.DeleteUserSessions(ctx, user.ID); err != nil {
		return err
	}

	fmt.Printf("senha definida para %s\n", user.Email)
	return nil
}

// cmdKey cadastra e lista chaves SSH de uma conta.
func cmdKey(ctx context.Context, args []string) error {
	if len(args) < 2 {
		return errors.New("uso: cyberlab key add <email> <arquivo.pub> | key ls <email>")
	}

	a, err := open(ctx, false)
	if err != nil {
		return err
	}
	defer a.close()

	user, err := a.store.GetUserByEmail(ctx, args[1])
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return fmt.Errorf("usuário %s não existe", args[1])
		}
		return err
	}

	switch args[0] {
	case "ls":
		keys, err := a.store.ListSSHKeys(ctx, user.ID)
		if err != nil {
			return err
		}
		w := table("APELIDO", "IMPRESSÃO DIGITAL", "CADASTRADA EM")
		for _, k := range keys {
			fmt.Fprintf(w, "%s\t%s\t%s\n", k.Label, k.Fingerprint, k.CreatedAt)
		}
		return w.Flush()

	case "add":
		if len(args) < 3 {
			return errors.New("uso: cyberlab key add <email> <arquivo.pub>")
		}
		data, err := os.ReadFile(args[2])
		if err != nil {
			return fmt.Errorf("ler %s: %w", args[2], err)
		}

		canonical, fingerprint, err := auth.ParsePublicKey(string(data))
		if err != nil {
			return err
		}

		exists, err := a.store.SSHKeyExists(ctx, fingerprint)
		if err != nil {
			return err
		}
		if exists {
			return errors.New("essa chave já está cadastrada")
		}

		if _, err := a.store.AddSSHKey(ctx, store.SSHKey{
			UserID:      user.ID,
			Label:       filepath.Base(args[2]),
			PublicKey:   canonical,
			Fingerprint: fingerprint,
		}); err != nil {
			return err
		}

		fmt.Printf("chave cadastrada para %s: %s\n", user.Email, fingerprint)
		return nil

	default:
		return fmt.Errorf("subcomando de key desconhecido: %s", args[0])
	}
}

// lerSenha pede a senha no terminal, com eco desligado e confirmação.
//
// Quando a entrada não é um terminal — script de provisionamento, pipe —, lê
// uma linha do stdin. Sem isso, automatizar o bootstrap exigiria passar a
// senha por argumento, onde ela ficaria visível no histórico e no ps.
func lerSenha(email string) (string, error) {
	if !term.IsTerminal(int(syscall.Stdin)) {
		linha, err := bufio.NewReader(os.Stdin).ReadString('\n')
		if err != nil && linha == "" {
			return "", fmt.Errorf("ler senha do stdin: %w", err)
		}
		return strings.TrimRight(linha, "\r\n"), nil
	}

	fmt.Fprintf(os.Stderr, "senha para %s: ", email)
	pw, err := term.ReadPassword(int(syscall.Stdin))
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return "", fmt.Errorf("ler senha: %w", err)
	}

	fmt.Fprint(os.Stderr, "repita: ")
	pw2, err := term.ReadPassword(int(syscall.Stdin))
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return "", fmt.Errorf("ler senha: %w", err)
	}
	if string(pw) != string(pw2) {
		return "", errors.New("as senhas não conferem")
	}
	return string(pw), nil
}

// cmdInvite gera um link de convite.
func cmdInvite(ctx context.Context, args []string) error {
	pos, rest := splitLeadingPositionals(args, 1)

	fs := flag.NewFlagSet("invite", flag.ContinueOnError)
	role := fs.String("papel", store.RoleStudent, "student ou instructor")
	if err := fs.Parse(rest); err != nil {
		return err
	}

	email := ""
	switch {
	case len(pos) > 0:
		email = pos[0]
	case fs.NArg() > 0:
		email = fs.Arg(0)
	}
	if email == "" {
		return errors.New("uso: cyberlab invite <email> [-papel student|instructor]")
	}

	a, err := open(ctx, false)
	if err != nil {
		return err
	}
	defer a.close()

	// O convite precisa de um autor; usa o primeiro instrutor cadastrado.
	users, err := a.store.ListUsers(ctx)
	if err != nil {
		return err
	}
	author := ""
	for _, u := range users {
		if u.IsInstructor() {
			author = u.ID
			break
		}
	}
	if author == "" {
		return errors.New("não há instrutor cadastrado: crie um com `cyberlab user add <email> -papel instructor`")
	}

	token, hashed, err := auth.NewToken()
	if err != nil {
		return err
	}
	if err := a.store.CreateInvite(ctx, hashed, email, *role, author, store.InviteTTL); err != nil {
		return err
	}

	base := strings.TrimSuffix(a.cfg.BaseURL, "/")
	fmt.Printf("convite para %s (%s), válido por %d dias:\n\n  %s/convite?token=%s\n\n",
		email, *role, int(store.InviteTTL.Hours()/24), base, token)
	fmt.Println("O link aparece uma única vez — o banco guarda apenas o hash.")
	return nil
}

func cmdUp(ctx context.Context, args []string) error {
	pos, rest := splitLeadingPositionals(args, 1)

	fs := flag.NewFlagSet("up", flag.ContinueOnError)
	owner := fs.String("dono", "", "e-mail do dono do lab (obrigatório)")
	if err := fs.Parse(rest); err != nil {
		return err
	}

	// Aceita o template antes ou depois das flags.
	template := ""
	switch {
	case len(pos) > 0:
		template = pos[0]
	case fs.NArg() > 0:
		template = fs.Arg(0)
	}
	if template == "" || *owner == "" {
		return errors.New("uso: cyberlab up <template> -dono <email>")
	}

	a, err := open(ctx, true)
	if err != nil {
		return err
	}
	defer a.close()

	user, err := a.store.GetUserByEmail(ctx, *owner)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return fmt.Errorf("usuário %s não existe: crie com `cyberlab user add %s`", *owner, *owner)
		}
		return err
	}

	fmt.Printf("provisionando %s para %s...\n", template, user.Email)
	prov, err := a.manager.Create(ctx, template, user.ID)
	if err != nil {
		return err
	}

	fmt.Printf("\nlab %s pronto — %d nós, %d redes\n\n", prov.Slug, len(prov.Nodes), len(prov.Networks))
	top, err := a.manager.Topology(ctx, prov.LabID)
	if err != nil {
		return err
	}
	return printTopology(top)
}

func cmdList(ctx context.Context) error {
	a, err := open(ctx, true)
	if err != nil {
		return err
	}
	defer a.close()

	labs, err := a.store.ListActiveLabs(ctx)
	if err != nil {
		return err
	}
	if len(labs) == 0 {
		fmt.Println("nenhum lab ativo")
		return nil
	}

	w := table("SLUG", "TEMPLATE", "DONO", "ESTADO", "TTL", "CRIADO")
	for _, l := range labs {
		ownerLabel := l.OwnerID
		if u, err := a.store.GetUser(ctx, l.OwnerID); err == nil {
			ownerLabel = u.Email
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%dh\t%s\n", l.Slug, l.Template, ownerLabel, l.Status, l.TTLHours, l.CreatedAt)
	}
	return w.Flush()
}

func cmdShow(ctx context.Context, args []string) error {
	if len(args) < 1 {
		return errors.New("uso: cyberlab show <slug>")
	}

	a, err := open(ctx, true)
	if err != nil {
		return err
	}
	defer a.close()

	l, err := a.store.GetLabBySlug(ctx, args[0])
	if err != nil {
		return labLookupError(args[0], err)
	}
	top, err := a.manager.Topology(ctx, l.ID)
	if err != nil {
		return err
	}
	return printTopology(top)
}

func cmdRemove(ctx context.Context, args []string) error {
	if len(args) < 1 {
		return errors.New("uso: cyberlab rm <slug>")
	}

	a, err := open(ctx, true)
	if err != nil {
		return err
	}
	defer a.close()

	l, err := a.store.GetLabBySlug(ctx, args[0])
	if err != nil {
		return labLookupError(args[0], err)
	}
	if err := a.manager.Destroy(ctx, l.ID); err != nil {
		return err
	}
	fmt.Printf("lab %s destruído\n", l.Slug)
	return nil
}

func cmdNet(ctx context.Context, args []string) error {
	if len(args) < 4 {
		return errors.New("uso: cyberlab net connect|disconnect <slug> <nó> <rede>")
	}

	a, err := open(ctx, true)
	if err != nil {
		return err
	}
	defer a.close()

	slug, node, network := args[1], args[2], args[3]
	l, err := a.store.GetLabBySlug(ctx, slug)
	if err != nil {
		return labLookupError(slug, err)
	}

	switch args[0] {
	case "connect":
		if err := a.manager.Provisioner.ConnectNode(ctx, l.ID, node, network); err != nil {
			return err
		}
		fmt.Printf("%s conectado à rede %s\n", node, network)
	case "disconnect":
		if err := a.manager.Provisioner.DisconnectNode(ctx, l.ID, node, network); err != nil {
			return err
		}
		fmt.Printf("%s desconectado da rede %s\n", node, network)
	default:
		return fmt.Errorf("uso: cyberlab net connect|disconnect <slug> <nó> <rede>")
	}
	return nil
}

// cmdExpose publica e despublica portas de um lab.
func cmdExpose(ctx context.Context, args []string) error {
	if len(args) < 2 {
		return errors.New("uso: cyberlab expose ls|add|rm ...")
	}

	a, err := open(ctx, true)
	if err != nil {
		return err
	}
	defer a.close()

	l, err := a.store.GetLabBySlug(ctx, args[1])
	if err != nil {
		return labLookupError(args[1], err)
	}

	switch args[0] {
	case "ls":
		items, err := a.exposer.List(ctx, l.ID)
		if err != nil {
			return err
		}
		w := table("ID", "NÓ", "PORTA", "MODO", "ENDEREÇO")
		for _, e := range items {
			fmt.Fprintf(w, "%s\t%s\t%d\t%s\t%s\n", e.ID[:8], e.Node, e.Port, e.Mode, e.Address)
		}
		return w.Flush()

	case "add":
		pos, rest := splitLeadingPositionals(args[2:], 2)

		fs := flag.NewFlagSet("expose add", flag.ContinueOnError)
		mode := fs.String("modo", store.ExposeSidecar, "sidecar, native ou http")
		sub := fs.String("sub", "", "subdomínio, só no modo http")
		if err := fs.Parse(rest); err != nil {
			return err
		}
		if len(pos) < 2 {
			return errors.New("uso: cyberlab expose add <slug> <nó> <porta> [-modo M] [-sub N]")
		}

		port, err := strconv.Atoi(pos[1])
		if err != nil {
			return fmt.Errorf("porta %q não é um número", pos[1])
		}

		// A CLI age em nome do dono do lab.
		res, err := a.exposer.Create(ctx, expose.Request{
			LabID: l.ID, Slug: l.Slug, Node: pos[0], Port: port,
			Mode: *mode, Subdomain: *sub, UserID: l.OwnerID,
		})
		if err != nil {
			return err
		}
		fmt.Printf("exposto: %s\n", res.Address)
		return nil

	case "rm":
		if len(args) < 3 {
			return errors.New("uso: cyberlab expose rm <slug> <id>")
		}
		items, err := a.exposer.List(ctx, l.ID)
		if err != nil {
			return err
		}
		for _, e := range items {
			if strings.HasPrefix(e.ID, args[2]) {
				if err := a.exposer.Remove(ctx, e.ID); err != nil {
					return err
				}
				fmt.Printf("exposição removida: %s:%d (%s)\n", e.Node, e.Port, e.Mode)
				return nil
			}
		}
		return fmt.Errorf("exposição %q não existe neste lab", args[2])

	default:
		return fmt.Errorf("subcomando de expose desconhecido: %s", args[0])
	}
}

// cmdMigrateSQLite traz os dados do banco antigo para o Postgres.
func cmdMigrateSQLite(ctx context.Context, args []string) error {
	if len(args) < 1 {
		return errors.New("uso: cyberlab migrate-sqlite <arquivo.db>")
	}

	a, err := open(ctx, false)
	if err != nil {
		return err
	}
	defer a.close()

	// O driver do SQLite só é carregado aqui, no único comando que precisa
	// dele — o resto do sistema já não fala SQLite.
	rep, err := a.store.ImportFromSQLite(ctx, args[0], func(path string) (*sql.DB, error) {
		return sql.Open("sqlite", path+"?_pragma=journal_mode(WAL)")
	})
	if err != nil {
		return err
	}

	fmt.Printf("importados: %d usuário(s), %d chave(s) SSH, %d convite(s)\n",
		rep.Users, rep.SSHKeys, rep.Invites)
	if rep.Ignorados > 0 {
		fmt.Printf("ignorados: %d usuário(s) que já existiam no destino\n", rep.Ignorados)
	}
	return nil
}

func cmdReap(ctx context.Context) error {
	a, err := open(ctx, true)
	if err != nil {
		return err
	}
	defer a.close()

	expired, err := a.store.ListExpiredLabs(ctx)
	if err != nil {
		return err
	}
	if len(expired) == 0 {
		fmt.Println("nenhum lab expirado")
		return nil
	}

	for _, l := range expired {
		if err := a.manager.Destroy(ctx, l.ID); err != nil {
			fmt.Fprintf(os.Stderr, "falha ao remover %s: %v\n", l.Slug, err)
			continue
		}
		fmt.Printf("removido: %s (%s)\n", l.Slug, l.Template)
	}
	return nil
}

func printTopology(t *lab.Topology) error {
	fmt.Printf("lab %s — template %s\n\n", t.Slug, t.Template)

	w := table("NÓ", "ESTADO", "IMAGEM", "REDES")
	for _, n := range t.Nodes {
		var nets []string
		for _, nn := range n.Networks {
			nets = append(nets, fmt.Sprintf("%s(%s)", nn.Name, nn.IPv4))
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", n.Name, n.State, n.Image, strings.Join(nets, " "))
	}
	if err := w.Flush(); err != nil {
		return err
	}

	fmt.Println()
	w = table("REDE", "SUB-REDE", "ISOLADA", "MEMBROS")
	for _, n := range t.Networks {
		isolated := "não"
		if n.Internal {
			isolated = "sim"
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", n.Name, n.Subnet, isolated, strings.Join(n.Members, " "))
	}
	return w.Flush()
}

// splitLeadingPositionals separa até n argumentos posicionais do início da
// lista, devolvendo o resto para o parser de flags.
//
// Existe porque o pacote flag para de parsear no primeiro argumento que não é
// flag: sem isto, `up <template> -dono x` descartaria a flag em silêncio, que
// é pior que um erro.
func splitLeadingPositionals(args []string, n int) (positionals, rest []string) {
	rest = args
	for len(positionals) < n && len(rest) > 0 && !strings.HasPrefix(rest[0], "-") {
		positionals = append(positionals, rest[0])
		rest = rest[1:]
	}
	return positionals, rest
}

func table(headers ...string) *tabwriter.Writer {
	w := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
	fmt.Fprintln(w, strings.Join(headers, "\t"))
	return w
}

func labLookupError(slug string, err error) error {
	if errors.Is(err, store.ErrNotFound) {
		return fmt.Errorf("lab %q não existe", slug)
	}
	return err
}
