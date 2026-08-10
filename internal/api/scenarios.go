package api

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/Doctorspeppers/cyberlab/internal/lab"
	"github.com/Doctorspeppers/cyberlab/internal/store"
)

type scenarioView struct {
	ID           string `json:"id"`
	Slug         string `json:"slug"`
	Nome         string `json:"nome"`
	Descricao    string `json:"descricao"`
	AutorID      string `json:"autor_id"`
	Estado       string `json:"estado"`
	VersaoAtual  int    `json:"versao_atual"`
	CriadoEm     string `json:"criado_em"`
	AtualizadoEm string `json:"atualizado_em"`
	// CatalogoErro vem preenchido quando este cenário está publicado mas o
	// catálogo híbrido não conseguiu carregá-lo — ver internal/lab.Catalog.
	CatalogoErro string `json:"catalogo_erro,omitempty"`
}

func toScenarioView(sc store.Scenario, catalogErrs map[string]string) scenarioView {
	return scenarioView{
		ID:           sc.ID,
		Slug:         sc.Slug,
		Nome:         sc.Nome,
		Descricao:    sc.Descricao,
		AutorID:      sc.AutorID,
		Estado:       string(sc.Estado),
		VersaoAtual:  sc.VersaoAtual,
		CriadoEm:     sc.CriadoEm.Format(time.RFC3339),
		AtualizadoEm: sc.AtualizadoEm.Format(time.RFC3339),
		CatalogoErro: catalogErrs[sc.Slug],
	}
}

// catalogErrorsBySlug mapeia os problemas do catálogo vindos do banco, para
// exibir junto do cenário que os causou.
func (s *Server) catalogErrorsBySlug() map[string]string {
	out := map[string]string{}
	for _, p := range s.Manager.Catalog.Problems() {
		if p.Source == "banco" {
			out[p.Name] = p.Err.Error()
		}
	}
	return out
}

type scenarioVersionSummaryView struct {
	Versao    int    `json:"versao"`
	Notas     string `json:"notas"`
	CriadoPor string `json:"criado_por"`
	CriadoEm  string `json:"criado_em"`
}

type scenarioVersionView struct {
	scenarioVersionSummaryView
	YAML string `json:"yaml"`
}

func toVersionSummaryView(v store.ScenarioVersion) scenarioVersionSummaryView {
	return scenarioVersionSummaryView{
		Versao:    v.Versao,
		Notas:     v.Notas,
		CriadoPor: v.CriadoPor,
		CriadoEm:  v.CriadoEm.Format(time.RFC3339),
	}
}

func toVersionView(v store.ScenarioVersion) scenarioVersionView {
	return scenarioVersionView{scenarioVersionSummaryView: toVersionSummaryView(v), YAML: v.YAML}
}

// handleCreateScenario cria um cenário novo, como rascunho.
func (s *Server) handleCreateScenario(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Slug      string `json:"slug"`
		Nome      string `json:"nome"`
		Descricao string `json:"descricao"`
		YAML      string `json:"yaml"`
		Notas     string `json:"notas"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if !lab.ValidName(req.Slug) {
		writeError(w, http.StatusBadRequest, "slug inválido: use minúsculas, dígitos e hífen")
		return
	}
	if req.Nome == "" {
		writeError(w, http.StatusBadRequest, "informe o nome do cenário")
		return
	}

	user := userFrom(r)
	sc, err := s.Store.CreateScenario(r.Context(), user.ID, req.Slug, req.Nome, req.Descricao, req.YAML, req.Notas)
	if err != nil {
		s.Log.Error("criar cenário", "error", err)
		writeError(w, http.StatusInternalServerError, "erro ao criar o cenário")
		return
	}

	s.Log.Info("cenário criado", "slug", sc.Slug, "por", user.Email)
	writeJSON(w, http.StatusCreated, toScenarioView(sc, s.catalogErrorsBySlug()))
}

// handleListScenarios lista todos os cenários, qualquer estado — visão do
// instrutor.
func (s *Server) handleListScenarios(w http.ResponseWriter, r *http.Request) {
	scenarios, err := s.Store.ListScenarios(r.Context())
	if err != nil {
		s.Log.Error("listar cenários", "error", err)
		writeError(w, http.StatusInternalServerError, "erro ao listar os cenários")
		return
	}

	errs := s.catalogErrorsBySlug()
	out := make([]scenarioView, 0, len(scenarios))
	for _, sc := range scenarios {
		out = append(out, toScenarioView(sc, errs))
	}
	writeJSON(w, http.StatusOK, out)
}

// scenarioFromPath resolve o cenário da rota, ou escreve o erro e devolve
// false.
func (s *Server) scenarioFromPath(w http.ResponseWriter, r *http.Request) (store.Scenario, bool) {
	sc, err := s.Store.GetScenario(r.Context(), pathParam(r, "id"))
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "cenário não encontrado")
			return store.Scenario{}, false
		}
		s.Log.Error("buscar cenário", "error", err)
		writeError(w, http.StatusInternalServerError, "erro ao buscar o cenário")
		return store.Scenario{}, false
	}
	return sc, true
}

// handleGetScenario devolve o cenário e a última versão salva — que é o que
// o editor deve carregar, não necessariamente a publicada.
func (s *Server) handleGetScenario(w http.ResponseWriter, r *http.Request) {
	sc, ok := s.scenarioFromPath(w, r)
	if !ok {
		return
	}

	v, err := s.Store.GetLatestScenarioVersion(r.Context(), sc.ID)
	if err != nil {
		s.Log.Error("buscar última versão do cenário", "error", err)
		writeError(w, http.StatusInternalServerError, "erro ao buscar a versão do cenário")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"scenario":        toScenarioView(sc, s.catalogErrorsBySlug()),
		"versao_editando": toVersionView(v),
	})
}

// handleUpdateScenario atualiza nome e descrição.
func (s *Server) handleUpdateScenario(w http.ResponseWriter, r *http.Request) {
	sc, ok := s.scenarioFromPath(w, r)
	if !ok {
		return
	}

	var req struct {
		Nome      *string `json:"nome"`
		Descricao *string `json:"descricao"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}

	nome, descricao := sc.Nome, sc.Descricao
	if req.Nome != nil {
		nome = *req.Nome
	}
	if req.Descricao != nil {
		descricao = *req.Descricao
	}

	if err := s.Store.UpdateScenarioMeta(r.Context(), sc.ID, nome, descricao); err != nil {
		s.Log.Error("atualizar cenário", "error", err)
		writeError(w, http.StatusInternalServerError, "erro ao atualizar o cenário")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "atualizado"})
}

