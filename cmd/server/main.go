// Gestor de documentos: CRUD de archivos con métricas para Prometheus.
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

	"github.com/TU_USUARIO/gestor-documentos/internal/api"
	"github.com/TU_USUARIO/gestor-documentos/internal/metrics"
	"github.com/TU_USUARIO/gestor-documentos/internal/storage"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	port := env("PORT", "8080")
	dataDir := env("DATA_DIR", "./data")
	maxMB, err := strconv.ParseInt(env("MAX_UPLOAD_MB", "100"), 10, 64)
	if err != nil || maxMB <= 0 {
		log.Error("MAX_UPLOAD_MB inválido", "valor", os.Getenv("MAX_UPLOAD_MB"))
		os.Exit(1)
	}

	store, err := storage.New(dataDir)
	if err != nil {
		log.Error("no se pudo abrir el almacenamiento", "error", err)
		os.Exit(1)
	}
	m := metrics.New(store.Stats)
	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           api.New(store, m, maxMB<<20, log).Routes(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       60 * time.Second,
		// Sin ReadTimeout/WriteTimeout globales: un archivo grande puede tardar minutos en subir o bajar.
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go func() {
		log.Info("servidor iniciado", "puerto", port, "datos", dataDir, "max_mb", maxMB)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("el servidor falló", "error", err)
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	log.Info("apagando…")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Error("apagado forzado", "error", err)
	}
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
