package api

import (
	"io"
	"net/http"
	"time"

	"github.com/Doctorspeppers/cyberlab/internal/capture"
	"github.com/Doctorspeppers/cyberlab/internal/store"
)

type captureView struct {
	ID        string `json:"id"`
	Node      string `json:"node"`
	Running   bool   `json:"running"`
	StartedAt string `json:"started_at"`
	StoppedAt string `json:"stopped_at,omitempty"`
}

func toCaptureView(c store.Capture) captureView {
	v := captureView{ID: c.ID, Node: c.Node, Running: c.Running(), StartedAt: c.StartedAt.Format(time.RFC3339)}
	if !c.StoppedAt.IsZero() {
		v.StoppedAt = c.StoppedAt.Format(time.RFC3339)
	}
	return v
}

func (s *Server) handleListCaptures(w http.ResponseWriter, r *http.Request) {
	if s.Capture == nil {
		writeError(w, http.StatusServiceUnavailable, "captura de tráfego indisponível")
		return
	}

	l, ok := s.labFromPath(w, r)
	if !ok {
		return
	}

	items, err := s.Capture.List(r.Context(), l.ID)
	if err != nil {
		s.Log.Error("listar capturas", "lab", l.Slug, "error", err)
		writeError(w, http.StatusInternalServerError, "erro ao listar as capturas")
		return
	}

	out := make([]captureView, 0, len(items))
	for _, c := range items {
		out = append(out, toCaptureView(c))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleCreateCapture(w http.ResponseWriter, r *http.Request) {
	if s.Capture == nil {
		writeError(w, http.StatusServiceUnavailable, "captura de tráfego indisponível")
		return
	}

	l, ok := s.labFromPath(w, r)
	if !ok {
		return
	}

	var req struct {
		Node string `json:"node"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.Node == "" {
		writeError(w, http.StatusBadRequest, "informe o nó")
		return
	}

	c, err := s.Capture.Create(r.Context(), capture.Request{
		LabID:  l.ID,
		Slug:   l.Slug,
		Node:   req.Node,
		UserID: userFrom(r).ID,
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	s.Log.Info("captura iniciada", "lab", l.Slug, "node", req.Node, "por", userFrom(r).Email)
	writeJSON(w, http.StatusCreated, toCaptureView(*c))
}

func (s *Server) handleStopCapture(w http.ResponseWriter, r *http.Request) {
	if s.Capture == nil {
		writeError(w, http.StatusServiceUnavailable, "captura de tráfego indisponível")
		return
	}

	l, ok := s.labFromPath(w, r)
	if !ok {
		return
	}

	id := pathParam(r, "id")

	// Confirma que a captura é deste lab: sem isso, saber o ID bastaria para
	// mexer na captura de outro aluno.
	c, err := s.Store.GetCapture(r.Context(), id)
	if err != nil || c.LabID != l.ID {
		writeError(w, http.StatusNotFound, "captura não encontrada")
		return
	}

	if err := s.Capture.Stop(r.Context(), id); err != nil {
		s.Log.Error("parar captura", "id", id, "error", err)
		writeError(w, http.StatusInternalServerError, "erro ao parar a captura")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "parada"})
}

func (s *Server) handleDownloadCapture(w http.ResponseWriter, r *http.Request) {
	if s.Capture == nil {
		writeError(w, http.StatusServiceUnavailable, "captura de tráfego indisponível")
		return
	}

	l, ok := s.labFromPath(w, r)
	if !ok {
		return
	}

	id := pathParam(r, "id")
	c, err := s.Store.GetCapture(r.Context(), id)
	if err != nil || c.LabID != l.ID {
		writeError(w, http.StatusNotFound, "captura não encontrada")
		return
	}

	rc, err := s.Capture.Download(r.Context(), id)
	if err != nil {
		s.Log.Error("baixar captura", "id", id, "error", err)
		writeError(w, http.StatusInternalServerError, "erro ao baixar a captura")
		return
	}
	defer rc.Close()

	w.Header().Set("Content-Type", "application/vnd.tcpdump.pcap")
	w.Header().Set("Content-Disposition", `attachment; filename="`+c.Node+`.pcap"`)
	if _, err := io.Copy(w, rc); err != nil {
		s.Log.Error("transmitir captura", "id", id, "error", err)
	}
}

func (s *Server) handleCaptureFlows(w http.ResponseWriter, r *http.Request) {
	if s.Capture == nil {
		writeError(w, http.StatusServiceUnavailable, "captura de tráfego indisponível")
		return
	}

	l, ok := s.labFromPath(w, r)
	if !ok {
		return
	}

	id := pathParam(r, "id")
	c, err := s.Store.GetCapture(r.Context(), id)
	if err != nil || c.LabID != l.ID {
		writeError(w, http.StatusNotFound, "captura não encontrada")
		return
	}

	flows, err := s.Capture.Flows(r.Context(), id)
	if err != nil {
		s.Log.Error("ler fluxos da captura", "id", id, "error", err)
		writeError(w, http.StatusInternalServerError, "erro ao interpretar a captura")
		return
	}
	writeJSON(w, http.StatusOK, flows)
}

func (s *Server) handleCapturePackets(w http.ResponseWriter, r *http.Request) {
	if s.Capture == nil {
		writeError(w, http.StatusServiceUnavailable, "captura de tráfego indisponível")
		return
	}

	l, ok := s.labFromPath(w, r)
	if !ok {
		return
	}

	id := pathParam(r, "id")
	c, err := s.Store.GetCapture(r.Context(), id)
	if err != nil || c.LabID != l.ID {
		writeError(w, http.StatusNotFound, "captura não encontrada")
		return
	}

	packets, truncated, err := s.Capture.Packets(r.Context(), id)
	if err != nil {
		s.Log.Error("ler pacotes da captura", "id", id, "error", err)
		writeError(w, http.StatusInternalServerError, "erro ao interpretar a captura")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"packets":   packets,
		"truncated": truncated,
	})
}
