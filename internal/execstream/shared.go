package execstream

import (
	"context"
	"crypto/rand"
	"encoding/base32"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sort"
	"sync"
	"time"

	"github.com/Doctorspeppers/cyberlab/internal/dockerx"
)

// ErrSessionNotFound é devolvido quando a sessão não existe ou já encerrou.
var ErrSessionNotFound = errors.New("sessão compartilhada não encontrada")

// ErrNotDriver é devolvido quando quem não tem o teclado tenta digitar.
var ErrNotDriver = errors.New("você está apenas assistindo esta sessão")

const (
	// scrollbackBytes é quanto da saída recente guardamos para mostrar a quem
	// entra depois. Sem isso o professor chega numa tela preta e precisa pedir
	// ao aluno para repetir o que fez.
	scrollbackBytes = 64 << 10

	// viewerBuffer é quantos blocos de saída um participante pode ficar
	// devendo antes de ser desconectado.
	//
	// Descartar bytes seria pior que desconectar: terminal é um fluxo com
	// estado, e um buraco no meio de uma sequência ANSI embaralha a tela sem
	// avisar. Melhor sair e reentrar, que reenvia o scrollback.
	viewerBuffer = 64
)

// Role é o que um participante pode fazer na sessão.
type Role string

const (
	// RoleDriver digita e vê.
	RoleDriver Role = "driver"
	// RoleViewer apenas vê.
	RoleViewer Role = "viewer"
)

// Participant é alguém anexado à sessão.
type Participant struct {
	UserID string `json:"user_id"`
	Name   string `json:"name"`
	Role   Role   `json:"role"`
}

// Event é uma mensagem de controle enviada aos participantes.
type Event struct {
	Type string `json:"type"` // participants | driver | notice | closed
	// Participants acompanha o tipo "participants".
	Participants []Participant `json:"participants,omitempty"`
	// Driver acompanha o tipo "driver".
	Driver string `json:"driver,omitempty"`
	// Text acompanha "notice" e "closed".
	Text string `json:"text,omitempty"`
}

// SharedSession é um terminal que várias pessoas acompanham ao mesmo tempo.
//
// Uma única execução no container, com a saída distribuída para todos os
// anexados. A entrada vem de um só — quem tem o teclado —, porque dois
// digitando no mesmo shell produz uma linha de comando embaralhada, não
// colaboração.
type SharedSession struct {
	ID       string
	JoinCode string
	LabID    string
	Slug     string
	Node     string
	OwnerID  string
	Started  time.Time

	log *slog.Logger

	mu       sync.RWMutex
	exec     *dockerx.ExecSession
	viewers  map[int]*viewer
	nextID   int
	driverID string
	// scrollback guarda a saída recente para reenviar a quem entra depois.
	scrollback []byte
	closed     bool
	cancel     context.CancelFunc
}

type viewer struct {
	id     int
	userID string
	name   string
	out    chan []byte
	events chan Event
}

// Size são as dimensões relatadas por um participante.
type viewerSize struct{ rows, cols uint }

// Registry guarda as sessões compartilhadas ativas.
//
// Vive em memória e, portanto, existe só dentro do processo do painel. O
// bastion SSH é outro processo e não alcança estas sessões: entrar por SSH numa
// sessão compartilhada exigiria coordenação entre os dois, o que fica para
// depois.
type Registry struct {
	Streamer *Streamer
	Log      *slog.Logger

	mu       sync.RWMutex
	sessions map[string]*SharedSession
	byCode   map[string]*SharedSession
	sizes    map[string]map[int]viewerSize
}

// NewRegistry monta um registro vazio.
func NewRegistry(s *Streamer, log *slog.Logger) *Registry {
	return &Registry{
		Streamer: s,
		Log:      log,
		sessions: map[string]*SharedSession{},
		byCode:   map[string]*SharedSession{},
		sizes:    map[string]map[int]viewerSize{},
	}
}

