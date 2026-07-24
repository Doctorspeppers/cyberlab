package api

import (
	"context"
	"net/http"
	"time"
)

type healthResponse struct {
	Status    string            `json:"status"` // ok | degraded
	Version   string            `json:"version"`
	Checks    map[string]string `json:"checks"`
	DockerAPI string            `json:"docker_version,omitempty"`
	CheckedAt string            `json:"checked_at"`
}

// handleHealth reporta se as duas dependências duras do cyberlabd respondem:
// o banco e o daemon Docker. Sem qualquer uma das duas a plataforma não
// funciona, então uma falha aqui devolve 503 — é o que um balanceador ou o
// healthcheck do compose precisa ver.
func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	resp := healthResponse{
		Status:    "ok",
		Version:   s.Version,
		Checks:    map[string]string{},
		CheckedAt: time.Now().UTC().Format(time.RFC3339),
	}

	if err := s.Store.Health(ctx); err != nil {
		resp.Status = "degraded"
		resp.Checks["database"] = err.Error()
	} else {
		resp.Checks["database"] = "ok"
	}

	if err := s.Docker.Health(ctx); err != nil {
		resp.Status = "degraded"
		resp.Checks["docker"] = err.Error()
	} else {
		resp.Checks["docker"] = "ok"
		if v, err := s.Docker.ServerVersion(ctx); err == nil {
			resp.DockerAPI = v
		}
	}

	status := http.StatusOK
	if resp.Status != "ok" {
		status = http.StatusServiceUnavailable
		s.Log.Warn("healthcheck degradado", "checks", resp.Checks)
	}

	writeJSON(w, status, resp)
}
