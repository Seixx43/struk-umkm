// Package httpapi adalah lapisan HTTP: routing stdlib Go 1.22+
// (method + pattern), CORS berkredensial, cookie sesi, logging,
// dan error JSON yang konsisten.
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

const SessionCookie = "strukku_session"
const WorkspaceHeader = "X-Workspace-ID"

// Config mengatur CORS dan cookie. Produksi cross-origin
// (frontend Vercel -> backend Render) membutuhkan CORS_ORIGIN berisi
// origin frontend persis dan COOKIE_SECURE=true, yang mengubah cookie
// menjadi SameSite=None; Secure agar browser mau mengirimnya.
type Config struct {
	CORSOrigins  []string
	CookieSecure bool
}

type Handler struct {
	svc    *service.Service
	logger *slog.Logger
	config Config
}

func New(svc *service.Service, logger *slog.Logger) http.Handler {
	return NewWithConfig(svc, logger, Config{CORSOrigins: []string{"http://localhost:3000"}})
}

func NewWithConfig(svc *service.Service, logger *slog.Logger, config Config) http.Handler {
	h := &Handler{svc: svc, logger: logger, config: config}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", h.health)

	mux.HandleFunc("POST /api/auth/register", h.register)
	mux.HandleFunc("POST /api/auth/login", h.login)
	mux.HandleFunc("POST /api/auth/logout", h.logout)
	mux.HandleFunc("GET /api/auth/me", h.me)

	mux.HandleFunc("GET /api/workspaces", h.listWorkspaces)
	mux.HandleFunc("POST /api/workspaces", h.createWorkspace)

	mux.HandleFunc("GET /api/members", h.listMembers)
	mux.HandleFunc("POST /api/members", h.addMember)
	mux.HandleFunc("PATCH /api/members/{userId}", h.changeMemberRole)
	mux.HandleFunc("DELETE /api/members/{userId}", h.removeMember)

	mux.HandleFunc("POST /api/invites", h.createInvite)
	mux.HandleFunc("GET /api/invites", h.listInvites)
	mux.HandleFunc("DELETE /api/invites/{id}", h.revokeInvite)
	mux.HandleFunc("POST /api/invites/accept", h.acceptInvite)

	mux.HandleFunc("GET /api/transactions", h.listTransactions)
	mux.HandleFunc("POST /api/transactions", h.createTransaction)
	mux.HandleFunc("GET /api/transactions/{id}", h.getTransaction)
	mux.HandleFunc("PUT /api/transactions/{id}", h.updateTransaction)
	mux.HandleFunc("DELETE /api/transactions/{id}", h.deleteTransaction)
	mux.HandleFunc("POST /api/transactions/{id}/approve", h.reviewTransaction(true))
	mux.HandleFunc("POST /api/transactions/{id}/reject", h.reviewTransaction(false))
	mux.HandleFunc("GET /api/transactions/{id}/receipt", h.transactionReceipt)
	mux.HandleFunc("POST /api/extract", h.extract)
	mux.HandleFunc("GET /api/extract/jobs/{id}", h.getExtractJob)
	mux.HandleFunc("POST /api/extract/jobs/{id}/retry", h.retryExtractJob)
	mux.HandleFunc("GET /api/reports/monthly", h.monthlyReport)
	mux.HandleFunc("GET /api/stats", h.stats)

	mux.HandleFunc("GET /api/budgets", h.listBudgets)
	mux.HandleFunc("POST /api/budgets", h.createBudget)
	mux.HandleFunc("PUT /api/budgets/{id}", h.updateBudget)
	mux.HandleFunc("DELETE /api/budgets/{id}", h.deleteBudget)
	mux.HandleFunc("GET /api/budgets/summary", h.budgetSummary)

	mux.HandleFunc("GET /api/audit-logs", h.listAudit)
	return h.middleware(mux)
}

func (h *Handler) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		// CORS berkredensial: origin harus cocok persis dengan daftar
		// yang dikonfigurasi; wildcard tidak pernah dipakai bersama cookie.
		if origin := r.Header.Get("Origin"); origin != "" {
			for _, allowed := range h.config.CORSOrigins {
				if origin == allowed {
					w.Header().Set("Access-Control-Allow-Origin", origin)
					w.Header().Set("Access-Control-Allow-Credentials", "true")
					w.Header().Add("Vary", "Origin")
					break
				}
			}
		}
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, "+WorkspaceHeader)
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

