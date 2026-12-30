// StrukKu backend: REST API Go (stdlib net/http) + PostgreSQL (pgx).
//
// Environment:
//
//	DATABASE_URL        wajib, contoh postgres://strukku:strukku@localhost:5432/strukku?sslmode=disable
//	GEMINI_API_KEY      opsional; kosong = mode contoh tanpa biaya
//	GEMINI_MODEL        opsional; default gemini-2.5-flash
//	PORT                opsional; default 8080
//	CORS_ORIGIN         opsional; daftar origin frontend dipisah koma,
//	                    default http://localhost:3000
//	COOKIE_SECURE       opsional; "true" untuk produksi HTTPS cross-origin
//	                    (cookie SameSite=None; Secure)
//	SEED_DEMO           opsional; "true" membuat akun demo publik
//	                    demo@strukku.id (tidak pernah otomatis)
//	RECEIPT_STORAGE_DIR opsional; direktori gambar struk lokal,
//	                    default ./data/receipts (diabaikan bila S3 aktif)
//	S3_ENDPOINT         opsional; endpoint S3-kompatibel path-style,
//	                    contoh https://<account>.r2.cloudflarestorage.com
//	S3_BUCKET           opsional; bersama S3_ACCESS_KEY + S3_SECRET_KEY
//	                    mengaktifkan penyimpanan S3 (R2/MinIO/AWS)
//	S3_ACCESS_KEY       opsional; access key S3
//	S3_SECRET_KEY       opsional; secret key S3
//	S3_REGION           opsional; region S3, default us-east-1 (R2: auto)
//	WORKER_ENABLED      opsional; default true; "false" mematikan
//	                    worker antrean ekstraksi di proses ini
//	WORKER_POLL_MS      opsional; interval polling worker dalam
//	                    milidetik, default 500
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/Seixx43/struk-umkm/backend/internal/extractor"
	"github.com/Seixx43/struk-umkm/backend/internal/httpapi"
	"github.com/Seixx43/struk-umkm/backend/internal/repository"
	"github.com/Seixx43/struk-umkm/backend/internal/service"
	"github.com/Seixx43/struk-umkm/backend/internal/storage"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))

	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		logger.Error("DATABASE_URL wajib diisi, contoh: postgres://strukku:strukku@localhost:5432/strukku?sslmode=disable")
		os.Exit(1)
	}

	startupCtx, cancelStartup := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancelStartup()

	repo, err := repository.NewPostgres(startupCtx, databaseURL)
	if err != nil {
		logger.Error("koneksi database gagal", "error", err)
		os.Exit(1)
	}
	defer repo.Close()

	if err := repo.Migrate(startupCtx); err != nil {
		logger.Error("migrasi gagal", "error", err)
		os.Exit(1)
	}

	store, err := storage.FromEnv()
	if err != nil {
		logger.Error("penyimpanan struk gagal disiapkan", "error", err)
		os.Exit(1)
	}

	ext := extractor.FromEnv()
	svc := service.NewWithStorage(repo, ext, store)
	svc.Logger = logger
	if os.Getenv("SEED_DEMO") == "true" {
		if err := svc.SeedDemo(startupCtx); err != nil {
			logger.Error("seed demo gagal", "error", err)
			os.Exit(1)
		}
		logger.Info("akun demo siap", "email", service.DemoEmail)
	}

	// Worker antrean ekstraksi: konteks terpisah dari startup,
	// dibatalkan saat sinyal shutdown diterima.
	runCtx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	workerDone := make(chan struct{})
	if os.Getenv("WORKER_ENABLED") == "false" {
		close(workerDone)
		logger.Info("worker ekstraksi dimatikan (WORKER_ENABLED=false)")
	} else {
		pollMS := 500
		if raw := os.Getenv("WORKER_POLL_MS"); raw != "" {
			if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
				pollMS = parsed
			} else {
				logger.Warn("WORKER_POLL_MS tidak valid, memakai default 500", "nilai", raw)
			}
		}
		go func() {
			defer close(workerDone)
			svc.RunWorker(runCtx, time.Duration(pollMS)*time.Millisecond)
		}()
		logger.Info("worker ekstraksi berjalan", "poll_ms", pollMS)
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

	serverErr := make(chan error, 1)
	go func() { serverErr <- server.ListenAndServe() }()
	logger.Info("StrukKu backend berjalan", "port", port,
		"mode_ekstraksi", ext.Mode(), "penyimpanan_struk", store.Kind())

	select {
	case err := <-serverErr:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server berhenti", "error", err)
			stop()
			<-workerDone
			os.Exit(1)
		}
	case <-runCtx.Done():
		logger.Info("sinyal shutdown diterima, menghentikan server...")
		shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancelShutdown()
		if err := server.Shutdown(shutdownCtx); err != nil {
			logger.Error("shutdown HTTP gagal", "error", err)
		}
		<-workerDone
		logger.Info("server berhenti dengan bersih")
	}
}
