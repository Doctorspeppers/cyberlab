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
	"github.com/Doctorspeppers/cyberlab/internal/config"
	"github.com/Doctorspeppers/cyberlab/internal/dockerx"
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

	st, err := store.Open(ctx, cfg.DBPath)
	if err != nil {
		return err
	}
	defer st.Close()
	log.Info("banco pronto", "path", cfg.DBPath)

	dc, err := dockerx.New(ctx, cfg.DockerHost)
	if err != nil {
		return err
	}
	defer dc.Close()

	if v, err := dc.ServerVersion(ctx); err == nil {
		log.Info("conectado ao daemon Docker", "server_version", v)
	}

	srv := &api.Server{Store: st, Docker: dc, Log: log, Version: version}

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
