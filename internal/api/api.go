// Package api expõe a interface HTTP do cyberlabd.
package api

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/Doctorspeppers/cyberlab/internal/capture"
	"github.com/Doctorspeppers/cyberlab/internal/dockerx"
	"github.com/Doctorspeppers/cyberlab/internal/execstream"
	"github.com/Doctorspeppers/cyberlab/internal/expose"
	"github.com/Doctorspeppers/cyberlab/internal/lab"
	"github.com/Doctorspeppers/cyberlab/internal/objects"
	"github.com/Doctorspeppers/cyberlab/internal/store"
	"github.com/Doctorspeppers/cyberlab/web"
)

// Server reúne as dependências dos handlers.
type Server struct {
	Store      *store.Store
	Docker     *dockerx.Client
	Manager    *lab.Manager
	Reconciler *lab.Reconciler
	Exec       *execstream.Streamer
	Coop       *execstream.Registry
	Expose     *expose.Manager
	Objects    *objects.Client
	Capture    *capture.Manager
	Log        *slog.Logger

	// Version é a versão do binário, reportada pelo /healthz.
	Version string

	// BaseURL é a raiz pública do painel, usada para montar links de convite.
	BaseURL string

	// SSHHost e SSHPort são o endereço público do bastion, entregues ao
	// painel para ele montar os comandos que o aluno copia.
	SSHHost string
	SSHPort int

	// Domain é o domínio base dos labs.
	Domain string

	// SecureCookies marca os cookies como Secure. Deve ficar ligado em
	// produção, onde tudo passa por HTTPS, e desligado em desenvolvimento
	// sobre HTTP puro — senão o navegador descarta o cookie em silêncio.
	SecureCookies bool

	// UploadMaxBytes é o teto de tamanho de arquivo aceito por
	// /api/uploads. Vazio (zero) desliga a rota — sem um bucket configurado
	// não há onde gravar.
	UploadMaxBytes int64
}

// maxBodyBytes limita o corpo das requisições. Nenhum payload legítimo desta
// API chega perto disso, exceto chaves públicas, que são pequenas.
const maxBodyBytes = 64 << 10

// Routes monta o roteador com todas as rotas registradas.
func (s *Server) Routes() http.Handler {
	r := chi.NewRouter()

	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(s.requestLogger)
	r.Use(middleware.Recoverer)

	r.Get("/healthz", s.handleHealth)

	r.Route("/api", func(r chi.Router) {
		// O WebSocket fica fora do Timeout: é uma conexão longa por
		// natureza, e cortá-la a cada 30s derrubaria a topologia ao vivo.
		r.Group(func(r chi.Router) {
			r.Use(middleware.Timeout(30 * time.Second))

			r.Post("/auth/login", s.handleLogin)
			r.Post("/auth/logout", s.handleLogout)
			r.Post("/invites/accept", s.handleAcceptInvite)

			r.Group(func(r chi.Router) {
				r.Use(s.requireAuth)

				r.Get("/auth/me", s.handleMe)
				r.Get("/config", s.handleClientConfig)

				r.Get("/ssh-keys", s.handleListSSHKeys)
				r.Post("/ssh-keys", s.handleAddSSHKey)
				r.Delete("/ssh-keys/{id}", s.handleDeleteSSHKey)

				r.Get("/templates", s.handleListTemplates)

				r.Get("/labs", s.handleListLabs)
				r.Get("/labs/{slug}", s.handleGetLab)
				r.Delete("/labs/{slug}", s.handleDeleteLab)
				r.Post("/labs/{slug}/connect", s.handleNetworkOp(true))
				r.Post("/labs/{slug}/disconnect", s.handleNetworkOp(false))

				r.Get("/sessions", s.handleListSessions)
				r.Get("/sessions/resolve", s.handleResolveSession)
				r.Post("/labs/{slug}/nodes/{node}/share", s.handleShareTerminal)
				r.Delete("/sessions/{id}", s.handleCloseSession)
				r.Post("/sessions/{id}/driver", s.handleTakeDriver)

				r.Get("/labs/{slug}/exposures", s.handleListExposures)
				r.Post("/labs/{slug}/exposures", s.handleCreateExposure)
				r.Delete("/labs/{slug}/exposures/{id}", s.handleDeleteExposure)

				r.Get("/labs/{slug}/captures", s.handleListCaptures)
				r.Post("/labs/{slug}/captures", s.handleCreateCapture)
				r.Post("/labs/{slug}/captures/{id}/stop", s.handleStopCapture)
				r.Get("/labs/{slug}/captures/{id}/download", s.handleDownloadCapture)
				r.Get("/labs/{slug}/captures/{id}/flows", s.handleCaptureFlows)
				r.Get("/labs/{slug}/captures/{id}/packets", s.handleCapturePackets)

				r.Group(func(r chi.Router) {
					r.Use(s.requireInstructor)
					r.Post("/invites", s.handleCreateInvite)
					r.Get("/users", s.handleListUsers)
					r.Get("/templates/{name}/roteiro", s.handleGetRoteiro)

					r.Post("/scenarios", s.handleCreateScenario)
					r.Get("/scenarios", s.handleListScenarios)
					r.Post("/scenarios/validate", s.handleValidateScenario)
					r.Route("/scenarios/{id}", func(r chi.Router) {
						r.Get("/", s.handleGetScenario)
						r.Patch("/", s.handleUpdateScenario)
						r.Get("/versions", s.handleListScenarioVersions)
						r.Get("/versions/{versao}", s.handleGetScenarioVersion)
						r.Post("/versions", s.handleAddScenarioVersion)
						r.Post("/publish", s.handlePublishScenario)
						r.Post("/archive", s.handleArchiveScenario)
					})
				})
			})
		})

		// Criar um lab (ou testar um rascunho de cenário) faz o pull da
		// imagem de cada node de forma síncrona antes de responder. Uma
		// imagem que ainda não está em cache local — o caso comum na
		// primeira vez que um template é usado, ou quando o host troca —
		// pode facilmente passar de 30s (a imagem `atacante`, só ela, tem
		// ~1.4GB comprimidos). Com o Timeout de 30s do grupo acima, o pull
		// era cortado no meio e devolvia "context deadline exceeded" mesmo
		// quando o registry e a rede estavam saudáveis — o problema nunca
		// foi lentidão real, foi o teto curto demais pra essa operação
		// específica (confirmado 2026-08-23, primeira turma a usar o
		// template `web-ctf`). 10 minutos cobre um pull de imagem grande
		// mesmo num link lento, sem deixar a rota sem limite nenhum.
		r.Group(func(r chi.Router) {
			r.Use(s.requireAuth)
			r.Use(middleware.Timeout(10 * time.Minute))

			r.Post("/labs", s.handleCreateLab)

			r.Group(func(r chi.Router) {
				r.Use(s.requireInstructor)
				r.Post("/scenarios/{id}/test", s.handleTestScenario)
			})
		})

		// WebSockets ficam fora do Timeout: são conexões longas por
		// natureza, e cortá-las a cada 30s derrubaria terminal e topologia.
		r.With(s.requireAuth).Get("/events", s.handleEvents)
		r.With(s.requireAuth).Get("/labs/{slug}/nodes/{node}/terminal", s.handleTerminal)
		r.With(s.requireAuth).Get("/sessions/{id}/attach", s.handleAttachSession)

		// Uploads também ficam fora do Timeout: um bundle de cenário de
		// centenas de MB não sobe em 30s. Só existe com o MinIO configurado.
		if s.Objects != nil {
			r.With(s.requireAuth, s.requireInstructor).Post("/uploads", s.handleUpload)
		}

		r.NotFound(func(w http.ResponseWriter, r *http.Request) {
			writeError(w, http.StatusNotFound, "rota não encontrada")
		})
	})

	// Tudo que não é /api nem /healthz é o painel. Precisa vir por último,
	// senão engoliria as rotas da API.
	panel := web.Handler()
	r.NotFound(panel.ServeHTTP)

	return r
}