// writeServiceError memetakan error service/domain ke status HTTP.
func (h *Handler) writeServiceError(w http.ResponseWriter, err error, fallback string) {
	switch {
	case errors.Is(err, service.ErrUnauthorized):
		writeError(w, http.StatusUnauthorized, "Email atau password salah, atau sesi sudah berakhir. Silakan masuk lagi.")
	case errors.Is(err, service.ErrForbidden):
		// Pesan spesifik dari service (setelah prefix sentinel)
		// diteruskan apa adanya; selain itu pesan generik.
		message := strings.TrimPrefix(err.Error(), service.ErrForbidden.Error()+": ")
		if message == err.Error() {
			message = "Peran Anda di workspace ini tidak mengizinkan tindakan tersebut."
		}
		writeError(w, http.StatusForbidden, message)
	case errors.Is(err, repository.ErrNotFound):
		writeError(w, http.StatusNotFound, "Data tidak ditemukan.")
	case errors.Is(err, service.ErrConflict), errors.Is(err, repository.ErrConflict):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, domain.ErrValidation):
		writeError(w, http.StatusBadRequest, err.Error())
	default:
		h.logger.Error(fallback, "error", err)
		writeError(w, http.StatusInternalServerError, fallback)
	}
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	decoder := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	if err := decoder.Decode(target); err != nil {
		writeError(w, http.StatusBadRequest, "Body harus JSON yang valid.")
		return false
	}
	return true
}

func (h *Handler) setSessionCookie(w http.ResponseWriter, token string) {
	cookie := &http.Cookie{
		Name: SessionCookie, Value: token, Path: "/",
		HttpOnly: true, MaxAge: int(service.SessionTTL.Seconds()),
		SameSite: http.SameSiteLaxMode,
	}
	if h.config.CookieSecure {
		cookie.Secure = true
		cookie.SameSite = http.SameSiteNoneMode
	}
	http.SetCookie(w, cookie)
}

func (h *Handler) clearSessionCookie(w http.ResponseWriter) {
	cookie := &http.Cookie{
		Name: SessionCookie, Value: "", Path: "/",
		HttpOnly: true, MaxAge: -1, SameSite: http.SameSiteLaxMode,
	}
	if h.config.CookieSecure {
		cookie.Secure = true
		cookie.SameSite = http.SameSiteNoneMode
	}
	http.SetCookie(w, cookie)
}

func sessionToken(r *http.Request) string {
	cookie, err := r.Cookie(SessionCookie)
	if err != nil {
		return ""
	}
	return cookie.Value
}

// requireUser mengautentikasi cookie sesi; menulis 401 bila gagal.
func (h *Handler) requireUser(w http.ResponseWriter, r *http.Request) (domain.User, bool) {
	user, err := h.svc.Authenticate(r.Context(), sessionToken(r))
	if err != nil {
		writeError(w, http.StatusUnauthorized, "Silakan masuk terlebih dahulu.")
		return domain.User{}, false
	}
	return user, true
}

// requireActor = requireUser + validasi membership workspace aktif.
func (h *Handler) requireActor(w http.ResponseWriter, r *http.Request) (service.Actor, bool) {
	user, ok := h.requireUser(w, r)
	if !ok {
		return service.Actor{}, false
	}
	actor, err := h.svc.ResolveActor(r.Context(), user, r.Header.Get(WorkspaceHeader))
	if err != nil {
		if errors.Is(err, domain.ErrValidation) {
			writeError(w, http.StatusBadRequest, err.Error())
		} else {
			// Workspace orang lain / tidak ada: sama-sama 404.
			writeError(w, http.StatusNotFound, "Workspace tidak ditemukan.")
		}
		return service.Actor{}, false
	}
	return actor, true
}

func (h *Handler) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "ok",
		"mode":   h.svc.Mode(),
	})
}

// --- Auth ---

type registerRequest struct {
	Name          string `json:"name"`
	Email         string `json:"email"`
	Password      string `json:"password"`
	WorkspaceName string `json:"workspaceName"`
}

func (h *Handler) register(w http.ResponseWriter, r *http.Request) {
	var req registerRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	result, err := h.svc.Register(r.Context(), req.Name, req.Email, req.Password, req.WorkspaceName)
	if err != nil {
		h.writeServiceError(w, err, "Gagal mendaftarkan akun.")
		return
	}
	h.setSessionCookie(w, result.Token)
	writeJSON(w, http.StatusCreated, result)
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	result, err := h.svc.Login(r.Context(), req.Email, req.Password)
	if err != nil {
		h.writeServiceError(w, err, "Gagal masuk.")
		return
	}
	h.setSessionCookie(w, result.Token)
	writeJSON(w, http.StatusOK, result)
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	_ = h.svc.Logout(r.Context(), sessionToken(r))
	h.clearSessionCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) me(w http.ResponseWriter, r *http.Request) {
	user, ok := h.requireUser(w, r)
	if !ok {
		return
	}
	result, err := h.svc.Me(r.Context(), user)
	if err != nil {
		h.writeServiceError(w, err, "Gagal memuat profil.")
		return
	}
	writeJSON(w, http.StatusOK, result)
}

