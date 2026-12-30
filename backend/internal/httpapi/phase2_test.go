package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Seixx43/struk-umkm/backend/internal/domain"
	"github.com/Seixx43/struk-umkm/backend/internal/extractor"
	"github.com/Seixx43/struk-umkm/backend/internal/repository"
	"github.com/Seixx43/struk-umkm/backend/internal/service"
	"github.com/Seixx43/struk-umkm/backend/internal/storage"
)

func newPhase2Server(t *testing.T, ext extractor.Extractor, store storage.Storage) (http.Handler, *service.Service) {
	t.Helper()
	svc := service.NewWithStorage(repository.NewMemory(), ext, store)
	return New(svc, slog.New(slog.NewTextHandler(io.Discard, nil))), svc
}

func tempStorage(t *testing.T) (*storage.Local, string) {
	t.Helper()
	dir := t.TempDir()
	local, err := storage.NewLocal(dir)
	if err != nil {
		t.Fatal(err)
	}
	return local, dir
}

func processOne(t *testing.T, svc *service.Service) {
	t.Helper()
	processed, err := svc.ProcessOneJob(context.Background())
	if err != nil || !processed {
		t.Fatalf("ProcessOneJob = %v, %v; mau true, nil", processed, err)
	}
}

// --- Undangan ---

type inviteResponse struct {
	Invite struct {
		ID          string `json:"id"`
		WorkspaceID string `json:"workspaceId"`
		Email       string `json:"email"`
		Role        string `json:"role"`
		ExpiresAt   string `json:"expiresAt"`
		CreatedBy   string `json:"createdBy"`
	} `json:"invite"`
	Token      string `json:"token"`
	InvitePath string `json:"invitePath"`
}

func createInvite(t *testing.T, handler http.Handler, c *client, email, role string) inviteResponse {
	t.Helper()
	rec := do(t, handler, c, http.MethodPost, "/api/invites",
		strings.NewReader(fmt.Sprintf(`{"email":%q,"role":%q}`, email, role)), "application/json")
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST invite %s = %d; body %s", email, rec.Code, rec.Body)
	}
	var result inviteResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Token == "" || result.InvitePath != "/invite/"+result.Token {
		t.Fatalf("token/invitePath salah: %s", rec.Body)
	}
	if strings.Contains(rec.Body.String(), "tokenHash") {
		t.Errorf("hash token tidak boleh bocor: %s", rec.Body)
	}
	return result
}

func acceptInvite(t *testing.T, handler http.Handler, c *client, token string) (int, string) {
	t.Helper()
	// Tanpa header workspace, sesuai kontrak.
	noWorkspace := &client{cookie: c.cookie}
	rec := do(t, handler, noWorkspace, http.MethodPost, "/api/invites/accept",
		strings.NewReader(fmt.Sprintf(`{"token":%q}`, token)), "application/json")
	return rec.Code, rec.Body.String()
}

