package api

import (
	"errors"
	"net/http"
	"time"

	"github.com/Doctorspeppers/cyberlab/internal/expose"
	"github.com/Doctorspeppers/cyberlab/internal/lab"
	"github.com/Doctorspeppers/cyberlab/internal/store"
)

type templateView struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Nodes       []string `json:"nodes"`
	Networks    []string `json:"networks"`
	TTLHours    int      `json:"ttl_hours"`
	// HasRoteiro diz se existe roteiro de aula para este cenário. É só o
	// indicador: o conteúdo sai por um endpoint restrito a instrutores.
	HasRoteiro bool `json:"has_roteiro"`
}

func (s *Server) handleListTemplates(w http.ResponseWriter, r *http.Request) {
	tmpls := s.Manager.Catalog.List()

	out := make([]templateView, 0, len(tmpls))
	for _, t := range tmpls {
		out = append(out, toTemplateView(t))
	}
	writeJSON(w, http.StatusOK, out)
}

// toTemplateView monta a visão pública de um template — reusada pelo
// catálogo e pelas respostas de validação/teste de cenário, para as duas
// nunca divergirem na forma como descrevem o mesmo template.
func toTemplateView(t *lab.Template) templateView {
	v := templateView{
		Name:        t.Name,
		Description: t.Description,
		TTLHours:    t.TTLHours,
		HasRoteiro:  t.Roteiro != "",
	}
	for _, n := range t.Nodes {
		v.Nodes = append(v.Nodes, n.Name)
	}
	for _, n := range t.Networks {
		v.Networks = append(v.Networks, n.Name)
	}
	return v
}

// handleGetRoteiro devolve o guia da aula de um cenário.
//
// Fica atrás de requireInstructor porque o roteiro entrega as respostas: ele
// diz onde a segmentação falha, qual comando revela o quê e o que o aluno vai
// tentar antes de acertar. Se vazasse, a aula deixaria de ser descoberta.
func (s *Server) handleGetRoteiro(w http.ResponseWriter, r *http.Request) {
	name := pathParam(r, "name")

	t, err := s.Manager.Catalog.Get(name)
	if err != nil {
		writeError(w, http.StatusNotFound, "template não encontrado")
		return
	}
	if t.Roteiro == "" {
		writeError(w, http.StatusNotFound, "este cenário não tem roteiro de aula")
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{
		"template": t.Name,
		"roteiro":  t.Roteiro,
	})
}

type labView struct {
	ID         string `json:"id"`
	Slug       string `json:"slug"`
	Template   string `json:"template"`
	Status     string `json:"status"`
	Kind       string `json:"kind"`
	OwnerID    string `json:"owner_id"`
	OwnerEmail string `json:"owner_email,omitempty"`
	TTLHours   int    `json:"ttl_hours"`
	CreatedAt  string `json:"created_at"`
	LastSeenAt string `json:"last_seen_at"`
}

