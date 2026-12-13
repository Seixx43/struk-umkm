// Package httpapi adalah lapisan HTTP: routing stdlib Go 1.22+
// (method + pattern), CORS, logging, dan error JSON yang konsisten.
package httpapi

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Seixx43/struk-umkm/backend/internal/domain"
	"github.com/Seixx43/struk-umkm/backend/internal/extractor"
	"github.com/Seixx43/struk-umkm/backend/internal/repository"
	"github.com/Seixx43/struk-umkm/backend/internal/service"
)

type Handler struct {
	svc    *service.Service
	logger *slog.Logger
}

func New(svc *service.Service, logger *slog.Logger) http.Handler {
	h := &Handler{svc: svc, logger: logger}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", h.health)
	mux.HandleFunc("GET /api/transactions", h.listTransactions)
	mux.HandleFunc("POST /api/transactions", h.createTransaction)
	mux.HandleFunc("GET /api/transactions/{id}", h.getTransaction)
	mux.HandleFunc("DELETE /api/transactions/{id}", h.deleteTransaction)
	mux.HandleFunc("POST /api/extract", h.extract)
	mux.HandleFunc("GET /api/stats", h.stats)
	return h.middleware(mux)
}

func (h *Handler) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		// CORS untuk frontend Next.js di origin berbeda (dev & compose).
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
		h.logger.Info("request", "method", r.Method, "path", r.URL.Path,
			"duration_ms", time.Since(start).Milliseconds())
	})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func (h *Handler) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "ok",
		"mode":   h.svc.Mode(),
	})
}

func filterFromRequest(r *http.Request) repository.Filter {
	q := r.URL.Query()
	return repository.Filter{
		Month:    q.Get("month"),
		Category: q.Get("category"),
		Query:    q.Get("q"),
	}
}

func (h *Handler) listTransactions(w http.ResponseWriter, r *http.Request) {
	txs, err := h.svc.List(r.Context(), filterFromRequest(r))
	if err != nil {
		h.logger.Error("list transactions", "error", err)
		writeError(w, http.StatusInternalServerError, "Gagal memuat transaksi.")
		return
	}
	if r.URL.Query().Get("format") == "csv" {
		writeCSV(w, txs)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"transactions": txs})
}

func writeCSV(w http.ResponseWriter, txs []domain.Transaction) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="transaksi-strukku.csv"`)
	writer := csv.NewWriter(w)
	_ = writer.Write([]string{"tanggal", "merchant", "kategori", "subtotal", "pajak", "diskon", "total", "metode_pembayaran", "sumber"})
	for _, tx := range txs {
		_ = writer.Write([]string{
			tx.Date, tx.Merchant, string(tx.Category),
			strconv.FormatInt(tx.Subtotal, 10), strconv.FormatInt(tx.Tax, 10),
			strconv.FormatInt(tx.Discount, 10), strconv.FormatInt(tx.Total, 10),
			tx.PaymentMethod, tx.Source,
		})
	}
	writer.Flush()
}

type createRequest struct {
	domain.Extraction
	Source string `json:"source"`
}

func (h *Handler) createTransaction(w http.ResponseWriter, r *http.Request) {
	var req createRequest
	decoder := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	if err := decoder.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "Body harus JSON yang valid.")
		return
	}
	tx, err := h.svc.Create(r.Context(), req.Extraction, req.Source)
	if errors.Is(err, domain.ErrValidation) {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err != nil {
		h.logger.Error("create transaction", "error", err)
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan transaksi.")
		return
	}
	writeJSON(w, http.StatusCreated, tx)
}

func (h *Handler) getTransaction(w http.ResponseWriter, r *http.Request) {
	tx, err := h.svc.Get(r.Context(), r.PathValue("id"))
	if errors.Is(err, repository.ErrNotFound) {
		writeError(w, http.StatusNotFound, "Transaksi tidak ditemukan.")
		return
	}
	if err != nil {
		h.logger.Error("get transaction", "error", err)
		writeError(w, http.StatusInternalServerError, "Gagal memuat transaksi.")
		return
	}
	writeJSON(w, http.StatusOK, tx)
}

func (h *Handler) deleteTransaction(w http.ResponseWriter, r *http.Request) {
	err := h.svc.Delete(r.Context(), r.PathValue("id"))
	if errors.Is(err, repository.ErrNotFound) {
		writeError(w, http.StatusNotFound, "Transaksi tidak ditemukan.")
		return
	}
	if err != nil {
		h.logger.Error("delete transaction", "error", err)
		writeError(w, http.StatusInternalServerError, "Gagal menghapus transaksi.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) extract(w http.ResponseWriter, r *http.Request) {
	// Batasi body sedikit di atas batas file untuk overhead multipart.
	r.Body = http.MaxBytesReader(w, r.Body, extractor.MaxFileBytes+(1<<20))
	if err := r.ParseMultipartForm(extractor.MaxFileBytes); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeError(w, http.StatusRequestEntityTooLarge, "Ukuran file melebihi batas 5MB.")
			return
		}
		writeError(w, http.StatusBadRequest, "Upload harus berupa form multipart dengan field \"file\".")
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "Field \"file\" wajib diisi.")
		return
	}
	defer file.Close()

	if header.Size > extractor.MaxFileBytes {
		writeError(w, http.StatusRequestEntityTooLarge, "Ukuran file melebihi batas 5MB.")
		return
	}
	mimeType := header.Header.Get("Content-Type")
	if !extractor.AllowedMIMETypes[mimeType] {
		writeError(w, http.StatusUnsupportedMediaType,
			fmt.Sprintf("Tipe file %q tidak didukung. Gunakan JPG, PNG, atau WebP.", mimeType))
		return
	}
	bytes, err := io.ReadAll(io.LimitReader(file, extractor.MaxFileBytes+1))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Gagal membaca file upload.")
		return
	}
	if int64(len(bytes)) > extractor.MaxFileBytes {
		writeError(w, http.StatusRequestEntityTooLarge, "Ukuran file melebihi batas 5MB.")
		return
	}

	result, err := h.svc.Extract(r.Context(), extractor.File{
		Bytes: bytes, MIMEType: mimeType, Name: header.Filename,
	})
	if err != nil {
		h.logger.Error("extract", "error", err)
		status := http.StatusBadGateway
		if strings.Contains(err.Error(), "validasi") {
			status = http.StatusUnprocessableEntity
		}
		writeError(w, status, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *Handler) stats(w http.ResponseWriter, r *http.Request) {
	stats, err := h.svc.Stats(r.Context(), r.URL.Query().Get("month"))
	if err != nil {
		h.logger.Error("stats", "error", err)
		writeError(w, http.StatusInternalServerError, "Gagal memuat statistik.")
		return
	}
	writeJSON(w, http.StatusOK, stats)
}
