// StrukKu backend: REST API Go (stdlib net/http) + PostgreSQL (pgx).
//
// Environment:
//
//	DATABASE_URL    wajib, contoh postgres://strukku:strukku@localhost:5432/strukku?sslmode=disable
//	GEMINI_API_KEY  opsional; kosong = mode contoh tanpa biaya
//	GEMINI_MODEL    opsional; default gemini-2.5-flash
//	PORT            opsional; default 8080
//	CORS_ORIGIN     opsional; daftar origin frontend dipisah koma,
//	                default http://localhost:3000
//	COOKIE_SECURE   opsional; "true" untuk produksi HTTPS cross-origin
//	                (cookie SameSite=None; Secure)
//	SEED_DEMO       opsional; "true" membuat akun demo publik
//	                demo@strukku.id (tidak pernah otomatis)
package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"strings"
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
	if os.Getenv("SEED_DEMO") == "true" {
		if err := svc.SeedDemo(ctx); err != nil {
			logger.Error("seed demo gagal", "error", err)
			os.Exit(1)
		}
		logger.Info("akun demo siap", "email", service.DemoEmail)
	}

	corsOrigins := []string{"http://localhost:3000"}
	if raw := os.Getenv("CORS_ORIGIN"); raw != "" {
		corsOrigins = nil
		for _, origin := range strings.Split(raw, ",") {
			if origin = strings.TrimSpace(origin); origin != "" {
				corsOrigins = append(corsOrigins, origin)
			}
		}
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	server := &http.Server{
		Addr: ":" + port,
		Handler: httpapi.NewWithConfig(svc, logger, httpapi.Config{
			CORSOrigins:  corsOrigins,
			CookieSecure: os.Getenv("COOKIE_SECURE") == "true",
		}),
		ReadHeaderTimeout: 10 * time.Second,
	}
	logger.Info("StrukKu backend berjalan", "port", port, "mode_ekstraksi", ext.Mode())
	if err := server.ListenAndServe(); err != nil {
		logger.Error("server berhenti", "error", err)
		os.Exit(1)
	}
}
