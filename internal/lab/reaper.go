package lab

import (
	"context"
	"log/slog"
	"time"
)

// Reaper destrói labs cujo TTL expirou.
//
// Não é otimização: sem ele, cada lab esquecido segura CPU, memória e sub-rede
// no VPS até a máquina parar de aceitar novos. O TTL é declarado por template
// e renovado toda vez que o aluno interage com o lab.
type Reaper struct {
	Manager *Manager
	Log     *slog.Logger

	// Interval é a frequência da varredura.
	Interval time.Duration
}

// DefaultReapInterval é usado quando Interval não é informado.
const DefaultReapInterval = 5 * time.Minute

// Run bloqueia até o contexto ser cancelado.
func (r *Reaper) Run(ctx context.Context) error {
	interval := r.Interval
	if interval <= 0 {
		interval = DefaultReapInterval
	}

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			r.reapOnce(ctx)
		}
	}
}

func (r *Reaper) reapOnce(ctx context.Context) {
	expired, err := r.Manager.Store.ListExpiredLabs(ctx)
	if err != nil {
		r.Log.Error("listar labs expirados", "error", err)
		return
	}
	if len(expired) == 0 {
		return
	}

	r.Log.Info("removendo labs expirados", "count", len(expired))
	for _, l := range expired {
		// Um lab que falha não pode interromper a limpeza dos outros.
		if err := r.Manager.Destroy(ctx, l.ID); err != nil {
			r.Log.Error("destruir lab expirado", "lab", l.Slug, "error", err)
			continue
		}
		r.Log.Info("lab expirado removido", "lab", l.Slug, "template", l.Template, "ttl_hours", l.TTLHours)
	}
}