// handleListScenarioVersions devolve o histórico, sem o YAML completo.
func (s *Server) handleListScenarioVersions(w http.ResponseWriter, r *http.Request) {
	sc, ok := s.scenarioFromPath(w, r)
	if !ok {
		return
	}

	versions, err := s.Store.ListScenarioVersions(r.Context(), sc.ID)
	if err != nil {
		s.Log.Error("listar versões do cenário", "error", err)
		writeError(w, http.StatusInternalServerError, "erro ao listar as versões")
		return
	}

	out := make([]scenarioVersionSummaryView, 0, len(versions))
	for _, v := range versions {
		out = append(out, toVersionSummaryView(v))
	}
	writeJSON(w, http.StatusOK, out)
}

// handleGetScenarioVersion devolve uma versão completa, incluindo o YAML.
func (s *Server) handleGetScenarioVersion(w http.ResponseWriter, r *http.Request) {
	sc, ok := s.scenarioFromPath(w, r)
	if !ok {
		return
	}

	versao, err := strconv.Atoi(pathParam(r, "versao"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "versão inválida")
		return
	}

	v, err := s.Store.GetScenarioVersion(r.Context(), sc.ID, versao)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "versão não encontrada")
			return
		}
		s.Log.Error("buscar versão do cenário", "error", err)
		writeError(w, http.StatusInternalServerError, "erro ao buscar a versão")
		return
	}
	writeJSON(w, http.StatusOK, toVersionView(v))
}

// handleAddScenarioVersion salva um novo rascunho de YAML. Não valida:
// travar o autor no meio de uma edição incompleta anularia o propósito do
// editor. Validação é ação explícita (handleValidateScenario) e obrigatória
// só ao publicar ou testar, onde YAML quebrado causaria dano de verdade.
func (s *Server) handleAddScenarioVersion(w http.ResponseWriter, r *http.Request) {
	sc, ok := s.scenarioFromPath(w, r)
	if !ok {
		return
	}

	var req struct {
		YAML  string `json:"yaml"`
		Notas string `json:"notas"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}

	user := userFrom(r)
	v, err := s.Store.AddScenarioVersion(r.Context(), sc.ID, req.YAML, req.Notas, user.ID)
	if err != nil {
		s.Log.Error("salvar versão do cenário", "error", err)
		writeError(w, http.StatusInternalServerError, "erro ao salvar a versão")
		return
	}

	s.Log.Info("versão de cenário salva", "slug", sc.Slug, "versao", v.Versao, "por", user.Email)
	writeJSON(w, http.StatusCreated, toVersionView(v))
}

// handleValidateScenario roda exatamente o parser que o resto da plataforma
// usa — o mesmo lab.ParseTemplate que carrega o catálogo e provisiona labs.
// Reimplementar a validação no cliente criaria duas regras que divergem com
// o tempo, e a divergência apareceria justamente no cenário que o instrutor
// precisa naquele minuto.
func (s *Server) handleValidateScenario(w http.ResponseWriter, r *http.Request) {
	var req struct {
		YAML string `json:"yaml"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}

	tmpl, err := lab.ParseTemplate([]byte(req.YAML))
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, toTemplateView(tmpl))
}

