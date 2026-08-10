package lab

import (
	"context"
	"log/slog"
	"time"
)

// CatalogRefresher relê o catálogo periodicamente.
//
// É rede de segurança, não o caminho principal: publicar ou arquivar um
// cenário já dispara um Reload síncrono. Isto cobre o que aquele caminho não
// alcança — edição de arquivo em disco (que hoje só entra sem reiniciar
// porque Reload aceita ser chamado de novo) e desvio entre instâncias, se
// algum dia houver mais de um cyberlabd.
type CatalogRefresher struct {
	Catalog *Catalog
	Log     *slog.Logger

	// Interval é a frequência da releitura.
	Interval time.Duration
}

// DefaultCatalogRefreshInterval é usado quando Interval não é informado.
const DefaultCatalogRefreshInterval = time.Minute

// Run bloqueia até o contexto ser cancelado.
func (r *CatalogRefresher) Run(ctx context.Context) error {
	interval := r.Interval
	if interval <= 0 {
		interval = DefaultCatalogRefreshInterval
	}

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			if err := r.Catalog.Reload(ctx); err != nil {
				r.Log.Error("recarregar catálogo", "error", err)
				continue
			}
			for _, p := range r.Catalog.Problems() {
				r.Log.Warn("item do catálogo com problema", "origem", p.Source, "nome", p.Name, "error", p.Err)
			}
		}
	}
}
