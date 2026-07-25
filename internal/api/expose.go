package api

import (
	"errors"
	"net/http"
	"time"

	"github.com/Doctorspeppers/cyberlab/internal/expose"
	"github.com/Doctorspeppers/cyberlab/internal/store"
)

type exposureView struct {
	ID      string `json:"id"`
	Node    string `json:"node"`
	Port    int    `json:"port"`
	Mode    string `json:"mode"`
	Address string `json:"address"`
	// HostPort é 0 no modo http, que não consome porta de host.
	HostPort  int    `json:"host_port,omitempty"`
	Subdomain string `json:"subdomain,omitempty"`
	CreatedAt string `json:"created_at"`
}

func toExposureView(r expose.Result) exposureView {
	return exposureView{
		ID:        r.ID,
		Node:      r.Node,
		Port:      r.Port,
		Mode:      r.Mode,
		Address:   r.Address,
		HostPort:  r.HostPort,
		Subdomain: r.Subdomain,
		CreatedAt: r.CreatedAt.Format(time.RFC3339),
	}
}

func (s *Server) handleListExposures(w http.ResponseWriter, r *http.Request) {
	if s.Expose == nil {
		writeError(w, http.StatusServiceUnavailable, "exposição de serviços indisponível")
		return
	}

	l, ok := s.labFromPath(w, r)
	if !ok {
		return
	}

	items, err := s.Expose.List(r.Context(), l.ID)
	if err != nil {
		s.Log.Error("listar exposições", "lab", l.Slug, "error", err)
		writeError(w, http.StatusInternalServerError, "erro ao listar as exposições")
		return
	}

	out := make([]exposureView, 0, len(items))
	for _, e := range items {
		out = append(out, toExposureView(e))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleCreateExposure(w http.ResponseWriter, r *http.Request) {
	if s.Expose == nil {
		writeError(w, http.StatusServiceUnavailable, "exposição de serviços indisponível")
		return
	}

	l, ok := s.labFromPath(w, r)
	if !ok {
		return
	}

	var req struct {
		Node      string `json:"node"`
		Port      int    `json:"port"`
		Mode      string `json:"mode"`
		Subdomain string `json:"subdomain"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.Node == "" || req.Port == 0 {
		writeError(w, http.StatusBadRequest, "informe o nó e a porta")
		return
	}
	if req.Mode == "" {
		// Sidecar é o padrão porque é instantâneo e não derruba o container.
		req.Mode = store.ExposeSidecar
	}

	res, err := s.Expose.Create(r.Context(), expose.Request{
		LabID:     l.ID,
		Slug:      l.Slug,
		Node:      req.Node,
		Port:      req.Port,
		Mode:      req.Mode,
		Subdomain: req.Subdomain,
		UserID:    userFrom(r).ID,
	})
	if err != nil {
		if errors.Is(err, expose.ErrNoPortAvailable) {
			writeError(w, http.StatusServiceUnavailable, err.Error())
			return
		}
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	if err := s.Store.TouchLab(r.Context(), l.ID); err != nil && !errors.Is(err, store.ErrNotFound) {
		s.Log.Error("renovar atividade do lab", "lab", l.Slug, "error", err)
	}

	writeJSON(w, http.StatusCreated, toExposureView(*res))
}

func (s *Server) handleDeleteExposure(w http.ResponseWriter, r *http.Request) {
	if s.Expose == nil {
		writeError(w, http.StatusServiceUnavailable, "exposição de serviços indisponível")
		return
	}

	l, ok := s.labFromPath(w, r)
	if !ok {
		return
	}

	id := pathParam(r, "id")

	// Confirma que a exposição é deste lab: sem isso, saber o ID bastaria
	// para remover a exposição de outro aluno.
	e, err := s.Store.GetExposure(r.Context(), id)
	if err != nil || e.LabID != l.ID {
		writeError(w, http.StatusNotFound, "exposição não encontrada")
		return
	}

	if err := s.Expose.Remove(r.Context(), id); err != nil {
		s.Log.Error("remover exposição", "id", id, "error", err)
		writeError(w, http.StatusInternalServerError, "erro ao remover a exposição")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
