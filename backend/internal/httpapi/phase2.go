package httpapi

import (
	"net/http"
	"strconv"

	"github.com/Seixx43/struk-umkm/backend/internal/domain"
)

// --- Undangan workspace ---

func (h *Handler) createInvite(w http.ResponseWriter, r *http.Request) {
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
	invite, token, err := h.svc.CreateInvite(r.Context(), actor, req.Email, req.Role)
	if err != nil {
		h.writeServiceError(w, err, "Gagal membuat undangan.")
		return
	}
	// Token hanya muncul di respons ini, sekali.
	writeJSON(w, http.StatusCreated, map[string]any{
		"invite":     invite,
		"token":      token,
		"invitePath": "/invite/" + token,
	})
}

func (h *Handler) listInvites(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.requireActor(w, r)
	if !ok {
		return
	}
	invites, err := h.svc.ListInvites(r.Context(), actor)
	if err != nil {
		h.writeServiceError(w, err, "Gagal memuat undangan.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"invites": invites})
}

func (h *Handler) revokeInvite(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.requireActor(w, r)
	if !ok {
		return
	}
	if err := h.svc.RevokeInvite(r.Context(), actor, r.PathValue("id")); err != nil {
		h.writeServiceError(w, err, "Gagal mencabut undangan.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// acceptInvite hanya butuh login, tanpa header workspace: workspace
// tujuan ditentukan oleh token undangan itu sendiri.
func (h *Handler) acceptInvite(w http.ResponseWriter, r *http.Request) {
	user, ok := h.requireUser(w, r)
	if !ok {
		return
	}
	var req struct {
		Token string `json:"token"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	workspace, err := h.svc.AcceptInvite(r.Context(), user, req.Token)
	if err != nil {
		h.writeServiceError(w, err, "Gagal menerima undangan.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"workspace": workspace})
}

// --- Antrean ekstraksi ---

func (h *Handler) getExtractJob(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.requireActor(w, r)
	if !ok {
		return
	}
	job, err := h.svc.GetExtractionJob(r.Context(), actor, r.PathValue("id"))
	if err != nil {
		h.writeServiceError(w, err, "Gagal memuat status ekstraksi.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"job": job})
}

func (h *Handler) retryExtractJob(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.requireActor(w, r)
	if !ok {
		return
	}
	job, err := h.svc.RetryExtractionJob(r.Context(), actor, r.PathValue("id"))
	if err != nil {
		h.writeServiceError(w, err, "Gagal mengantrekan ulang ekstraksi.")
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"job": job})
}

// --- Gambar struk transaksi ---

func (h *Handler) transactionReceipt(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.requireActor(w, r)
	if !ok {
		return
	}
	receipt, err := h.svc.GetReceipt(r.Context(), actor, r.PathValue("id"))
	if err != nil {
		h.writeServiceError(w, err, "Gagal memuat gambar struk.")
		return
	}
	w.Header().Set("Content-Type", receipt.ContentType)
	w.Header().Set("Content-Disposition", `inline; filename="`+receipt.Filename+`"`)
	w.Header().Set("Content-Length", strconv.Itoa(len(receipt.Data)))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(receipt.Data)
}

// --- Laporan PDF bulanan ---

func (h *Handler) monthlyReport(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.requireActor(w, r)
	if !ok {
		return
	}
	pdf, filename, err := h.svc.MonthlyReportPDF(r.Context(), actor, r.URL.Query().Get("month"))
	if err != nil {
		h.writeServiceError(w, err, "Gagal membuat laporan PDF.")
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	w.Header().Set("Content-Length", strconv.Itoa(len(pdf)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(pdf)
}
