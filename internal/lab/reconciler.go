package lab

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/docker/docker/api/types/container"

	"github.com/Doctorspeppers/cyberlab/internal/dockerx"
	"github.com/Doctorspeppers/cyberlab/internal/store"
)

// Change é uma mudança observada num lab, publicada para quem estiver ouvindo
// — hoje o log, a partir da fase 3 o painel via WebSocket.
type Change struct {
	LabID  string `json:"lab_id"`
	Node   string `json:"node,omitempty"`
	Type   string `json:"type"`   // container | network
	Action string `json:"action"` // start, die, destroy, connect, disconnect...
	At     string `json:"at"`
}

// Reconciler mantém o banco alinhado com a realidade do Docker.
//
// Trabalha por dois caminhos que se complementam: o stream de eventos do
// daemon, que dá reação imediata, e uma varredura periódica, que corrige o que
// o stream possa ter perdido — durante uma reconexão, por exemplo.
type Reconciler struct {
	Docker      *dockerx.Client
	Store       *store.Store
	Provisioner *Provisioner
	Log         *slog.Logger

	// SweepInterval é o intervalo da varredura de correção.
	SweepInterval time.Duration

	mu   sync.RWMutex
	subs map[int]chan Change
	next int
}

// DefaultSweepInterval é usado quando SweepInterval não é informado.
const DefaultSweepInterval = 30 * time.Second

// Subscribe registra um ouvinte de mudanças. A função devolvida cancela a
// inscrição e fecha o canal.
func (r *Reconciler) Subscribe() (<-chan Change, func()) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.subs == nil {
		r.subs = map[int]chan Change{}
	}
	id := r.next
	r.next++

	// Buffer para que um ouvinte lento não segure o laço de eventos.
	ch := make(chan Change, 32)
	r.subs[id] = ch

	return ch, func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		if c, ok := r.subs[id]; ok {
			delete(r.subs, id)
			close(c)
		}
	}
}

func (r *Reconciler) publish(c Change) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	for _, ch := range r.subs {
		select {
		case ch <- c:
		default:
			// Ouvinte lento perde o evento em vez de travar todo mundo. A
			// varredura periódica corrige o estado dele depois.
		}
	}
}

// Run bloqueia até o contexto ser cancelado, reagindo a eventos e varrendo
// periodicamente.
func (r *Reconciler) Run(ctx context.Context) error {
	interval := r.SweepInterval
	if interval <= 0 {
		interval = DefaultSweepInterval
	}

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	events, errs := r.Docker.WatchEvents(ctx)

	// Uma varredura logo na subida alinha o banco com o que sobreviveu ao
	// restart anterior.
	if err := r.Sweep(ctx); err != nil {
		r.Log.Error("varredura inicial falhou", "error", err)
	}

	for {
		select {
		case <-ctx.Done():
			return nil

		case err := <-errs:
			if err != nil && ctx.Err() == nil {
				// Perder o stream não é fatal: a varredura continua
				// mantendo o estado correto, só que com mais latência.
				r.Log.Error("stream de eventos do Docker caiu; seguindo apenas com a varredura periódica", "error", err)
				events = nil
			}

		case ev, ok := <-events:
			if !ok {
				events = nil
				continue
			}
			r.handle(ctx, ev)

		case <-ticker.C:
			if err := r.Sweep(ctx); err != nil {
				r.Log.Error("varredura falhou", "error", err)
			}
		}
	}
}

func (r *Reconciler) handle(ctx context.Context, ev dockerx.Event) {
	if ev.LabID == "" {
		return
	}

	r.publish(Change{
		LabID:  ev.LabID,
		Node:   ev.Node,
		Type:   ev.Type,
		Action: ev.Action,
		At:     time.Now().UTC().Format(time.RFC3339),
	})

	// Só as transições que mudam o estado agregado do lab tocam o banco; o
	// resto é ruído para quem só quer saber se o lab está de pé.
	switch ev.Action {
	case "start", "die", "destroy", "stop":
		if err := r.syncLabStatus(ctx, ev.LabID); err != nil {
			r.Log.Error("sincronizar estado do lab", "lab", ev.LabID, "error", err)
		}
	}
}

// Sweep compara os labs registrados como ativos com o que existe no Docker.
func (r *Reconciler) Sweep(ctx context.Context) error {
	labs, err := r.Store.ListActiveLabs(ctx)
	if err != nil {
		return err
	}
	for _, l := range labs {
		if err := r.syncLabStatus(ctx, l.ID); err != nil {
			r.Log.Error("sincronizar estado do lab", "lab", l.Slug, "error", err)
		}
	}
	return nil
}

// syncLabStatus deriva o estado do lab a partir dos containers que existem de
// fato.
func (r *Reconciler) syncLabStatus(ctx context.Context, labID string) error {
	containers, err := r.Docker.ListLabContainers(ctx, labID)
	if err != nil {
		return err
	}

	// Só os nós do template contam pro estado do lab. Sidecars (proxy de
	// exposição, captura de tráfego) têm ciclo de vida próprio — uma captura
	// que termina normalmente (ou um proxy removido) não pode fazer o lab
	// inteiro aparecer como "failed" pro aluno.
	nodes := make([]container.Summary, 0, len(containers))
	for _, c := range containers {
		if c.Labels[dockerx.LabelRole] == dockerx.RoleNode {
			nodes = append(nodes, c)
		}
	}

	// Sem nó nenhum, o lab sumiu do Docker — encerra o registro em vez de
	// deixá-lo eternamente "running" no painel.
	if len(nodes) == 0 {
		return r.Store.MarkDestroyed(ctx, labID)
	}

	running := 0
	for _, c := range nodes {
		if c.State == "running" {
			running++
		}
	}

	status := store.LabStopped
	switch {
	case running == len(nodes):
		status = store.LabRunning
	case running > 0:
		// Parte no ar, parte caída: não é "running", e chamar de "stopped"
		// esconderia o problema de quem olha a lista.
		status = store.LabFailed
	}

	err = r.Store.UpdateLabStatus(ctx, labID, status)
	if err == store.ErrNotFound {
		return nil // lab existe no Docker mas não no banco; a CLI pode tê-lo criado
	}
	return err
}
