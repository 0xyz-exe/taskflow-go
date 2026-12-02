package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/0xyz-exe/taskflow-go/internal/api"
)

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{}))
	db, err := api.Open(env("DATABASE_PATH", "./data/taskflow.db"))
	if err != nil {
		log.Error("database init failed", "error", err)
		os.Exit(1)
	}
	defer db.Close()
	rps, _ := strconv.ParseFloat(env("RATE_LIMIT_RPS", "10"), 64)
	burst, _ := strconv.ParseFloat(env("RATE_LIMIT_BURST", "20"), 64)
	if env("RATE_LIMIT_ENABLED", "true") == "false" {
		rps = 0
	}
	addr := env("APP_HOST", "127.0.0.1") + ":" + env("APP_PORT", "8080")
	srv := &http.Server{Addr: addr, Handler: api.New(db, log, rps, burst), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 1 << 20}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		log.Info("TaskFlow listening", "address", addr)
		if e := srv.ListenAndServe(); e != nil && !errors.Is(e, http.ErrServerClosed) {
			log.Error("http server failed", "error", e)
			stop()
		}
	}()
	<-ctx.Done()
	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if e := srv.Shutdown(shutdown); e != nil {
		log.Error("shutdown failed", "error", e)
	}
}
