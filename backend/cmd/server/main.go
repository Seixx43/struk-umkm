// StrukKu backend: REST API Go (stdlib net/http) + PostgreSQL (pgx).
//
// Environment:
//
//	DATABASE_URL    wajib, contoh postgres://strukku:strukku@localhost:5432/strukku?sslmode=disable
//	GEMINI_API_KEY  opsional; kosong = mode contoh tanpa biaya
//	GEMINI_MODEL    opsional; default gemini-2.5-flash
//	PORT            opsional; default 8080
package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/Seixx43/struk-umkm/backend/internal/extractor"
	"github.com/Seixx43/struk-umkm/backend/internal/httpapi"
	"github.com/Seixx43/struk-umkm/backend/internal/repository"
	"github.com/Seixx43/struk-umkm/backend/internal/service"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))

	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		logger.Error("DATABASE_URL wajib diisi, contoh: postgres://strukku:strukku@localhost:5432/strukku?sslmode=disable")
		os.Exit(1)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	repo, err := repository.NewPostgres(ctx, databaseURL)
	if err != nil {
		logger.Error("koneksi database gagal", "error", err)
		os.Exit(1)
	}
	defer repo.Close()

	if err := repo.Migrate(ctx); err != nil {
		logger.Error("migrasi gagal", "error", err)
		os.Exit(1)
	}

	ext := extractor.FromEnv()
	svc := service.New(repo, ext)
	if err := svc.SeedIfEmpty(ctx); err != nil {
		logger.Error("seed data gagal", "error", err)
		os.Exit(1)
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	server := &http.Server{
		Addr:              ":" + port,
		Handler:           httpapi.New(svc, logger),
		ReadHeaderTimeout: 10 * time.Second,
	}
	logger.Info("StrukKu backend berjalan", "port", port, "mode_ekstraksi", ext.Mode())
	if err := server.ListenAndServe(); err != nil {
		logger.Error("server berhenti", "error", err)
		os.Exit(1)
	}
}