func TestInviteLifecycle(t *testing.T) {
	handler := testServer(t)
	owner := register(t, handler, "Owner", "owner@uji.id")

	invite := createInvite(t, handler, owner, "Baru@Uji.id", "staff")
	if invite.Invite.Email != "baru@uji.id" || invite.Invite.Role != "staff" ||
		invite.Invite.WorkspaceID != owner.workspaceID || invite.Invite.CreatedBy != owner.userID ||
		invite.Invite.ExpiresAt == "" {
		t.Errorf("invite tidak sesuai: %+v", invite.Invite)
	}

	rec := do(t, handler, owner, http.MethodGet, "/api/invites", nil, "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "baru@uji.id") {
		t.Fatalf("list invites = %d body %s", rec.Code, rec.Body)
	}

	invitee := register(t, handler, "Baru", "baru@uji.id")
	code, body := acceptInvite(t, handler, invitee, invite.Token)
	if code != http.StatusOK {
		t.Fatalf("accept = %d body %s", code, body)
	}
	var accepted struct {
		Workspace struct {
			ID   string `json:"id"`
			Name string `json:"name"`
			Role string `json:"role"`
		} `json:"workspace"`
	}
	if err := json.Unmarshal([]byte(body), &accepted); err != nil {
		t.Fatal(err)
	}
	if accepted.Workspace.ID != owner.workspaceID || accepted.Workspace.Role != "staff" ||
		accepted.Workspace.Name != "Bisnis Owner" {
		t.Errorf("workspace hasil accept salah: %s", body)
	}

	// Sekarang invitee bisa mengakses workspace itu sebagai staff.
	invitee.workspaceID = owner.workspaceID
	rec = do(t, handler, invitee, http.MethodGet, "/api/transactions", nil, "")
	if rec.Code != http.StatusOK {
		t.Errorf("invitee akses workspace = %d body %s", rec.Code, rec.Body)
	}
	// Undangan tidak lagi pending.
	rec = do(t, handler, owner, http.MethodGet, "/api/invites", nil, "")
	if strings.Contains(rec.Body.String(), "baru@uji.id") {
		t.Errorf("undangan diterima masih pending: %s", rec.Body)
	}
	// Audit mencatat create + accept.
	rec = do(t, handler, owner, http.MethodGet, "/api/audit-logs", nil, "")
	for _, action := range []string{"invite.create", "invite.accept"} {
		if !strings.Contains(rec.Body.String(), action) {
			t.Errorf("audit tidak berisi %s: %s", action, rec.Body)
		}
	}
}

func TestInviteReuseMismatchRevokeExpiry(t *testing.T) {
	handler, svc := testServerWithService(t)
	owner := register(t, handler, "Owner", "owner@uji.id")
	other := register(t, handler, "Lain", "lain@uji.id")
	tamu := register(t, handler, "Tamu", "tamu@uji.id")

	// Email tidak cocok: 400 jelas, undangan tidak terkonsumsi.
	invite := createInvite(t, handler, owner, "tamu@uji.id", "admin")
	code, body := acceptInvite(t, handler, other, invite.Token)
	if code != http.StatusBadRequest || !strings.Contains(body, "tamu@uji.id") {
		t.Errorf("accept email salah = %d body %s, mau 400 menyebut email tujuan", code, body)
	}
	code, body = acceptInvite(t, handler, tamu, invite.Token)
	if code != http.StatusOK || !strings.Contains(body, `"role":"admin"`) {
		t.Fatalf("accept email benar setelah mismatch = %d body %s", code, body)
	}
	// Sekali pakai: penerimaan ulang konflik.
	code, body = acceptInvite(t, handler, tamu, invite.Token)
	if code != http.StatusConflict || !strings.Contains(body, "sudah") {
		t.Errorf("accept ulang = %d body %s, mau 409", code, body)
	}
	// Token ngawur: 400, bukan 500.
	code, _ = acceptInvite(t, handler, tamu, "token-ngawur")
	if code != http.StatusBadRequest {
		t.Errorf("accept token ngawur = %d, mau 400", code)
	}

	// Cabut undangan.
	revoked := createInvite(t, handler, owner, "cabut@uji.id", "staff")
	rec := do(t, handler, owner, http.MethodDelete, "/api/invites/"+revoked.Invite.ID, nil, "")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("revoke = %d body %s", rec.Code, rec.Body)
	}
	cabut := register(t, handler, "Cabut", "cabut@uji.id")
	code, body = acceptInvite(t, handler, cabut, revoked.Token)
	if code != http.StatusBadRequest || !strings.Contains(body, "dicabut") {
		t.Errorf("accept undangan dicabut = %d body %s, mau 400 dicabut", code, body)
	}
	rec = do(t, handler, owner, http.MethodDelete, "/api/invites/"+revoked.Invite.ID, nil, "")
	if rec.Code != http.StatusConflict {
		t.Errorf("revoke ulang = %d, mau 409", rec.Code)
	}
	rec = do(t, handler, owner, http.MethodDelete,
		"/api/invites/11111111-2222-4333-8444-555555555555", nil, "")
	if rec.Code != http.StatusNotFound {
		t.Errorf("revoke tidak ada = %d, mau 404", rec.Code)
	}
	rec = do(t, handler, owner, http.MethodDelete, "/api/invites/bukan-uuid", nil, "")
	if rec.Code != http.StatusNotFound {
		t.Errorf("revoke id ngawur = %d, mau 404", rec.Code)
	}

	// Kedaluwarsa: buat undangan dengan jam 8 hari lalu (TTL 7 hari).
	svc.Now = func() time.Time { return time.Now().AddDate(0, 0, -8) }
	expired := createInvite(t, handler, owner, "kedaluwarsa@uji.id", "staff")
	svc.Now = nil
	late := register(t, handler, "Telat", "kedaluwarsa@uji.id")
	code, body = acceptInvite(t, handler, late, expired.Token)
	if code != http.StatusBadRequest || !strings.Contains(body, "kedaluwarsa") {
		t.Errorf("accept kedaluwarsa = %d body %s, mau 400 kedaluwarsa", code, body)
	}
	rec = do(t, handler, owner, http.MethodGet, "/api/invites", nil, "")
	if strings.Contains(rec.Body.String(), "kedaluwarsa@uji.id") {
		t.Errorf("undangan kedaluwarsa tidak boleh tampil pending: %s", rec.Body)
	}
}