// resolveScenarioVersion devolve a versão pedida no corpo, ou a mais
// recente se nenhuma for informada.
func (s *Server) resolveScenarioVersion(w http.ResponseWriter, r *http.Request, scenarioID string, versao int) (store.ScenarioVersion, bool) {
	if versao > 0 {
		v, err := s.Store.GetScenarioVersion(r.Context(), scenarioID, versao)
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				writeError(w, http.StatusNotFound, "versão não encontrada")
				return store.ScenarioVersion{}, false
			}
			s.Log.Error("buscar versão do cenário", "error", err)
			writeError(w, http.StatusInternalServerError, "erro ao buscar a versão")
			return store.ScenarioVersion{}, false
		}
		return v, true
	}

	v, err := s.Store.GetLatestScenarioVersion(r.Context(), scenarioID)
	if err != nil {
		s.Log.Error("buscar última versão do cenário", "error", err)
		writeError(w, http.StatusInternalServerError, "erro ao buscar a versão")
		return store.ScenarioVersion{}, false
	}
	return v, true
}

// handlePublishScenario valida a versão (a mais recente, por padrão) e a
// torna a corrente — publicar uma versão anterior à que está no ar é como o
// rollback acontece, pela mesma rota.
func (s *Server) handlePublishScenario(w http.ResponseWriter, r *http.Request) {
	sc, ok := s.scenarioFromPath(w, r)
	if !ok {
		return
	}

	var req struct {
		Versao int `json:"versao"`
	}
	if !decodeOptionalJSON(w, r, &req) {
		return
	}

	v, ok := s.resolveScenarioVersion(w, r, sc.ID, req.Versao)
	if !ok {
		return
	}

	tmpl, err := lab.ParseTemplate([]byte(v.YAML))
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if tmpl.Name != sc.Slug {
		writeError(w, http.StatusUnprocessableEntity,
			"o nome do template no YAML precisa ser igual ao slug do cenário: "+sc.Slug)
		return
	}

	if err := s.Store.PublishScenario(r.Context(), sc.ID, v.Versao); err != nil {
		s.Log.Error("publicar cenário", "error", err)
		writeError(w, http.StatusInternalServerError, "erro ao publicar o cenário")
		return
	}
	s.reloadCatalog(r.Context(), "publicar cenário "+sc.Slug)

	user := userFrom(r)
	s.Log.Info("cenário publicado", "slug", sc.Slug, "versao", v.Versao, "por", user.Email)
	writeJSON(w, http.StatusOK, map[string]any{"status": "publicado", "versao": v.Versao})
}

// handleArchiveScenario tira o cenário do catálogo, sem apagar suas versões.
func (s *Server) handleArchiveScenario(w http.ResponseWriter, r *http.Request) {
	sc, ok := s.scenarioFromPath(w, r)
	if !ok {
		return
	}

	if err := s.Store.ArchiveScenario(r.Context(), sc.ID); err != nil {
		s.Log.Error("arquivar cenário", "error", err)
		writeError(w, http.StatusInternalServerError, "erro ao arquivar o cenário")
		return
	}
	s.reloadCatalog(r.Context(), "arquivar cenário "+sc.Slug)

	writeJSON(w, http.StatusOK, map[string]string{"status": "arquivado"})
}

// handleTestScenario provisiona um lab de teste a partir de um rascunho, sem
// publicá-lo. O lab nasce com TTL curto e nunca fica visível a um aluno — o
// dono é sempre o próprio instrutor que pediu o teste.
func (s *Server) handleTestScenario(w http.ResponseWriter, r *http.Request) {
	sc, ok := s.scenarioFromPath(w, r)
	if !ok {
		return
	}

	var req struct {
		Versao int `json:"versao"`
	}
	if !decodeOptionalJSON(w, r, &req) {
		return
	}

	v, ok := s.resolveScenarioVersion(w, r, sc.ID, req.Versao)
	if !ok {
		return
	}

	tmpl, err := lab.ParseTemplate([]byte(v.YAML))
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}

	user := userFrom(r)
	prov, err := s.Manager.CreateTest(r.Context(), tmpl, user.ID)
	if err != nil {
		s.Log.Error("testar cenário", "error", err)
		writeError(w, http.StatusInternalServerError, "erro ao testar o cenário: "+err.Error())
		return
	}

	s.Log.Info("lab de teste criado", "cenário", sc.Slug, "lab", prov.Slug, "por", user.Email)
	writeJSON(w, http.StatusCreated, map[string]string{
		"lab":  prov.Slug,
		"kind": store.LabKindTest,
	})
}

// reloadCatalog recarrega o catálogo após publicar/arquivar. Best-effort: o
// estado já foi confirmado no banco, então uma falha aqui não desfaz nada —
// só adia até o próximo reload periódico o cenário aparecer/sumir da lista.
func (s *Server) reloadCatalog(ctx context.Context, motivo string) {
	if err := s.Manager.Catalog.Reload(ctx); err != nil {
		s.Log.Error("recarregar catálogo após "+motivo, "error", err)
	}
}