// handleListLabs devolve os labs visíveis para quem chamou: o instrutor vê
// todos, o aluno vê os próprios.
func (s *Server) handleListLabs(w http.ResponseWriter, r *http.Request) {
	user := userFrom(r)

	var labs []store.Lab
	var err error
	if user.IsInstructor() {
		labs, err = s.Store.ListActiveLabs(r.Context())
	} else {
		labs, err = s.Store.ListLabsByOwner(r.Context(), user.ID)
	}
	if err != nil {
		s.Log.Error("listar labs", "error", err)
		writeError(w, http.StatusInternalServerError, "erro ao listar os labs")
		return
	}

	// O e-mail do dono só interessa a quem vê labs de outras pessoas.
	emails := map[string]string{}
	if user.IsInstructor() {
		if users, err := s.Store.ListUsers(r.Context()); err == nil {
			for _, u := range users {
				emails[u.ID] = u.Email
			}
		}
	}

	out := make([]labView, 0, len(labs))
	for _, l := range labs {
		out = append(out, labView{
			ID:         l.ID,
			Slug:       l.Slug,
			Template:   l.Template,
			Status:     l.Status,
			Kind:       l.Kind,
			OwnerID:    l.OwnerID,
			OwnerEmail: emails[l.OwnerID],
			TTLHours:   l.TTLHours,
			CreatedAt:  l.CreatedAt.Format(time.RFC3339),
			LastSeenAt: l.LastSeenAt.Format(time.RFC3339),
		})
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleCreateLab(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Template string `json:"template"`
		// OwnerEmail permite ao instrutor provisionar para um aluno.
		OwnerEmail string `json:"owner_email"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.Template == "" {
		writeError(w, http.StatusBadRequest, "informe o template")
		return
	}

	user := userFrom(r)
	ownerID := user.ID

	if req.OwnerEmail != "" {
		if !user.IsInstructor() {
			writeError(w, http.StatusForbidden, "só instrutores podem criar labs para outra pessoa")
			return
		}
		owner, err := s.Store.GetUserByEmail(r.Context(), req.OwnerEmail)
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				writeError(w, http.StatusNotFound, "não existe conta com esse e-mail")
				return
			}
			s.Log.Error("buscar dono do lab", "error", err)
			writeError(w, http.StatusInternalServerError, "erro ao criar o lab")
			return
		}
		ownerID = owner.ID
	}

	prov, err := s.Manager.Create(r.Context(), req.Template, ownerID)
	if err != nil {
		switch {
		case errors.Is(err, lab.ErrQuotaExceeded):
			writeError(w, http.StatusTooManyRequests, err.Error())
		case errors.Is(err, store.ErrNotFound):
			writeError(w, http.StatusNotFound, err.Error())
		default:
			// Template inexistente é erro do chamador, não do servidor; o
			// texto do erro já diz qual é o caso.
			s.Log.Error("criar lab", "template", req.Template, "error", err)
			writeError(w, http.StatusBadRequest, err.Error())
		}
		return
	}

	s.Log.Info("lab criado", "slug", prov.Slug, "template", req.Template, "por", user.Email)

	// Publica automaticamente o que o template declara em expose_http — sem
	// isso, um cenário como o web-owasp sobe, mas dvwa/juice só ficam
	// alcançáveis de dentro do lab, nunca pelo subdomínio que o roteiro
	// manda o aluno abrir no navegador. Melhor esforço: uma exposição que
	// falhe não deve derrubar o lab que já foi criado com sucesso.
	if s.Expose != nil {
		if tmpl, err := s.Manager.Catalog.Get(req.Template); err == nil {
			for _, node := range tmpl.Nodes {
				for _, e := range node.ExposeHTTP {
					if _, err := s.Expose.Create(r.Context(), expose.Request{
						LabID:     prov.LabID,
						Slug:      prov.Slug,
						Node:      node.Name,
						Port:      e.Port,
						Mode:      store.ExposeHTTP,
						Subdomain: e.Subdomain,
						UserID:    ownerID,
					}); err != nil {
						s.Log.Error("publicar exposição declarada pelo template",
							"lab", prov.Slug, "node", node.Name, "subdomain", e.Subdomain, "error", err)
					}
				}
			}
		}
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"id":       prov.LabID,
		"slug":     prov.Slug,
		"template": prov.Template,
		"nodes":    len(prov.Nodes),
		"networks": len(prov.Networks),
	})
}

// handleGetLab devolve a topologia observada, lida do Docker.
func (s *Server) handleGetLab(w http.ResponseWriter, r *http.Request) {
	l, ok := s.labFromPath(w, r)
	if !ok {
		return
	}

	top, err := s.Manager.Topology(r.Context(), l.ID)
	if err != nil {
		s.Log.Error("montar topologia", "lab", l.Slug, "error", err)
		writeError(w, http.StatusInternalServerError, "erro ao ler a topologia do lab")
		return
	}

	// Olhar o lab conta como uso: adia a expiração.
	if err := s.Store.TouchLab(r.Context(), l.ID); err != nil && !errors.Is(err, store.ErrNotFound) {
		s.Log.Error("renovar atividade do lab", "lab", l.Slug, "error", err)
	}

	writeJSON(w, http.StatusOK, top)
}

func (s *Server) handleDeleteLab(w http.ResponseWriter, r *http.Request) {
	l, ok := s.labFromPath(w, r)
	if !ok {
		return
	}

	if err := s.Manager.Destroy(r.Context(), l.ID); err != nil {
		s.Log.Error("destruir lab", "lab", l.Slug, "error", err)
		writeError(w, http.StatusInternalServerError, "erro ao destruir o lab")
		return
	}

	s.Log.Info("lab destruído", "slug", l.Slug, "por", userFrom(r).Email)
	w.WriteHeader(http.StatusNoContent)
}

// handleNetworkOp conecta ou desconecta um nó de uma rede, ao vivo.
func (s *Server) handleNetworkOp(connect bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		l, ok := s.labFromPath(w, r)
		if !ok {
			return
		}

		var req struct {
			Node    string `json:"node"`
			Network string `json:"network"`
		}
		if !decodeJSON(w, r, &req) {
			return
		}
		if req.Node == "" || req.Network == "" {
			writeError(w, http.StatusBadRequest, "informe o nó e a rede")
			return
		}

		var err error
		if connect {
			err = s.Manager.Provisioner.ConnectNode(r.Context(), l.ID, req.Node, req.Network)
		} else {
			err = s.Manager.Provisioner.DisconnectNode(r.Context(), l.ID, req.Node, req.Network)
		}
		if err != nil {
			// resolve() falha quando o nó ou a rede não pertencem ao lab, o
			// que é erro do chamador.
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}

		if err := s.Store.TouchLab(r.Context(), l.ID); err != nil && !errors.Is(err, store.ErrNotFound) {
			s.Log.Error("renovar atividade do lab", "lab", l.Slug, "error", err)
		}

		action := "desconectado de"
		if connect {
			action = "conectado a"
		}
		s.Log.Info("topologia alterada", "lab", l.Slug, "node", req.Node, "acao", action, "rede", req.Network)

		top, err := s.Manager.Topology(r.Context(), l.ID)
		if err != nil {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		writeJSON(w, http.StatusOK, top)
	}
}

// labFromPath resolve o lab do caminho e confirma que quem chamou pode
// operá-lo. Devolve false depois de já ter escrito a resposta de erro.
func (s *Server) labFromPath(w http.ResponseWriter, r *http.Request) (store.Lab, bool) {
	slug := pathParam(r, "slug")

	l, err := s.Store.GetLabBySlug(r.Context(), slug)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "lab não encontrado")
			return store.Lab{}, false
		}
		s.Log.Error("buscar lab", "slug", slug, "error", err)
		writeError(w, http.StatusInternalServerError, "erro ao buscar o lab")
		return store.Lab{}, false
	}

	user := userFrom(r)
	if !user.IsInstructor() && l.OwnerID != user.ID {
		// 404, não 403: confirmar que o lab existe já entregaria informação
		// sobre o ambiente de outro aluno.
		writeError(w, http.StatusNotFound, "lab não encontrado")
		return store.Lab{}, false
	}

	// O registro sobrevive à destruição para virar histórico, mas o lab já
	// não existe no Docker. Sem esta checagem, abrir um link antigo devolvia
	// 500 na tentativa de ler uma topologia que não existe mais.
	if !l.Active() {
		writeError(w, http.StatusNotFound, "este lab já foi destruído")
		return store.Lab{}, false
	}

	return l, true
}