func TestInviteRBAC(t *testing.T) {
	handler := testServer(t)
	owner, staff := setupStaff(t, handler)
	admin := register(t, handler, "Admin", "admin@uji.id")
	rec := do(t, handler, owner, http.MethodPost, "/api/members",
		strings.NewReader(`{"email":"admin@uji.id","role":"admin"}`), "application/json")
	if rec.Code != http.StatusCreated {
		t.Fatalf("tambah admin = %d body %s", rec.Code, rec.Body)
	}
	admin.workspaceID = owner.workspaceID

	// Staff tidak boleh membuat/melihat/mencabut undangan.
	invite := createInvite(t, handler, owner, "target@uji.id", "staff")
	for _, attempt := range []struct{ method, path, body string }{
		{http.MethodPost, "/api/invites", `{"email":"x@uji.id","role":"staff"}`},
		{http.MethodGet, "/api/invites", ""},
		{http.MethodDelete, "/api/invites/" + invite.Invite.ID, ""},
	} {
		var body io.Reader
		if attempt.body != "" {
			body = strings.NewReader(attempt.body)
		}
		rec = do(t, handler, staff, attempt.method, attempt.path, body, "application/json")
		if rec.Code != http.StatusForbidden {
			t.Errorf("staff %s %s = %d, mau 403", attempt.method, attempt.path, rec.Code)
		}
	}

	// Admin boleh mengundang staff/admin, tidak boleh owner.
	rec = do(t, handler, admin, http.MethodPost, "/api/invites",
		strings.NewReader(`{"email":"calon-owner@uji.id","role":"owner"}`), "application/json")
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "admin tidak boleh") {
		t.Errorf("admin undang owner = %d body %s, mau 403 jelas", rec.Code, rec.Body)
	}
	createInvite(t, handler, admin, "calon-staff@uji.id", "staff")
	rec = do(t, handler, admin, http.MethodGet, "/api/invites", nil, "")
	if rec.Code != http.StatusOK {
		t.Errorf("admin list invites = %d, mau 200", rec.Code)
	}
	// Owner boleh mengundang owner.
	createInvite(t, handler, owner, "calon-owner@uji.id", "owner")
	// Role tidak dikenal: 400.
	rec = do(t, handler, owner, http.MethodPost, "/api/invites",
		strings.NewReader(`{"email":"x@uji.id","role":"superuser"}`), "application/json")
	if rec.Code != http.StatusBadRequest {
		t.Errorf("role ngawur = %d, mau 400", rec.Code)
	}
}