// Open cria uma sessão compartilhada num nó, com o dono já como quem digita.
//
// A autorização é a mesma do terminal solo: quem não pode abrir um shell no nó
// também não pode compartilhá-lo.
func (r *Registry) Open(ctx context.Context, userID, slug, node string) (*SharedSession, error) {
	target, err := r.Streamer.Resolve(ctx, userID, slug, node)
	if err != nil {
		return nil, err
	}

	// Uma sessão por nó: abrir a segunda deixaria dois shells disputando o
	// mesmo terminal, e quem entrasse pelo código não saberia em qual caiu.
	r.mu.RLock()
	for _, s := range r.sessions {
		if s.LabID == target.LabID && s.Node == node {
			r.mu.RUnlock()
			return s, nil
		}
	}
	r.mu.RUnlock()

	id, err := randomToken(16)
	if err != nil {
		return nil, err
	}
	code, err := randomToken(4)
	if err != nil {
		return nil, err
	}

	// O contexto da sessão não é o da requisição: ela sobrevive ao fim da
	// chamada HTTP que a criou e só termina quando o dono encerra ou o último
	// participante sai.
	sessCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))

	execSess, err := r.Streamer.Docker.Exec(sessCtx, dockerx.ExecSpec{
		ContainerID: target.ContainerID,
		Cmd:         []string{target.Shell},
		TTY:         true,
		Env:         []string{"TERM=xterm-256color"},
	})
	if err != nil {
		cancel()
		return nil, err
	}

	s := &SharedSession{
		ID:       id,
		JoinCode: code,
		LabID:    target.LabID,
		Slug:     target.Slug,
		Node:     target.Node,
		OwnerID:  userID,
		Started:  time.Now(),
		log:      r.Log.With("sessao", id, "lab", target.Slug, "node", target.Node),
		exec:     execSess,
		viewers:  map[int]*viewer{},
		driverID: userID,
		cancel:   cancel,
	}

	r.mu.Lock()
	r.sessions[id] = s
	r.byCode[code] = s
	r.sizes[id] = map[int]viewerSize{}
	r.mu.Unlock()

	go r.pump(sessCtx, s)

	s.log.Info("sessão compartilhada aberta", "dono", userID, "codigo", code)
	return s, nil
}

// pump lê a saída do container uma vez e a distribui para todos.
func (r *Registry) pump(ctx context.Context, s *SharedSession) {
	defer r.Close(s.ID, "a sessão foi encerrada")

	buf := make([]byte, 32<<10)
	reader := s.exec.Reader()

	for {
		n, err := reader.Read(buf)
		if n > 0 {
			chunk := make([]byte, n)
			copy(chunk, buf[:n])
			s.broadcast(chunk)
		}
		if err != nil {
			if err != io.EOF && ctx.Err() == nil {
				s.log.Debug("leitura da sessão terminou", "error", err)
			}
			return
		}
	}
}

func (s *SharedSession) broadcast(chunk []byte) {
	s.mu.Lock()

	// Anexa ao scrollback, mantendo o teto.
	s.scrollback = append(s.scrollback, chunk...)
	if len(s.scrollback) > scrollbackBytes {
		s.scrollback = s.scrollback[len(s.scrollback)-scrollbackBytes:]
	}

	var lentos []*viewer
	for _, v := range s.viewers {
		select {
		case v.out <- chunk:
		default:
			lentos = append(lentos, v)
		}
	}
	s.mu.Unlock()

	// Participante que não consegue acompanhar é desconectado fora do lock,
	// para não travar quem está bem.
	for _, v := range lentos {
		s.log.Info("participante lento desconectado", "usuario", v.userID)
		s.detach(v.id)
	}
}