// handleListUsers lista as contas. Restrito a instrutores.
func (s *Server) handleListUsers(w http.ResponseWriter, r *http.Request) {
	users, err := s.Store.ListUsers(r.Context())
	if err != nil {
		s.Log.Error("listar usuários", "error", err)
		writeError(w, http.StatusInternalServerError, "erro ao listar as contas")
		return
	}

	out := make([]userView, 0, len(users))
	for _, u := range users {
		out = append(out, toUserView(u))
	}
	writeJSON(w, http.StatusOK, out)
}

// requestLogger registra cada requisição com método, rota, status e duração.
func (s *Server) requestLogger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
		start := time.Now()

		defer func() {
			s.Log.Info("requisição",
				"method", r.Method,
				"path", r.URL.Path,
				"status", ww.Status(),
				"bytes", ww.BytesWritten(),
				"duration", time.Since(start).Round(time.Millisecond).String(),
				"request_id", middleware.GetReqID(r.Context()),
			)
		}()

		next.ServeHTTP(ww, r)
	})
}

// inviteURL monta o link que o instrutor entrega ao aluno.
func (s *Server) inviteURL(token string) string {
	base := strings.TrimSuffix(s.BaseURL, "/")
	if base == "" {
		base = "http://127.0.0.1:8080"
	}
	return base + "/convite?token=" + token
}

// pathParam devolve um parâmetro de rota.
func pathParam(r *http.Request, name string) string {
	return chi.URLParam(r, name)
}

// decodeJSON lê o corpo da requisição. Devolve false depois de já ter escrito
// a resposta de erro, para o handler poder simplesmente retornar.
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)

	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()

	if err := dec.Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, "corpo da requisição inválido: "+err.Error())
		return false
	}
	// Um segundo objeto JSON no mesmo corpo indica requisição malformada, e
	// aceitar em silêncio esconderia o problema de quem está integrando.
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		writeError(w, http.StatusBadRequest, "envie um único objeto JSON")
		return false
	}
	return true
}

// decodeOptionalJSON é como decodeJSON, mas um corpo vazio é válido — usado
// pelas rotas onde o corpo inteiro é opcional (ex.: publicar a versão mais
// recente por padrão, quando nenhuma é informada). decodeJSON não serve aqui
// porque trata corpo vazio como erro e já escreve a resposta antes de o
// chamador poder decidir que está tudo bem.
func decodeOptionalJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)

	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()

	if err := dec.Decode(dst); err != nil {
		if errors.Is(err, io.EOF) {
			return true
		}
		writeError(w, http.StatusBadRequest, "corpo da requisição inválido: "+err.Error())
		return false
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		writeError(w, http.StatusBadRequest, "envie um único objeto JSON")
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	// O status já foi enviado; um erro de codificação aqui só pode ser
	// registrado pelo chamador, não corrigido.
	_ = json.NewEncoder(w).Encode(body)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