func TestInviteAlreadyMemberNotConsumed(t *testing.T) {
	handler := testServer(t)
	owner, staff := setupStaff(t, handler)

	invite := createInvite(t, handler, owner, "staff@uji.id", "admin")
	code, body := acceptInvite(t, handler, staff, invite.Token)
	if code != http.StatusConflict || !strings.Contains(body, "sudah menjadi member") {
		t.Fatalf("accept saat sudah member = %d body %s, mau 409", code, body)
	}
	// Undangan tidak terkonsumsi: setelah dikeluarkan, bisa diterima.
	rec := do(t, handler, owner, http.MethodDelete, "/api/members/"+staff.userID, nil, "")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("keluarkan staff = %d body %s", rec.Code, rec.Body)
	}
	code, body = acceptInvite(t, handler, staff, invite.Token)
	if code != http.StatusOK || !strings.Contains(body, `"role":"admin"`) {
		t.Errorf("accept setelah dikeluarkan = %d body %s, mau 200 admin", code, body)
	}
}

// --- Antrean ekstraksi ---

var pngBytes = []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 1, 2, 3}

func uploadExtract(t *testing.T, handler http.Handler, c *client) string {
	t.Helper()
	body, contentType := uploadRequest(t, "struk.png", "image/png", pngBytes)
	rec := do(t, handler, c, http.MethodPost, "/api/extract", body, contentType)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("POST extract = %d, mau 202; body %s", rec.Code, rec.Body)
	}
	var result struct {
		Job struct {
			ID          string `json:"id"`
			WorkspaceID string `json:"workspaceId"`
			Status      string `json:"status"`
			Attempts    int    `json:"attempts"`
			CreatedAt   string `json:"createdAt"`
		} `json:"job"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Job.Status != "queued" || result.Job.Attempts != 0 ||
		result.Job.WorkspaceID != c.workspaceID || result.Job.CreatedAt == "" {
		t.Fatalf("job awal salah: %s", rec.Body)
	}
	if strings.Contains(rec.Body.String(), "storageKey") ||
		strings.Contains(rec.Body.String(), "extractions/") {
		t.Errorf("kunci storage tidak boleh bocor: %s", rec.Body)
	}
	return result.Job.ID
}

type jobView struct {
	Status   string `json:"status"`
	Attempts int    `json:"attempts"`
	Error    string `json:"error"`
	Result   *struct {
		Mode       string   `json:"mode"`
		Warnings   []string `json:"warnings"`
		Extraction struct {
			Merchant string `json:"merchant"`
			Total    int64  `json:"total"`
		} `json:"extraction"`
	} `json:"result"`
}

func getJob(t *testing.T, handler http.Handler, c *client, id string) (int, jobView, string) {
	t.Helper()
	rec := do(t, handler, c, http.MethodGet, "/api/extract/jobs/"+id, nil, "")
	var result struct {
		Job jobView `json:"job"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &result)
	return rec.Code, result.Job, rec.Body.String()
}

func TestExtractionJobLifecycle(t *testing.T) {
	handler, svc := testServerWithService(t)
	owner := register(t, handler, "Owner", "owner@uji.id")

	jobID := uploadExtract(t, handler, owner)
	code, job, _ := getJob(t, handler, owner, jobID)
	if code != http.StatusOK || job.Status != "queued" || job.Result != nil {
		t.Fatalf("job queued = %d %+v", code, job)
	}
	// Retry job yang belum gagal: konflik.
	rec := do(t, handler, owner, http.MethodPost, "/api/extract/jobs/"+jobID+"/retry", nil, "")
	if rec.Code != http.StatusConflict {
		t.Errorf("retry job queued = %d, mau 409", rec.Code)
	}

	processOne(t, svc)
	code, job, body := getJob(t, handler, owner, jobID)
	if code != http.StatusOK || job.Status != "done" || job.Attempts != 1 ||
		job.Result == nil || job.Result.Mode != "contoh" ||
		job.Result.Extraction.Total <= 0 || job.Result.Warnings == nil {
		t.Fatalf("job done salah: %d %s", code, body)
	}
	// Antrean kosong: tidak ada yang diproses lagi.
	processed, err := svc.ProcessOneJob(context.Background())
	if err != nil || processed {
		t.Errorf("ProcessOneJob antrean kosong = %v, %v; mau false, nil", processed, err)
	}
	// Retry job done: konflik.
	rec = do(t, handler, owner, http.MethodPost, "/api/extract/jobs/"+jobID+"/retry", nil, "")
	if rec.Code != http.StatusConflict {
		t.Errorf("retry job done = %d, mau 409", rec.Code)
	}
}