// Attach anexa um participante. Devolve os canais de saída e de eventos, e a
// função que o desanexa.
func (r *Registry) Attach(sessionID, userID, name string, canDrive bool) (
	out <-chan []byte, events <-chan Event, scrollback []byte, detach func(), err error,
) {
	r.mu.RLock()
	s := r.sessions[sessionID]
	r.mu.RUnlock()

	if s == nil {
		return nil, nil, nil, nil, ErrSessionNotFound
	}

	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil, nil, nil, nil, ErrSessionNotFound
	}

	s.nextID++
	v := &viewer{
		id:     s.nextID,
		userID: userID,
		name:   name,
		out:    make(chan []byte, viewerBuffer),
		events: make(chan Event, 16),
	}
	s.viewers[v.id] = v

	// Quem entra recebe a saída recente, em vez de uma tela preta.
	history := make([]byte, len(s.scrollback))
	copy(history, s.scrollback)
	s.mu.Unlock()

	if canDrive {
		// O instrutor não toma o teclado automaticamente: ele entra
		// assistindo e pede quando quiser, para não interromper o aluno no
		// meio de um comando.
		s.log.Info("participante entrou podendo assumir o teclado", "usuario", userID)
	}

	s.notifyParticipants()

	return v.out, v.events, history, func() { s.detach(v.id) }, nil
}

func (s *SharedSession) detach(viewerID int) {
	s.mu.Lock()
	v := s.viewers[viewerID]
	if v == nil {
		s.mu.Unlock()
		return
	}
	delete(s.viewers, viewerID)
	close(v.out)
	close(v.events)
	restam := len(s.viewers)
	s.mu.Unlock()

	s.notifyParticipants()

	if restam == 0 {
		// Ninguém assistindo: o shell segue vivo por um tempo, para o dono
		// reconectar sem perder o que estava fazendo.
		s.log.Info("sessão sem participantes")
	}
}

// Write envia entrada ao container, se quem manda tiver o teclado.
func (s *SharedSession) Write(userID string, p []byte) error {
	s.mu.RLock()
	driver := s.driverID
	closed := s.closed
	s.mu.RUnlock()

	if closed {
		return ErrSessionNotFound
	}
	if driver != userID {
		return ErrNotDriver
	}
	_, err := s.exec.Write(p)
	return err
}

// SetDriver passa o teclado. Só o dono e instrutores podem chamar — a checagem
// fica no handler, que conhece o papel de quem pediu.
func (s *SharedSession) SetDriver(userID, name string) {
	s.mu.Lock()
	s.driverID = userID
	s.mu.Unlock()

	s.log.Info("teclado passou de mão", "para", userID)
	s.emit(Event{Type: "driver", Driver: userID,
		Text: fmt.Sprintf("%s está digitando agora", name)})
	s.notifyParticipants()
}

// DriverID diz quem tem o teclado.
func (s *SharedSession) DriverID() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.driverID
}

// Resize ajusta o terminal do container.
//
// Usa as MENORES dimensões entre os participantes. Com tamanhos diferentes,
// respeitar o maior cortaria a tela de quem tem a janela menor — e quem está
// assistindo para ajudar é justamente quem não pode perder pedaço.
func (r *Registry) Resize(ctx context.Context, sessionID string, viewerID int, rows, cols uint) {
	r.mu.Lock()
	s := r.sessions[sessionID]
	if s == nil {
		r.mu.Unlock()
		return
	}
	sizes := r.sizes[sessionID]
	if sizes == nil {
		sizes = map[int]viewerSize{}
		r.sizes[sessionID] = sizes
	}
	if rows > 0 && cols > 0 {
		sizes[viewerID] = viewerSize{rows, cols}
	}

	minRows, minCols := uint(0), uint(0)
	for _, sz := range sizes {
		if minRows == 0 || sz.rows < minRows {
			minRows = sz.rows
		}
		if minCols == 0 || sz.cols < minCols {
			minCols = sz.cols
		}
	}
	r.mu.Unlock()

	if minRows > 0 && minCols > 0 {
		if err := s.exec.Resize(ctx, minRows, minCols); err != nil {
			s.log.Debug("redimensionar sessão compartilhada", "error", err)
		}
	}
}