// --- Workspaces & members ---

func (h *Handler) listWorkspaces(w http.ResponseWriter, r *http.Request) {
	user, ok := h.requireUser(w, r)
	if !ok {
		return
	}
	workspaces, err := h.svc.ListWorkspaces(r.Context(), user)
	if err != nil {
		h.writeServiceError(w, err, "Gagal memuat workspace.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"workspaces": workspaces})
}

func (h *Handler) createWorkspace(w http.ResponseWriter, r *http.Request) {
	user, ok := h.requireUser(w, r)
	if !ok {
		return
	}
	var req struct {
		Name string `json:"name"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	workspace, err := h.svc.CreateWorkspace(r.Context(), user, req.Name)
	if err != nil {
		h.writeServiceError(w, err, "Gagal membuat workspace.")
		return
	}
	writeJSON(w, http.StatusCreated, workspace)
}

func (h *Handler) listMembers(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.requireActor(w, r)
	if !ok {
		return
	}
	members, err := h.svc.ListMembers(r.Context(), actor)
	if err != nil {
		h.writeServiceError(w, err, "Gagal memuat member.")
		return
	}
	if members == nil {
		members = []domain.Member{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"members": members, "role": actor.Role})
}

func (h *Handler) addMember(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.requireActor(w, r)
	if !ok {
		return
	}
	var req struct {
		Email string      `json:"email"`
		Role  domain.Role `json:"role"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	member, err := h.svc.AddMember(r.Context(), actor, req.Email, req.Role)
	if err != nil {
		h.writeServiceError(w, err, "Gagal menambahkan member.")
		return
	}
	writeJSON(w, http.StatusCreated, member)
}

func (h *Handler) changeMemberRole(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.requireActor(w, r)
	if !ok {
		return
	}
	var req struct {
		Role domain.Role `json:"role"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := h.svc.ChangeMemberRole(r.Context(), actor, r.PathValue("userId"), req.Role); err != nil {
		h.writeServiceError(w, err, "Gagal mengubah peran member.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) removeMember(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.requireActor(w, r)
	if !ok {
		return
	}
	if err := h.svc.RemoveMember(r.Context(), actor, r.PathValue("userId")); err != nil {
		h.writeServiceError(w, err, "Gagal menghapus member.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// --- Transaksi ---

func filterFromRequest(r *http.Request) repository.Filter {
	q := r.URL.Query()
	return repository.Filter{
		Month:    q.Get("month"),
		Category: q.Get("category"),
		Query:    q.Get("q"),
		Status:   q.Get("status"),
	}
}

func (h *Handler) listTransactions(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.requireActor(w, r)
	if !ok {
		return
	}
	filter := filterFromRequest(r)
	if r.URL.Query().Get("format") == "csv" {
		// CSV pembukuan hanya berisi transaksi approved.
		filter.Status = string(domain.StatusApproved)
	}
	txs, err := h.svc.ListTransactions(r.Context(), actor, filter)
	if err != nil {
		h.writeServiceError(w, err, "Gagal memuat transaksi.")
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
	_ = writer.Write([]string{"tanggal", "merchant", "kategori", "status", "subtotal", "pajak", "diskon", "total", "metode_pembayaran", "sumber"})
	for _, tx := range txs {
		_ = writer.Write([]string{
			tx.Date, tx.Merchant, string(tx.Category), string(tx.Status),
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
	// ExtractionJobID opsional: job ekstraksi done yang gambar
	// struk aslinya dilekatkan ke transaksi ini.
	ExtractionJobID string `json:"extractionJobId"`
}

func (h *Handler) createTransaction(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.requireActor(w, r)
	if !ok {
		return
	}
	var req createRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	tx, err := h.svc.CreateTransactionFromJob(r.Context(), actor, req.Extraction, req.Source, req.ExtractionJobID)
	if err != nil {
		h.writeServiceError(w, err, "Gagal menyimpan transaksi.")
		return
	}
	writeJSON(w, http.StatusCreated, tx)
}

func (h *Handler) getTransaction(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.requireActor(w, r)
	if !ok {
		return
	}
	tx, err := h.svc.GetTransaction(r.Context(), actor, r.PathValue("id"))
	if err != nil {
		h.writeServiceError(w, err, "Gagal memuat transaksi.")
		return
	}
	writeJSON(w, http.StatusOK, tx)
}

func (h *Handler) updateTransaction(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.requireActor(w, r)
	if !ok {
		return
	}
	var req createRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	tx, err := h.svc.UpdateTransaction(r.Context(), actor, r.PathValue("id"), req.Extraction, req.Source)
	if err != nil {
		h.writeServiceError(w, err, "Gagal mengubah transaksi.")
		return
	}
	writeJSON(w, http.StatusOK, tx)
}

func (h *Handler) reviewTransaction(approve bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		actor, ok := h.requireActor(w, r)
		if !ok {
			return
		}
		tx, err := h.svc.ReviewTransaction(r.Context(), actor, r.PathValue("id"), approve)
		if err != nil {
			h.writeServiceError(w, err, "Gagal mereview transaksi.")
			return
		}
		writeJSON(w, http.StatusOK, tx)
	}
}

func (h *Handler) deleteTransaction(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.requireActor(w, r)
	if !ok {
		return
	}
	if err := h.svc.DeleteTransaction(r.Context(), actor, r.PathValue("id")); err != nil {
		h.writeServiceError(w, err, "Gagal menghapus transaksi.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// extract menerima upload gambar struk, menyimpannya, dan membuat
// job ekstraksi di antrean (202). Hasil diambil lewat
// GET /api/extract/jobs/{id} setelah worker memprosesnya.
func (h *Handler) extract(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.requireActor(w, r)
	if !ok {
		return
	}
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

	job, err := h.svc.CreateExtractionJob(r.Context(), actor, extractor.File{
		Bytes: bytes, MIMEType: mimeType, Name: header.Filename,
	})
	if err != nil {
		h.writeServiceError(w, err, "Gagal mengantrekan ekstraksi struk.")
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"job": job})
}

func (h *Handler) stats(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.requireActor(w, r)
	if !ok {
		return
	}
	stats, err := h.svc.Stats(r.Context(), actor, r.URL.Query().Get("month"))
	if err != nil {
		h.writeServiceError(w, err, "Gagal memuat statistik.")
		return
	}
	writeJSON(w, http.StatusOK, stats)
}

// --- Budget ---

type budgetRequest struct {
	Category    domain.Category `json:"category"`
	Period      string          `json:"period"`
	LimitAmount domain.Rupiah   `json:"limitAmount"`
}

func (h *Handler) listBudgets(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.requireActor(w, r)
	if !ok {
		return
	}
	budgets, err := h.svc.ListBudgets(r.Context(), actor, r.URL.Query().Get("period"))
	if err != nil {
		h.writeServiceError(w, err, "Gagal memuat budget.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"budgets": budgets})
}

func (h *Handler) createBudget(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.requireActor(w, r)
	if !ok {
		return
	}
	var req budgetRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	budget, err := h.svc.CreateBudget(r.Context(), actor, req.Category, req.Period, req.LimitAmount)
	if err != nil {
		h.writeServiceError(w, err, "Gagal membuat budget.")
		return
	}
	writeJSON(w, http.StatusCreated, budget)
}

func (h *Handler) updateBudget(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.requireActor(w, r)
	if !ok {
		return
	}
	var req budgetRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	budget, err := h.svc.UpdateBudget(r.Context(), actor, r.PathValue("id"), req.Category, req.Period, req.LimitAmount)
	if err != nil {
		h.writeServiceError(w, err, "Gagal mengubah budget.")
		return
	}
	writeJSON(w, http.StatusOK, budget)
}

func (h *Handler) deleteBudget(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.requireActor(w, r)
	if !ok {
		return
	}
	if err := h.svc.DeleteBudget(r.Context(), actor, r.PathValue("id")); err != nil {
		h.writeServiceError(w, err, "Gagal menghapus budget.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) budgetSummary(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.requireActor(w, r)
	if !ok {
		return
	}
	summary, err := h.svc.BudgetSummary(r.Context(), actor, r.URL.Query().Get("period"))
	if err != nil {
		h.writeServiceError(w, err, "Gagal memuat ringkasan budget.")
		return
	}
	writeJSON(w, http.StatusOK, summary)
}

func (h *Handler) listAudit(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.requireActor(w, r)
	if !ok {
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	logs, err := h.svc.ListAudit(r.Context(), actor, limit)
	if err != nil {
		h.writeServiceError(w, err, "Gagal memuat audit log.")
		return
	}
	if logs == nil {
		logs = []domain.AuditLog{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"auditLogs": logs})
}