type failingExtractor struct{}

func (failingExtractor) Mode() extractor.Mode { return extractor.ModeContoh }
func (failingExtractor) Extract(_ context.Context, _ extractor.File) (domain.Extraction, error) {
	return domain.Extraction{}, errors.New("Ekstraksi gagal: gambar struk buram (uji).")
}

func TestExtractionJobFailureRetryMaxAttempts(t *testing.T) {
	local, _ := tempStorage(t)
	handler, svc := newPhase2Server(t, failingExtractor{}, local)
	owner := register(t, handler, "Owner", "owner@uji.id")

	jobID := uploadExtract(t, handler, owner)
	for attempt := 1; attempt <= service.MaxJobAttempts; attempt++ {
		processOne(t, svc)
		code, job, body := getJob(t, handler, owner, jobID)
		if code != http.StatusOK || job.Status != "failed" ||
			job.Attempts != attempt || !strings.Contains(job.Error, "buram") {
			t.Fatalf("percobaan %d: job = %d %s", attempt, code, body)
		}
		rec := do(t, handler, owner, http.MethodPost, "/api/extract/jobs/"+jobID+"/retry", nil, "")
		if attempt < service.MaxJobAttempts {
			if rec.Code != http.StatusAccepted || !strings.Contains(rec.Body.String(), `"status":"queued"`) {
				t.Fatalf("retry %d = %d body %s, mau 202 queued", attempt, rec.Code, rec.Body)
			}
		} else if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "3 kali") {
			t.Errorf("retry melebihi batas = %d body %s, mau 409 jelas", rec.Code, rec.Body)
		}
	}
}

func TestExtractionJobCrossWorkspaceAndRetryPermission(t *testing.T) {
	local, _ := tempStorage(t)
	handler, svc := newPhase2Server(t, failingExtractor{}, local)
	owner, staff := setupStaff(t, handler)
	bob := register(t, handler, "Bob", "bob@uji.id")

	jobID := uploadExtract(t, handler, staff)
	// Workspace lain: GET dan retry sama-sama 404.
	if code, _, _ := getJob(t, handler, bob, jobID); code != http.StatusNotFound {
		t.Errorf("bob GET job orang = %d, mau 404", code)
	}
	rec := do(t, handler, bob, http.MethodPost, "/api/extract/jobs/"+jobID+"/retry", nil, "")
	if rec.Code != http.StatusNotFound {
		t.Errorf("bob retry job orang = %d, mau 404", rec.Code)
	}
	rec = do(t, handler, owner, http.MethodGet, "/api/extract/jobs/bukan-uuid", nil, "")
	if rec.Code != http.StatusNotFound {
		t.Errorf("GET job id ngawur = %d, mau 404", rec.Code)
	}

	processOne(t, svc) // job staff gagal
	// Staff lain (bukan pembuat, bukan reviewer) tidak boleh retry.
	staff2 := register(t, handler, "Staff2", "staff2@uji.id")
	rec = do(t, handler, owner, http.MethodPost, "/api/members",
		strings.NewReader(`{"email":"staff2@uji.id","role":"staff"}`), "application/json")
	if rec.Code != http.StatusCreated {
		t.Fatalf("tambah staff2 = %d body %s", rec.Code, rec.Body)
	}
	staff2.workspaceID = owner.workspaceID
	rec = do(t, handler, staff2, http.MethodPost, "/api/extract/jobs/"+jobID+"/retry", nil, "")
	if rec.Code != http.StatusForbidden {
		t.Errorf("retry staff lain = %d, mau 403", rec.Code)
	}
	// Pembuat boleh retry; owner juga boleh pada kegagalan berikutnya.
	rec = do(t, handler, staff, http.MethodPost, "/api/extract/jobs/"+jobID+"/retry", nil, "")
	if rec.Code != http.StatusAccepted {
		t.Errorf("retry pembuat = %d body %s, mau 202", rec.Code, rec.Body)
	}
	processOne(t, svc)
	rec = do(t, handler, owner, http.MethodPost, "/api/extract/jobs/"+jobID+"/retry", nil, "")
	if rec.Code != http.StatusAccepted {
		t.Errorf("retry owner = %d body %s, mau 202", rec.Code, rec.Body)
	}
}

