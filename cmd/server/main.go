package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"docuforge-ai/internal/analysis"
	"docuforge-ai/internal/config"
	"docuforge-ai/internal/httpapi"
	"docuforge-ai/internal/seed"
	"docuforge-ai/internal/store"
)

func main() {
	cfg := config.Load()
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	db, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("connect to database: %v", err)
	}
	defer db.Close()

	if err := db.Migrate(ctx); err != nil {
		log.Fatalf("run migrations: %v", err)
	}
	if err := seed.Apply(ctx, db); err != nil {
		log.Fatalf("seed sample data: %v", err)
	}

	if err := os.MkdirAll(cfg.UploadDir, 0o750); err != nil {
		log.Fatalf("create upload directory: %v", err)
	}

	var aiProvider analysis.Provider
	if cfg.AIAPIKey != "" {
		aiProvider = analysis.NewOpenAIProvider(analysis.OpenAIConfig{
			APIKey: cfg.AIAPIKey, Model: cfg.AIModel, APIURL: cfg.AIAPIURL, Timeout: cfg.AITimeout,
		})
		log.Printf("AI document analysis enabled (provider=%s, model=%s)", aiProvider.Name(), cfg.AIModel)
	} else {
		log.Printf("AI document analysis disabled; set OPENAI_API_KEY to enable scanning")
	}

	api := httpapi.New(db, cfg, aiProvider)
	if err := api.ResumePendingAnalyses(ctx); err != nil {
		log.Printf("resume pending analysis jobs: %v", err)
	}
	server := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           api.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       90 * time.Second,
	}

	go func() {
		log.Printf("DocuForge API listening on %s", cfg.HTTPAddr)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("http server: %v", err)
		}
	}()

	<-ctx.Done()
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Printf("http shutdown: %v", err)
	}
}
