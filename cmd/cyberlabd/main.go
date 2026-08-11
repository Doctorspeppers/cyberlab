// Command cyberlabd é o servidor da plataforma CyberLab: expõe a API HTTP,
// orquestra os labs no Docker e serve o painel.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Doctorspeppers/cyberlab/internal/api"
	"github.com/Doctorspeppers/cyberlab/internal/capture"
	"github.com/Doctorspeppers/cyberlab/internal/config"
	"github.com/Doctorspeppers/cyberlab/internal/dockerx"
	"github.com/Doctorspeppers/cyberlab/internal/execstream"
	"github.com/Doctorspeppers/cyberlab/internal/expose"
	"github.com/Doctorspeppers/cyberlab/internal/lab"
	"github.com/Doctorspeppers/cyberlab/internal/objects"
	"github.com/Doctorspeppers/cyberlab/internal/store"
)

// version é sobrescrita no build via -ldflags.
var version = "dev"

func main() {
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(log)

	if err := run(log); err != nil {
		log.Error("cyberlabd encerrou com erro", "error", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	// O contexto é cancelado no primeiro SIGINT/SIGTERM; o segundo sinal
	// mata o processo, que é o comportamento esperado de quem apertou Ctrl+C
	// duas vezes.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Load()
	if err != nil {
		return err
	}

	st, err := store.Open(ctx, cfg.DBDSN)
	if err != nil {
		return err
	}
	defer st.Close()
	log.Info("banco pronto")

	dc, err := dockerx.New(ctx, cfg.DockerHost)
	if err != nil {
		return err
	}
	defer dc.Close()

	if v, err := dc.ServerVersion(ctx); err == nil {
		log.Info("conectado ao daemon Docker", "server_version", v)
	}

	if cfg.RegistryUser != "" && cfg.RegistryPassword != "" {
		auth, err := dockerx.EncodeRegistryAuth(cfg.RegistryUser, cfg.RegistryPassword)
		if err != nil {
			return err
		}
		dc.RegistryAuth = auth
		dc.RegistryHost = cfg.RegistryDomain
	}

	catalog, err := lab.LoadCatalog(ctx, cfg.TemplatesDir, st)
	if err != nil {
		return err
	}
	log.Info("catálogo carregado", "dir", cfg.TemplatesDir, "templates", len(catalog.List()))

	provisioner := &lab.Provisioner{Docker: dc, Prefix: cfg.LabPrefix, Log: log, Catalog: catalog}
	manager := &lab.Manager{Catalog: catalog, Provisioner: provisioner, Store: st, Log: log}

	reconciler := &lab.Reconciler{
		Docker:      dc,
		Store:       st,
		Provisioner: provisioner,
		Log:         log,
	}
	reaper := &lab.Reaper{Manager: manager, Log: log}
	refresher := &lab.CatalogRefresher{Catalog: catalog, Log: log}

	// Os três laços de fundo morrem junto com o contexto do processo; nenhum
	// deles precisa sobreviver ao shutdown.
	go func() {
		if err := reconciler.Run(ctx); err != nil {
			log.Error("reconciler encerrou com erro", "error", err)
		}
	}()
	go func() {
		if err := reaper.Run(ctx); err != nil {
			log.Error("reaper encerrou com erro", "error", err)
		}
	}()
	go func() {
		if err := refresher.Run(ctx); err != nil {
			log.Error("atualizador de catálogo encerrou com erro", "error", err)
		}
	}()

	streamer := &execstream.Streamer{Docker: dc, Store: st, Manager: manager, Log: log}

	// As sessões cooperativas vivem em memória neste processo. Encerrá-las no
	// shutdown avisa os participantes em vez de deixar o navegador deles
	// tentando reconectar a algo que já não existe.
	coop := execstream.NewRegistry(streamer, log)
	defer coop.CloseAll()

	exposer := &expose.Manager{
		Docker:            dc,
		Store:             st,
		Labs:              manager,
		Log:               log,
		Prefix:            cfg.LabPrefix,
		Domain:            cfg.Domain,
		CertResolver:      cfg.TraefikCertResolver,
		DynamicConfigPath: cfg.TraefikDynamicPath,
		TraefikContainer:  cfg.TraefikContainer,
		PanelService:      cfg.PanelService,
		ForceHTTP1:        cfg.ForceHTTP1,
		PortMin:           cfg.PortMin,
		PortMax:           cfg.PortMax,
		RegistryDomain:    cfg.RegistryDomain,
		RegistryService:   cfg.RegistryService,
	}

	// O MinIO é opcional (fase 13, ainda sem consumidor além do próprio
	// endpoint de upload): sem credencial, ou com o bucket ainda não criado,
	// /api/uploads fica desligada — não é motivo para o processo inteiro
	// falhar ao subir.
	var objClient *objects.Client
	if cfg.S3AccessKey != "" && cfg.S3SecretKey != "" {
		// useSSL=false: o tráfego para o MinIO fica inteiro na rede interna
		// do compose, sem sair do host — TLS aqui só adicionaria manutenção
		// de certificado sem ganho de segurança real.
		oc, ocErr := objects.New(ctx, cfg.S3Endpoint, cfg.S3AccessKey, cfg.S3SecretKey, cfg.S3Bucket, false)
		if ocErr != nil {
			log.Warn("MinIO configurado mas inacessível: /api/uploads fica desligada", "error", ocErr)
		} else {
			objClient = oc
			log.Info("conectado ao MinIO", "endpoint", cfg.S3Endpoint, "bucket", cfg.S3Bucket)
		}
	} else {
		log.Info("MinIO não configurado: /api/uploads fica desligada")
	}

	capturer := &capture.Manager{Docker: dc, Store: st, Prefix: cfg.LabPrefix, Log: log}
	if cfg.RegistryDomain != "" {
		// Sem isto, um host novo (sem a imagem já buildada à mão) nunca
		// conseguiria puxar cyberlab/tcpdump:1 — mesma lógica das imagens
		// de lab, que também apontam pro registry quando ele existe.
		capturer.TCPDumpImage = cfg.RegistryDomain + "/cyberlab/tcpdump:1"
	}

	manager.AfterDestroy = exposer.CleanupLab

	// Regenera o roteamento a partir do que sobreviveu ao restart; sem isso,
	// exposições HTTP existentes ficariam sem rota até serem recriadas.
	if err := exposer.Sync(ctx); err != nil {
		log.Error("sincronizar configuração do Traefik", "error", err)
	}

	srv := &api.Server{
		Store:          st,
		Docker:         dc,
		Manager:        manager,
		Reconciler:     reconciler,
		Exec:           streamer,
		Coop:           coop,
		Expose:         exposer,
		Objects:        objClient,
		Capture:        capturer,
		Log:            log,
		Version:        version,
		BaseURL:        cfg.BaseURL,
		SecureCookies:  cfg.SecureCookies,
		SSHHost:        cfg.SSHPublicHost,
		SSHPort:        cfg.SSHPublicPort,
		Domain:         cfg.Domain,
		UploadMaxBytes: cfg.UploadMaxBytes,
	}

	if !cfg.SecureCookies {
		log.Warn("cookies de sessão sem a flag Secure — aceitável em desenvolvimento, nunca em produção; ligue CYBERLAB_SECURE_COOKIES=true ao servir por HTTPS")
	}

	httpSrv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           srv.Routes(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Info("cyberlabd escutando", "addr", cfg.Addr, "version", version)
		if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		log.Info("sinal recebido, encerrando", "timeout", cfg.ShutdownTimeout.String())
	}

	// stop() devolve o tratamento dos sinais ao runtime, para que um segundo
	// Ctrl+C durante o shutdown mate o processo na hora.
	stop()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()

	if err := httpSrv.Shutdown(shutdownCtx); err != nil {
		return err
	}
	log.Info("encerrado")
	return nil
}