// --- Gambar struk pada transaksi ---

func countStoredObjects(t *testing.T, dir string) int {
	t.Helper()
	count := 0
	err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() && !strings.HasSuffix(path, ".contenttype") {
			count++
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return count
}

func payloadWithJob(merchant string, total int64, date, jobID string) string {
	payload := payloadFor(merchant, total, date)
	return strings.Replace(payload, `"source": "manual"`,
		fmt.Sprintf(`"source": "manual", "extractionJobId": %q`, jobID), 1)
}

func TestReceiptAttachDownloadAndSharedJob(t *testing.T) {
	local, dir := tempStorage(t)
	handler, svc := newPhase2Server(t, extractor.NewSample(), local)
	owner := register(t, handler, "Owner", "owner@uji.id")
	bob := register(t, handler, "Bob", "bob@uji.id")

	jobID := uploadExtract(t, handler, owner)
	processOne(t, svc)

	create := func(merchant string) (string, string) {
		rec := do(t, handler, owner, http.MethodPost, "/api/transactions",
			strings.NewReader(payloadWithJob(merchant, 90000, "2026-12-10", jobID)),
			"application/json")
		if rec.Code != http.StatusCreated {
			t.Fatalf("buat transaksi %s = %d body %s", merchant, rec.Code, rec.Body)
		}
		var created struct {
			ID string `json:"id"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &created)
		return created.ID, rec.Body.String()
	}
	tx1, body1 := create("Toko Struk Satu")
	for _, fragment := range []string{
		`"hasReceipt":true`, `"receiptContentType":"image/png"`,
		fmt.Sprintf(`"receiptSize":%d`, len(pngBytes)),
		`"extractionJobId":"` + jobID + `"`,
	} {
		if !strings.Contains(body1, fragment) {
			t.Errorf("respons transaksi tidak berisi %s: %s", fragment, body1)
		}
	}
	if strings.Contains(body1, "receipts/") || strings.Contains(body1, "extractions/") {
		t.Errorf("kunci storage bocor di JSON transaksi: %s", body1)
	}
	// Job yang sama untuk transaksi kedua.
	tx2, _ := create("Toko Struk Dua")

	// Unduh gambar: isi persis, tipe benar, inline.
	rec := do(t, handler, owner, http.MethodGet, "/api/transactions/"+tx1+"/receipt", nil, "")
	if rec.Code != http.StatusOK || rec.Body.String() != string(pngBytes) {
		t.Fatalf("GET receipt = %d body %q", rec.Code, rec.Body)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "image/png" {
		t.Errorf("Content-Type receipt = %q", ct)
	}
	if cd := rec.Header().Get("Content-Disposition"); !strings.HasPrefix(cd, "inline;") {
		t.Errorf("Content-Disposition receipt = %q, mau inline", cd)
	}
	// Workspace lain: 404.
	rec = do(t, handler, bob, http.MethodGet, "/api/transactions/"+tx1+"/receipt", nil, "")
	if rec.Code != http.StatusNotFound {
		t.Errorf("bob GET receipt orang = %d, mau 404", rec.Code)
	}

	// Update transaksi tidak menghilangkan gambar.
	rec = do(t, handler, owner, http.MethodPut, "/api/transactions/"+tx2,
		strings.NewReader(payloadFor("Toko Struk Dua Baru", 95000, "2026-12-10")), "application/json")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"hasReceipt":true`) {
		t.Errorf("update harus mempertahankan receipt: %d %s", rec.Code, rec.Body)
	}

	// Hapus transaksi pertama: gambar transaksi kedua tetap utuh
	// (salinan objek per transaksi).
	rec = do(t, handler, owner, http.MethodDelete, "/api/transactions/"+tx1, nil, "")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("hapus tx1 = %d", rec.Code)
	}
	rec = do(t, handler, owner, http.MethodGet, "/api/transactions/"+tx2+"/receipt", nil, "")
	if rec.Code != http.StatusOK || rec.Body.String() != string(pngBytes) {
		t.Errorf("receipt tx2 setelah tx1 dihapus = %d, mau tetap 200", rec.Code)
	}
	// Hapus transaksi kedua: objek salinannya ikut terhapus,
	// tersisa gambar asli milik job saja.
	rec = do(t, handler, owner, http.MethodDelete, "/api/transactions/"+tx2, nil, "")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("hapus tx2 = %d", rec.Code)
	}
	if count := countStoredObjects(t, dir); count != 1 {
		t.Errorf("objek tersisa = %d, mau 1 (gambar asli job)", count)
	}

	// Transaksi manual tanpa gambar: hasReceipt false, receipt 404.
	manualID, _ := createTx(t, handler, owner, validPayload)
	rec = do(t, handler, owner, http.MethodGet, "/api/transactions/"+manualID, nil, "")
	if !strings.Contains(rec.Body.String(), `"hasReceipt":false`) {
		t.Errorf("transaksi manual harus hasReceipt false: %s", rec.Body)
	}
	rec = do(t, handler, owner, http.MethodGet, "/api/transactions/"+manualID+"/receipt", nil, "")
	if rec.Code != http.StatusNotFound {
		t.Errorf("receipt transaksi manual = %d, mau 404", rec.Code)
	}

	// Job workspace lain: 404. Job belum done: 409. ID ngawur: 404.
	bobJob := uploadExtract(t, handler, bob)
	processOne(t, svc)
	rec = do(t, handler, owner, http.MethodPost, "/api/transactions",
		strings.NewReader(payloadWithJob("Pinjam Job", 1000, "2026-12-10", bobJob)), "application/json")
	if rec.Code != http.StatusNotFound {
		t.Errorf("transaksi dengan job workspace lain = %d, mau 404", rec.Code)
	}
	queuedJob := uploadExtract(t, handler, owner)
	rec = do(t, handler, owner, http.MethodPost, "/api/transactions",
		strings.NewReader(payloadWithJob("Belum Selesai", 1000, "2026-12-10", queuedJob)), "application/json")
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "belum selesai") {
		t.Errorf("transaksi dengan job queued = %d body %s, mau 409", rec.Code, rec.Body)
	}
	rec = do(t, handler, owner, http.MethodPost, "/api/transactions",
		strings.NewReader(payloadWithJob("Job Ngawur", 1000, "2026-12-10", "bukan-uuid")), "application/json")
	if rec.Code != http.StatusNotFound {
		t.Errorf("transaksi dengan job id ngawur = %d, mau 404", rec.Code)
	}
}

