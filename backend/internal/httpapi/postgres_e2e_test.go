package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Seixx43/struk-umkm/backend/internal/extractor"
	"github.com/Seixx43/struk-umkm/backend/internal/repository"
	"github.com/Seixx43/struk-umkm/backend/internal/service"
	"github.com/Seixx43/struk-umkm/backend/internal/storage"
)

// TestPostgresEndToEnd menjalankan alur API penuh terhadap PostgreSQL
// asli: register, undangan, antrean ekstraksi, approval, budget, CSV,
// PDF, unduh foto struk, dan penolakan lintas workspace. Di-skip bila
// TEST_DATABASE_URL kosong (CI menyediakan service container postgres).
func TestPostgresEndToEnd(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL kosong; melewati uji end-to-end PostgreSQL")
	}
	ctx := context.Background()
	repo, err := repository.NewPostgres(ctx, url)
	if err != nil {
		t.Fatalf("koneksi PostgreSQL: %v", err)
	}
	defer repo.Close()
	if err := repo.Migrate(ctx); err != nil {
		t.Fatalf("migrasi: %v", err)
	}
	// Migrasi kedua harus idempoten.
	if err := repo.Migrate(ctx); err != nil {
		t.Fatalf("migrasi ulang: %v", err)
	}

	store, err := storage.NewLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc := service.NewWithStorage(repo, extractor.NewSample(), store)
	handler := New(svc, slog.New(slog.NewTextHandler(io.Discard, nil)))

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	owner := register(t, handler, "Owner E2E", "owner-e2e-"+suffix+"@strukku.test")
	staffEmail := "staff-e2e-" + suffix + "@strukku.test"

	// Undangan -> staff daftar -> terima undangan.
	invite := createInvite(t, handler, owner, staffEmail, "staff")
	staff := register(t, handler, "Staff E2E", staffEmail)
	rec := do(t, handler, &client{cookie: staff.cookie}, http.MethodPost, "/api/invites/accept",
		strings.NewReader(fmt.Sprintf(`{"token":%q}`, invite.Token)), "application/json")
	if rec.Code != http.StatusOK {
		t.Fatalf("accept invite = %d; body %s", rec.Code, rec.Body)
	}
	var accepted struct {
		Workspace struct {
			ID   string `json:"id"`
			Role string `json:"role"`
		} `json:"workspace"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &accepted); err != nil {
		t.Fatal(err)
	}
	if accepted.Workspace.ID != owner.workspaceID || accepted.Workspace.Role != "staff" {
		t.Fatalf("workspace hasil accept salah: %s", rec.Body)
	}
	staff.workspaceID = owner.workspaceID

	// Staff upload struk -> job antre -> worker memproses -> done.
	jobID := uploadExtract(t, handler, staff)
	processOne(t, svc)
	rec = do(t, handler, staff, http.MethodGet, "/api/extract/jobs/"+jobID, nil, "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"done"`) {
		t.Fatalf("job setelah diproses = %d; body %s", rec.Code, rec.Body)
	}

	// Staff menyimpan transaksi dari job: status pending, ada foto struk.
	month := time.Now().Format("2006-01")
	date := month + "-10"
	payload := strings.Replace(payloadFor("Toko E2E Postgres", 150000, date),
		`"source": "manual"`,
		fmt.Sprintf(`"source": "contoh", "extractionJobId": %q`, jobID), 1)
	rec = do(t, handler, staff, http.MethodPost, "/api/transactions",
		strings.NewReader(payload), "application/json")
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST transaksi staff = %d; body %s", rec.Code, rec.Body)
	}
	var created struct {
		ID         string `json:"id"`
		Status     string `json:"status"`
		HasReceipt bool   `json:"hasReceipt"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.Status != "pending" || !created.HasReceipt {
		t.Fatalf("transaksi staff harus pending + hasReceipt: %s", rec.Body)
	}

	// Owner approve, buat budget, cek ringkasan.
	rec = do(t, handler, owner, http.MethodPost,
		"/api/transactions/"+created.ID+"/approve", nil, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("approve = %d; body %s", rec.Code, rec.Body)
	}
	rec = do(t, handler, owner, http.MethodPost, "/api/budgets",
		strings.NewReader(fmt.Sprintf(
			`{"category":"bahan-baku","period":%q,"limitAmount":1000000}`, month)),
		"application/json")
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST budget = %d; body %s", rec.Code, rec.Body)
	}
	rec = do(t, handler, owner, http.MethodGet,
		"/api/budgets/summary?period="+month, nil, "")
	if rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), `"approvedSpend":150000`) {
		t.Fatalf("budget summary = %d; body %s", rec.Code, rec.Body)
	}

	// CSV + PDF memuat transaksi approved.
	rec = do(t, handler, owner, http.MethodGet,
		"/api/transactions?format=csv&month="+month, nil, "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Toko E2E Postgres") {
		t.Fatalf("CSV = %d; body %s", rec.Code, rec.Body)
	}
	rec = do(t, handler, owner, http.MethodGet,
		"/api/reports/monthly?month="+month, nil, "")
	if rec.Code != http.StatusOK ||
		!strings.HasPrefix(rec.Body.String(), "%PDF") ||
		!strings.Contains(rec.Body.String(), "Toko E2E Postgres") ||
		!strings.Contains(rec.Body.String(), "Rp150.000") {
		t.Fatalf("PDF = %d; body %.200s", rec.Code, rec.Body)
	}

	// Foto struk bisa diunduh member workspace.
	rec = do(t, handler, staff, http.MethodGet,
		"/api/transactions/"+created.ID+"/receipt", nil, "")
	if rec.Code != http.StatusOK || rec.Body.String() != string(pngBytes) {
		t.Fatalf("GET receipt = %d; body %q", rec.Code, rec.Body)
	}

	// Orang luar: workspace, job, transaksi, receipt, PDF semuanya tertutup.
	outsider := register(t, handler, "Outsider E2E", "outsider-e2e-"+suffix+"@strukku.test")
	for _, path := range []string{
		"/api/transactions/" + created.ID,
		"/api/transactions/" + created.ID + "/receipt",
		"/api/extract/jobs/" + jobID,
	} {
		rec = do(t, handler, outsider, http.MethodGet, path, nil, "")
		if rec.Code != http.StatusNotFound {
			t.Errorf("GET %s dari workspace lain = %d, mau 404", path, rec.Code)
		}
	}
	rec = do(t, handler, outsider, http.MethodGet,
		"/api/reports/monthly?month="+month, nil, "")
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "Toko E2E Postgres") {
		t.Errorf("PDF workspace lain tidak boleh memuat merchant ini: %d", rec.Code)
	}
	// Header workspace milik orang lain juga 404.
	forged := &client{cookie: outsider.cookie, workspaceID: owner.workspaceID}
	rec = do(t, handler, forged, http.MethodGet, "/api/transactions", nil, "")
	if rec.Code != http.StatusNotFound {
		t.Errorf("header workspace orang lain = %d, mau 404", rec.Code)
	}
}
