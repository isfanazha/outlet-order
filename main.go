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

	"outlet-order/config"
	"outlet-order/partner"
	"outlet-order/provider"
	"outlet-order/store"
	"outlet-order/transport"
	"outlet-order/usecase"
)

func main() {
	cfg := config.Load()
	st, err := store.Open(cfg.DBPath)
	if err != nil {
		slog.Error("error when open db", "err", err)
		os.Exit(1)
	}
	defer st.Close()

	sim := provider.NewSim(cfg.SimLatency, cfg.CallbackURL, cfg.CallbackSecret)
	svc := usecase.New(cfg, st, sim, &partner.Sim{Delay: cfg.PartnerDelay})

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	svc.RunWorkers(ctx)

	h := &transport.Handler{Svc: svc, Sim: sim}
	srv := &http.Server{Addr: ":" + cfg.Port, Handler: h.Routes(), ReadHeaderTimeout: 5 * time.Second}
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(sctx)
	}()

	slog.Info("listening", "port", cfg.Port)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		slog.Error("server stopped", "err", err)
	}
}