// --- Laporan PDF ---

func TestMonthlyReportPDF(t *testing.T) {
	handler := testServer(t)
	owner, staff := setupStaff(t, handler)
	bob := register(t, handler, "Bob", "bob@uji.id")

	createTx(t, handler, owner, payloadFor("Toko PDF Uji", 1500000, "2026-12-05")) // approved
	createTx(t, handler, staff, payloadFor("Pending Rahasia PDF", 200000, "2026-12-06"))
	rejectedID, _ := createTx(t, handler, staff, payloadFor("Ditolak Rahasia PDF", 300000, "2026-12-07"))
	rec := do(t, handler, owner, http.MethodPost, "/api/transactions/"+rejectedID+"/reject", nil, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("reject = %d body %s", rec.Code, rec.Body)
	}
	createTx(t, handler, bob, payloadFor("Milik Tetangga PDF", 400000, "2026-12-05"))
	createTx(t, handler, owner, payloadFor("Bulan Lain PDF", 500000, "2026-11-05"))

	rec = do(t, handler, owner, http.MethodGet, "/api/reports/monthly?month=2026-12", nil, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET report = %d body %s", rec.Code, rec.Body)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/pdf" {
		t.Errorf("Content-Type report = %q", ct)
	}
	if cd := rec.Header().Get("Content-Disposition"); cd != `attachment; filename="laporan-strukku-2026-12.pdf"` {
		t.Errorf("Content-Disposition report = %q", cd)
	}
	body := rec.Body.String()
	if !strings.HasPrefix(body, "%PDF") || !strings.HasSuffix(strings.TrimSpace(body), "%EOF") {
		t.Errorf("report bukan PDF valid: awal %q", body[:min(20, len(body))])
	}
	for _, want := range []string{
		"Laporan Pengeluaran Bulanan", "Bisnis Owner", "Desember 2026",
		"Toko PDF Uji", "Rp1.500.000", "Total keseluruhan",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("PDF tidak berisi %q", want)
		}
	}
	for _, forbidden := range []string{
		"Pending Rahasia PDF", "Ditolak Rahasia PDF",
		"Milik Tetangga PDF", "Bulan Lain PDF",
	} {
		if strings.Contains(body, forbidden) {
			t.Errorf("PDF bocor berisi %q", forbidden)
		}
	}

	// Laporan Bob hanya berisi datanya sendiri.
	rec = do(t, handler, bob, http.MethodGet, "/api/reports/monthly?month=2026-12", nil, "")
	if !strings.Contains(rec.Body.String(), "Milik Tetangga PDF") ||
		strings.Contains(rec.Body.String(), "Toko PDF Uji") {
		t.Errorf("PDF Bob salah isi")
	}
	// Bulan tidak valid: 400. Tanpa login: 401.
	rec = do(t, handler, owner, http.MethodGet, "/api/reports/monthly?month=2026-13", nil, "")
	if rec.Code != http.StatusBadRequest {
		t.Errorf("month invalid = %d, mau 400", rec.Code)
	}
	rec = do(t, handler, nil, http.MethodGet, "/api/reports/monthly?month=2026-12", nil, "")
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("report tanpa login = %d, mau 401", rec.Code)
	}
}

func TestMonthlyReportPDFManyPages(t *testing.T) {
	handler := testServer(t)
	owner := register(t, handler, "Owner", "owner@uji.id")
	for i := 1; i <= 55; i++ {
		createTx(t, handler, owner,
			payloadFor(fmt.Sprintf("Merchant Baris %02d", i), 1000, "2026-11-05"))
	}
	rec := do(t, handler, owner, http.MethodGet, "/api/reports/monthly?month=2026-11", nil, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET report = %d", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{
		"Halaman 1 dari 2", "Halaman 2 dari 2",
		"Merchant Baris 01", "Merchant Baris 55", "Rp55.000",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("PDF banyak halaman tidak berisi %q", want)
		}
	}
	if count := strings.Count(body, "/Type /Page "); count != 2 {
		t.Errorf("jumlah objek halaman = %d, mau 2", count)
	}
}
