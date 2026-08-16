package lab

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/Doctorspeppers/cyberlab/internal/dockerx"
	"github.com/Doctorspeppers/cyberlab/internal/store"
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

// orphanNetworkGracePeriod é o quanto uma rede sem lab correspondente no
// banco precisa ter de idade antes de ser considerada órfã, não uma rede
// recém-criada por um provisionamento ainda em andamento — `create()`
// (manager.go) cria as redes no Docker *antes* de gravar o registro no
// banco, então uma janela onde a rede existe sem o lab ainda existir na
// tabela é esperada e normal, não é sinal de vazamento. 15min é bem mais
// que qualquer provisionamento real leva.
const orphanNetworkGracePeriod = 15 * time.Minute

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
			r.purgeSessions(ctx)
			r.reapOrphanNetworks(ctx)
		}
	}
}

// purgeSessions remove sessões vencidas. Elas já não autenticam ninguém — o
// UserBySession filtra por validade — mas sem limpeza a tabela só cresce.
func (r *Reaper) purgeSessions(ctx context.Context) {
	n, err := r.Manager.Store.PurgeExpiredSessions(ctx)
	if err != nil {
		r.Log.Error("limpar sessões expiradas", "error", err)
		return
	}
	if n > 0 {
		r.Log.Info("sessões expiradas removidas", "count", n)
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

// reapOrphanNetworks varre redes do Docker que carregam o rótulo do
// CyberLab mas não têm mais lab correspondente vivo no banco — o próprio
// registro de labels de dockerx.go diz que "são elas, e não o banco, a
// fonte da verdade sobre o que existe", o que também significa que um
// registro de banco perdido (provisionamento cria a rede antes de gravar o
// lab; se o INSERT falhar ou o processo morrer bem nesse meio, ver o
// comentário em create(), manager.go) deixa a rede pra sempre fora do
// alcance de reapOnce/ListExpiredLabs, que só enxergam o que está no banco.
// Achado em 2026-08-15: 6 redes `cltest-*` (labs de teste do editor de
// cenários, TestLabTTLHours=1) ficaram órfãs assim por dias.
//
// Uma rede compartilhada (dockerx.RoleShared) nunca carrega LabelLabID —
// por isso não aparece aqui, o mesmo motivo que já a protege de
// ListLabNetworks/Destroy.
func (r *Reaper) reapOrphanNetworks(ctx context.Context) {
	nets, err := r.Manager.Provisioner.Docker.ListManagedNetworks(ctx)
	if err != nil {
		r.Log.Error("listar redes gerenciadas", "error", err)
		return
	}

	for _, n := range nets {
		labID := n.Labels[dockerx.LabelLabID]
		if labID == "" {
			continue // rede compartilhada, ou algo sem o rótulo esperado — não mexer
		}

		orphaned, reason := r.isOrphanNetwork(ctx, labID)
		if !orphaned {
			continue
		}

		detail, err := r.Manager.Provisioner.Docker.InspectNetwork(ctx, n.ID)
		if err != nil {
			r.Log.Error("inspecionar rede candidata a órfã", "network", n.Name, "error", err)
			continue
		}
		if len(detail.Containers) > 0 {
			continue // ainda em uso — não é uma rede solta, seja lá o que diga o banco
		}
		if time.Since(detail.Created) < orphanNetworkGracePeriod {
			continue // pode ser um provisionamento em andamento — dar mais tempo
		}

		if err := r.Manager.Provisioner.Docker.RemoveNetwork(ctx, n.ID); err != nil {
			r.Log.Error("remover rede órfã", "network", n.Name, "lab_id", labID, "reason", reason, "error", err)
			continue
		}
		r.Log.Info("rede órfã removida", "network", n.Name, "lab_id", labID,
			"slug", n.Labels[dockerx.LabelLabSlug], "reason", reason)
	}
}

// isOrphanNetwork decide se labID justifica remover a rede: ou o lab nunca
// existiu no banco (o INSERT de create() falhou ou nunca rodou — o caso das
// redes cltest-*), ou já foi marcado destruído mas a remoção da rede em si
// falhou (Destroy/Provisioner.Destroy não são atômicos com o banco).
func (r *Reaper) isOrphanNetwork(ctx context.Context, labID string) (orphaned bool, reason string) {
	l, err := r.Manager.Store.GetLab(ctx, labID)
	if errors.Is(err, store.ErrNotFound) {
		return true, "sem registro no banco"
	}
	if err != nil {
		r.Log.Error("consultar lab pra checar rede órfã", "lab_id", labID, "error", err)
		return false, ""
	}
	if !l.Active() {
		return true, "lab já destruído"
	}
	return false, ""
}