func (s *SharedSession) notifyParticipants() {
	s.emit(Event{Type: "participants", Participants: s.Participants()})
}

// Participants lista quem está anexado, com o papel de cada um.
func (s *SharedSession) Participants() []Participant {
	s.mu.RLock()
	defer s.mu.RUnlock()

	// Uma pessoa pode ter duas abas abertas; a lista mostra pessoas, não
	// conexões.
	porUsuario := map[string]Participant{}
	for _, v := range s.viewers {
		role := RoleViewer
		if v.userID == s.driverID {
			role = RoleDriver
		}
		porUsuario[v.userID] = Participant{UserID: v.userID, Name: v.name, Role: role}
	}

	out := make([]Participant, 0, len(porUsuario))
	for _, p := range porUsuario {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func (s *SharedSession) emit(e Event) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	for _, v := range s.viewers {
		select {
		case v.events <- e:
		default:
			// Evento de controle perdido não corrompe a tela; a próxima
			// atualização corrige a lista.
		}
	}
}

// Get devolve uma sessão pelo ID.
func (r *Registry) Get(sessionID string) (*SharedSession, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	s, ok := r.sessions[sessionID]
	return s, ok
}

// ByCode devolve uma sessão pelo código curto de entrada.
func (r *Registry) ByCode(code string) (*SharedSession, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	s, ok := r.byCode[code]
	return s, ok
}

// List devolve as sessões visíveis para quem pergunta: o instrutor vê todas, o
// aluno vê as dos próprios labs.
func (r *Registry) List(ctx context.Context, userID string, isInstructor bool) []*SharedSession {
	r.mu.RLock()
	all := make([]*SharedSession, 0, len(r.sessions))
	for _, s := range r.sessions {
		all = append(all, s)
	}
	r.mu.RUnlock()

	out := make([]*SharedSession, 0, len(all))
	for _, s := range all {
		if isInstructor || s.OwnerID == userID {
			out = append(out, s)
			continue
		}
		// Aluno convidado para a sessão de outro lab também precisa vê-la.
		for _, p := range s.Participants() {
			if p.UserID == userID {
				out = append(out, s)
				break
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Started.Before(out[j].Started) })
	return out
}

// Close encerra a sessão e avisa os participantes.
func (r *Registry) Close(sessionID, motivo string) {
	r.mu.Lock()
	s := r.sessions[sessionID]
	if s == nil {
		r.mu.Unlock()
		return
	}
	delete(r.sessions, sessionID)
	delete(r.byCode, s.JoinCode)
	delete(r.sizes, sessionID)
	r.mu.Unlock()

	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.closed = true
	viewers := make([]*viewer, 0, len(s.viewers))
	for _, v := range s.viewers {
		viewers = append(viewers, v)
	}
	s.mu.Unlock()

	for _, v := range viewers {
		select {
		case v.events <- Event{Type: "closed", Text: motivo}:
		default:
		}
	}

	s.exec.Close()
	s.cancel()
	s.log.Info("sessão compartilhada encerrada", "motivo", motivo)
}

// CloseAll encerra tudo, usado no shutdown do processo.
func (r *Registry) CloseAll() {
	r.mu.RLock()
	ids := make([]string, 0, len(r.sessions))
	for id := range r.sessions {
		ids = append(ids, id)
	}
	r.mu.RUnlock()

	for _, id := range ids {
		r.Close(id, "o servidor está reiniciando")
	}
}

// randomToken devolve um identificador legível em voz alta — o código de
// entrada é ditado em sala.
func randomToken(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("sortear identificador de sessão: %w", err)
	}
	enc := base32.StdEncoding.WithPadding(base32.NoPadding)
	return enc.EncodeToString(b), nil
}
