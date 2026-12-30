package httpapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Seixx43/struk-umkm/backend/internal/extractor"
	"github.com/Seixx43/struk-umkm/backend/internal/repository"
	"github.com/Seixx43/struk-umkm/backend/internal/service"
)

func testServer(t *testing.T) http.Handler {
	t.Helper()
	handler, _ := testServerWithService(t)
	return handler
}

// testServerWithService juga mengembalikan service-nya, supaya test
// Phase 2 bisa menggerakkan worker (ProcessOneJob) dan menyuntik jam.
func testServerWithService(t *testing.T) (http.Handler, *service.Service) {
	t.Helper()
	svc := service.New(repository.NewMemory(), extractor.NewSample())
	return New(svc, slog.New(slog.NewTextHandler(io.Discard, nil))), svc
}

// client adalah sesi uji: cookie + workspace aktif.
type client struct {
	cookie      string
	workspaceID string
	userID      string
}

func do(t *testing.T, handler http.Handler, c *client, method, path string, body io.Reader, contentType string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, body)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if c != nil {
		if c.cookie != "" {
			req.AddCookie(&http.Cookie{Name: SessionCookie, Value: c.cookie})
		}
		if c.workspaceID != "" {
			req.Header.Set(WorkspaceHeader, c.workspaceID)
		}
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func register(t *testing.T, handler http.Handler, name, email string) *client {
	t.Helper()
	payload := fmt.Sprintf(`{"name":%q,"email":%q,"password":"password-uji-123","workspaceName":"Bisnis %s"}`,
		name, email, name)
	rec := do(t, handler, nil, http.MethodPost, "/api/auth/register",
		strings.NewReader(payload), "application/json")
	if rec.Code != http.StatusCreated {
		t.Fatalf("register %s = %d; body %s", email, rec.Code, rec.Body)
	}
	var result struct {
		User struct {
			ID string `json:"id"`
		} `json:"user"`
		Workspaces []struct {
			ID   string `json:"id"`
			Role string `json:"role"`
		} `json:"workspaces"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Workspaces) != 1 || result.Workspaces[0].Role != "owner" {
		t.Fatalf("register harus membuat workspace owner: %s", rec.Body)
	}
	c := &client{workspaceID: result.Workspaces[0].ID, userID: result.User.ID}
	for _, cookie := range rec.Result().Cookies() {
		if cookie.Name == SessionCookie {
			c.cookie = cookie.Value
			if !cookie.HttpOnly {
				t.Error("cookie sesi harus HttpOnly")
			}
		}
	}
	if c.cookie == "" {
		t.Fatal("register tidak memasang cookie sesi")
	}
	return c
}

func payloadFor(merchant string, total int64, date string) string {
	return fmt.Sprintf(`{
	  "merchant": %q, "date": %q,
	  "items": [{"name": "Kopi 200g", "qty": 1, "unitPrice": %d}],
	  "subtotal": %d, "tax": 0, "discount": 0, "total": %d,
	  "paymentMethod": "QRIS", "category": "bahan-baku", "source": "manual"
	}`, merchant, date, total, total, total)
}

var validPayload = payloadFor("Toko Uji", 90000, "2026-12-10")

func createTx(t *testing.T, handler http.Handler, c *client, payload string) (id, status string) {
	t.Helper()
	rec := do(t, handler, c, http.MethodPost, "/api/transactions",
		strings.NewReader(payload), "application/json")
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST transaksi = %d; body %s", rec.Code, rec.Body)
	}
	var created struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	return created.ID, created.Status
}

func TestAuthRegisterLoginLogoutMe(t *testing.T) {
	handler := testServer(t)
	owner := register(t, handler, "Aries", "aries@uji.id")

	// me dengan cookie valid
	rec := do(t, handler, owner, http.MethodGet, "/api/auth/me", nil, "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "aries@uji.id") {
		t.Errorf("GET me = %d body %s", rec.Code, rec.Body)
	}
	// me tanpa cookie -> 401
	rec = do(t, handler, nil, http.MethodGet, "/api/auth/me", nil, "")
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("GET me tanpa login = %d, mau 401", rec.Code)
	}
	// register email sama -> 409
	rec = do(t, handler, nil, http.MethodPost, "/api/auth/register",
		strings.NewReader(`{"name":"Lain","email":"aries@uji.id","password":"password-uji-123"}`),
		"application/json")
	if rec.Code != http.StatusConflict {
		t.Errorf("register duplikat = %d, mau 409", rec.Code)
	}
	// login password salah & email tak dikenal: sama-sama 401 generik
	for _, body := range []string{
		`{"email":"aries@uji.id","password":"salah-password"}`,
		`{"email":"tidak-ada@uji.id","password":"password-uji-123"}`,
	} {
		rec = do(t, handler, nil, http.MethodPost, "/api/auth/login",
			strings.NewReader(body), "application/json")
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("login gagal %s = %d, mau 401", body, rec.Code)
		}
	}
	// login benar
	rec = do(t, handler, nil, http.MethodPost, "/api/auth/login",
		strings.NewReader(`{"email":"aries@uji.id","password":"password-uji-123"}`),
		"application/json")
	if rec.Code != http.StatusOK {
		t.Fatalf("login = %d; body %s", rec.Code, rec.Body)
	}
	loggedIn := &client{}
	for _, cookie := range rec.Result().Cookies() {
		if cookie.Name == SessionCookie {
			loggedIn.cookie = cookie.Value
		}
	}
	// logout membatalkan sesi
	rec = do(t, handler, loggedIn, http.MethodPost, "/api/auth/logout", nil, "")
	if rec.Code != http.StatusNoContent {
		t.Errorf("logout = %d, mau 204", rec.Code)
	}
	rec = do(t, handler, loggedIn, http.MethodGet, "/api/auth/me", nil, "")
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("me setelah logout = %d, mau 401", rec.Code)
	}
}

func TestUnauthenticatedAndMissingWorkspace(t *testing.T) {
	handler := testServer(t)
	owner := register(t, handler, "Aries", "aries@uji.id")

	for _, path := range []string{"/api/transactions", "/api/stats", "/api/members", "/api/budgets", "/api/audit-logs"} {
		rec := do(t, handler, nil, http.MethodGet, path, nil, "")
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("GET %s tanpa login = %d, mau 401", path, rec.Code)
		}
	}
	noWorkspace := &client{cookie: owner.cookie}
	rec := do(t, handler, noWorkspace, http.MethodGet, "/api/transactions", nil, "")
	if rec.Code != http.StatusBadRequest {
		t.Errorf("tanpa header workspace = %d, mau 400", rec.Code)
	}
}

func TestOwnerTransactionFlowAndCSV(t *testing.T) {
	handler := testServer(t)
	owner := register(t, handler, "Aries", "aries@uji.id")

	id, status := createTx(t, handler, owner, validPayload)
	if status != "approved" {
		t.Errorf("transaksi owner harus langsung approved, dapat %q", status)
	}
	rec := do(t, handler, owner, http.MethodGet, "/api/transactions?month=2026-12", nil, "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Toko Uji") {
		t.Errorf("GET list = %d body %s", rec.Code, rec.Body)
	}
	rec = do(t, handler, owner, http.MethodGet, "/api/stats?month=2026-12", nil, "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"total":90000`) {
		t.Errorf("GET stats = %d body %s", rec.Code, rec.Body)
	}
	rec = do(t, handler, owner, http.MethodGet, "/api/transactions?format=csv", nil, "")
	if rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), "tanggal,merchant,kategori") ||
		!strings.Contains(rec.Body.String(), "Toko Uji") {
		t.Errorf("CSV = %d body %s", rec.Code, rec.Body)
	}
	rec = do(t, handler, owner, http.MethodDelete, "/api/transactions/"+id, nil, "")
	if rec.Code != http.StatusNoContent {
		t.Errorf("DELETE = %d, mau 204", rec.Code)
	}
	rec = do(t, handler, owner, http.MethodGet, "/api/transactions/"+id, nil, "")
	if rec.Code != http.StatusNotFound {
		t.Errorf("GET setelah hapus = %d, mau 404", rec.Code)
	}
}

func TestCreateValidationError(t *testing.T) {
	handler := testServer(t)
	owner := register(t, handler, "Aries", "aries@uji.id")
	rec := do(t, handler, owner, http.MethodPost, "/api/transactions",
		strings.NewReader(`{"merchant":"","date":"2026-12-10","items":[],"total":0,"category":"bahan-baku"}`),
		"application/json")
	if rec.Code != http.StatusBadRequest {
		t.Errorf("POST invalid = %d, mau 400; body %s", rec.Code, rec.Body)
	}
}

// setupStaff membuat owner + staff di workspace yang sama.
func setupStaff(t *testing.T, handler http.Handler) (owner, staff *client) {
	t.Helper()
	owner = register(t, handler, "Owner", "owner@uji.id")
	staff = register(t, handler, "Staff", "staff@uji.id")
	rec := do(t, handler, owner, http.MethodPost, "/api/members",
		strings.NewReader(`{"email":"staff@uji.id","role":"staff"}`), "application/json")
	if rec.Code != http.StatusCreated {
		t.Fatalf("tambah staff = %d; body %s", rec.Code, rec.Body)
	}
	staff.workspaceID = owner.workspaceID
	return owner, staff
}

func TestStaffApprovalWorkflowAndRBAC(t *testing.T) {
	handler := testServer(t)
	owner, staff := setupStaff(t, handler)
	month := time.Now().Format("2006-01")
	date := time.Now().Format("2006-01-02")

	id, status := createTx(t, handler, staff, payloadFor("Belanja Staff", 50000, date))
	if status != "pending" {
		t.Fatalf("transaksi staff harus pending, dapat %q", status)
	}
	// Pending tidak masuk statistik maupun CSV.
	rec := do(t, handler, owner, http.MethodGet, "/api/stats?month="+month, nil, "")
	if !strings.Contains(rec.Body.String(), `"total":0`) ||
		!strings.Contains(rec.Body.String(), `"pendingCount":1`) {
		t.Errorf("stats sebelum approve harus total 0 pending 1: %s", rec.Body)
	}
	rec = do(t, handler, owner, http.MethodGet, "/api/transactions?format=csv", nil, "")
	if strings.Contains(rec.Body.String(), "Belanja Staff") {
		t.Errorf("CSV tidak boleh berisi transaksi pending: %s", rec.Body)
	}
	// Staff tidak boleh approve, mengelola member, budget, atau audit.
	for _, attempt := range []struct{ method, path, body string }{
		{http.MethodPost, "/api/transactions/" + id + "/approve", ""},
		{http.MethodPost, "/api/members", `{"email":"owner@uji.id","role":"admin"}`},
		{http.MethodPatch, "/api/members/" + staff.userID, `{"role":"owner"}`},
		{http.MethodDelete, "/api/members/" + owner.userID, ""},
		{http.MethodPost, "/api/budgets", `{"category":"bahan-baku","limitAmount":100000}`},
		{http.MethodGet, "/api/audit-logs", ""},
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
	// Owner approve -> masuk statistik.
	rec = do(t, handler, owner, http.MethodPost, "/api/transactions/"+id+"/approve", nil, "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"approved"`) {
		t.Fatalf("approve = %d body %s", rec.Code, rec.Body)
	}
	rec = do(t, handler, owner, http.MethodGet, "/api/stats?month="+month, nil, "")
	if !strings.Contains(rec.Body.String(), `"total":50000`) {
		t.Errorf("stats setelah approve harus total 50000: %s", rec.Body)
	}
	// Approve ulang -> konflik.
	rec = do(t, handler, owner, http.MethodPost, "/api/transactions/"+id+"/approve", nil, "")
	if rec.Code != http.StatusConflict {
		t.Errorf("approve ulang = %d, mau 409", rec.Code)
	}
	// Reject jalur pending lain.
	id2, _ := createTx(t, handler, staff, payloadFor("Belanja Ditolak", 70000, date))
	rec = do(t, handler, owner, http.MethodPost, "/api/transactions/"+id2+"/reject", nil, "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"rejected"`) {
		t.Errorf("reject = %d body %s", rec.Code, rec.Body)
	}
	rec = do(t, handler, owner, http.MethodGet, "/api/stats?month="+month, nil, "")
	if !strings.Contains(rec.Body.String(), `"total":50000`) {
		t.Errorf("rejected tidak boleh masuk stats: %s", rec.Body)
	}
	// Audit log owner berisi create/approve/reject/member.add.
	rec = do(t, handler, owner, http.MethodGet, "/api/audit-logs", nil, "")
	for _, action := range []string{"member.add", "transaction.create", "transaction.approve", "transaction.reject"} {
		if !strings.Contains(rec.Body.String(), action) {
			t.Errorf("audit log tidak berisi %s: %s", action, rec.Body)
		}
	}
}

func TestLastOwnerProtection(t *testing.T) {
	handler := testServer(t)
	owner := register(t, handler, "Owner", "owner@uji.id")

	rec := do(t, handler, owner, http.MethodPatch, "/api/members/"+owner.userID,
		strings.NewReader(`{"role":"staff"}`), "application/json")
	if rec.Code != http.StatusBadRequest {
		t.Errorf("turunkan owner terakhir = %d, mau 400", rec.Code)
	}
	rec = do(t, handler, owner, http.MethodDelete, "/api/members/"+owner.userID, nil, "")
	if rec.Code != http.StatusBadRequest {
		t.Errorf("hapus owner terakhir = %d, mau 400", rec.Code)
	}
}

func TestCrossWorkspaceIsolation(t *testing.T) {
	handler := testServer(t)
	alice := register(t, handler, "Alice", "alice@uji.id")
	bob := register(t, handler, "Bob", "bob@uji.id")
	month := time.Now().Format("2006-01")
	date := time.Now().Format("2006-01-02")

	aliceTx, _ := createTx(t, handler, alice, payloadFor("Rahasia Alice", 123000, date))
	// Budget Alice untuk cek isolasi budget juga.
	rec := do(t, handler, alice, http.MethodPost, "/api/budgets",
		strings.NewReader(fmt.Sprintf(`{"category":"bahan-baku","period":%q,"limitAmount":200000}`, month)),
		"application/json")
	if rec.Code != http.StatusCreated {
		t.Fatalf("budget alice = %d body %s", rec.Code, rec.Body)
	}
	var budget struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &budget)

	// Bob memakai workspace-nya sendiri: data Alice tidak terlihat.
	rec = do(t, handler, bob, http.MethodGet, "/api/transactions", nil, "")
	if strings.Contains(rec.Body.String(), "Rahasia Alice") {
		t.Errorf("list Bob bocor data Alice: %s", rec.Body)
	}
	for _, attempt := range []struct{ method, path, body string }{
		{http.MethodGet, "/api/transactions/" + aliceTx, ""},
		{http.MethodPut, "/api/transactions/" + aliceTx, payloadFor("Dibajak", 1, date)},
		{http.MethodDelete, "/api/transactions/" + aliceTx, ""},
		{http.MethodPost, "/api/transactions/" + aliceTx + "/approve", ""},
		{http.MethodPut, "/api/budgets/" + budget.ID, `{"category":"bahan-baku","limitAmount":1}`},
		{http.MethodDelete, "/api/budgets/" + budget.ID, ""},
	} {
		var body io.Reader
		if attempt.body != "" {
			body = strings.NewReader(attempt.body)
		}
		rec = do(t, handler, bob, attempt.method, attempt.path, body, "application/json")
		if rec.Code != http.StatusNotFound && rec.Code != http.StatusForbidden {
			t.Errorf("Bob %s %s = %d, mau 404/403", attempt.method, attempt.path, rec.Code)
		}
	}
	// Bob menunjuk workspace Alice langsung lewat header -> 404.
	intruder := &client{cookie: bob.cookie, workspaceID: alice.workspaceID}
	for _, path := range []string{"/api/transactions", "/api/stats", "/api/members", "/api/budgets/summary", "/api/audit-logs"} {
		rec = do(t, handler, intruder, http.MethodGet, path, nil, "")
		if rec.Code != http.StatusNotFound {
			t.Errorf("Bob header workspace Alice GET %s = %d, mau 404", path, rec.Code)
		}
	}
	// Stats & CSV Bob kosong dari data Alice.
	rec = do(t, handler, bob, http.MethodGet, "/api/stats?month="+month, nil, "")
	if !strings.Contains(rec.Body.String(), `"total":0`) {
		t.Errorf("stats Bob harus 0: %s", rec.Body)
	}
	rec = do(t, handler, bob, http.MethodGet, "/api/transactions?format=csv", nil, "")
	if strings.Contains(rec.Body.String(), "Rahasia Alice") {
		t.Errorf("CSV Bob bocor: %s", rec.Body)
	}
	// Data Alice utuh.
	rec = do(t, handler, alice, http.MethodGet, "/api/transactions/"+aliceTx, nil, "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Rahasia Alice") {
		t.Errorf("data Alice rusak: %d %s", rec.Code, rec.Body)
	}
}

func TestBudgetSummary(t *testing.T) {
	handler := testServer(t)
	owner, staff := setupStaff(t, handler)
	month := time.Now().Format("2006-01")
	date := time.Now().Format("2006-01-02")

	rec := do(t, handler, owner, http.MethodPost, "/api/budgets",
		strings.NewReader(fmt.Sprintf(`{"category":"bahan-baku","period":%q,"limitAmount":100000}`, month)),
		"application/json")
	if rec.Code != http.StatusCreated {
		t.Fatalf("buat budget = %d body %s", rec.Code, rec.Body)
	}
	// Duplikat kategori+periode -> 409.
	rec = do(t, handler, owner, http.MethodPost, "/api/budgets",
		strings.NewReader(fmt.Sprintf(`{"category":"bahan-baku","period":%q,"limitAmount":50000}`, month)),
		"application/json")
	if rec.Code != http.StatusConflict {
		t.Errorf("budget duplikat = %d, mau 409", rec.Code)
	}

	createTx(t, handler, owner, payloadFor("Approved", 80000, date)) // approved
	createTx(t, handler, staff, payloadFor("Pending", 30000, date))  // pending

	rec = do(t, handler, owner, http.MethodGet, "/api/budgets/summary?period="+month, nil, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("summary = %d body %s", rec.Code, rec.Body)
	}
	var summary struct {
		Rows []struct {
			Category      string  `json:"category"`
			LimitAmount   int64   `json:"limitAmount"`
			ApprovedSpend int64   `json:"approvedSpend"`
			PendingSpend  int64   `json:"pendingSpend"`
			PercentUsed   float64 `json:"percentUsed"`
		} `json:"rows"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &summary); err != nil {
		t.Fatal(err)
	}
	if len(summary.Rows) != 1 {
		t.Fatalf("summary rows = %d, mau 1: %s", len(summary.Rows), rec.Body)
	}
	row := summary.Rows[0]
	if row.LimitAmount != 100000 || row.ApprovedSpend != 80000 ||
		row.PendingSpend != 30000 || row.PercentUsed != 80 {
		t.Errorf("summary tidak sesuai: %+v", row)
	}
}

func TestDemoSeedIdempotent(t *testing.T) {
	repo := repository.NewMemory()
	svc := service.New(repo, extractor.NewSample())
	handler := New(svc, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ctx := httptest.NewRequest(http.MethodGet, "/", nil).Context()
	if err := svc.SeedDemo(ctx); err != nil {
		t.Fatal(err)
	}
	if err := svc.SeedDemo(ctx); err != nil {
		t.Fatalf("seed demo kedua harus idempoten: %v", err)
	}
	rec := do(t, handler, nil, http.MethodPost, "/api/auth/login",
		strings.NewReader(`{"email":"demo@strukku.id","password":"demo12345"}`), "application/json")
	if rec.Code != http.StatusOK {
		t.Fatalf("login demo = %d body %s", rec.Code, rec.Body)
	}
	var result struct {
		Workspaces []struct {
			ID string `json:"id"`
		} `json:"workspaces"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &result)
	demo := &client{workspaceID: result.Workspaces[0].ID}
	for _, cookie := range rec.Result().Cookies() {
		if cookie.Name == SessionCookie {
			demo.cookie = cookie.Value
		}
	}
	rec = do(t, handler, demo, http.MethodGet, "/api/transactions?status=pending", nil, "")
	if !strings.Contains(rec.Body.String(), "pending") {
		t.Errorf("workspace demo harus punya transaksi pending: %s", rec.Body)
	}
	rec = do(t, handler, demo, http.MethodGet, "/api/budgets/summary", nil, "")
	if !strings.Contains(rec.Body.String(), `"limitAmount":1500000`) {
		t.Errorf("workspace demo harus punya budget: %s", rec.Body)
	}
}

func TestCORSAndSecureCookieConfig(t *testing.T) {
	svc := service.New(repository.NewMemory(), extractor.NewSample())
	handler := NewWithConfig(svc, slog.New(slog.NewTextHandler(io.Discard, nil)),
		Config{CORSOrigins: []string{"https://strukku.example.app"}, CookieSecure: true})

	req := httptest.NewRequest(http.MethodOptions, "/api/transactions", nil)
	req.Header.Set("Origin", "https://strukku.example.app")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Header().Get("Access-Control-Allow-Origin") != "https://strukku.example.app" ||
		rec.Header().Get("Access-Control-Allow-Credentials") != "true" {
		t.Errorf("CORS origin terdaftar salah: %v", rec.Header())
	}
	req = httptest.NewRequest(http.MethodOptions, "/api/transactions", nil)
	req.Header.Set("Origin", "https://jahat.example.com")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Errorf("CORS origin tak terdaftar tidak boleh diizinkan: %v", rec.Header())
	}

	rec = do(t, handler, nil, http.MethodPost, "/api/auth/register",
		strings.NewReader(`{"name":"A","email":"a@uji.id","password":"password-uji-123"}`),
		"application/json")
	for _, cookie := range rec.Result().Cookies() {
		if cookie.Name == SessionCookie {
			if !cookie.Secure || cookie.SameSite != http.SameSiteNoneMode {
				t.Errorf("cookie produksi harus Secure + SameSite=None: %+v", cookie)
			}
		}
	}
}

func uploadRequest(t *testing.T, fileName, mimeType string, content []byte) (*bytes.Buffer, string) {
	t.Helper()
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	header := make(map[string][]string)
	header["Content-Disposition"] = []string{`form-data; name="file"; filename="` + fileName + `"`}
	header["Content-Type"] = []string{mimeType}
	part, err := writer.CreatePart(header)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return &buf, writer.FormDataContentType()
}

func TestExtractSampleModeRequiresAuth(t *testing.T) {
	handler, svc := testServerWithService(t)
	png := []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}

	body, contentType := uploadRequest(t, "struk.png", "image/png", png)
	rec := do(t, handler, nil, http.MethodPost, "/api/extract", body, contentType)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("extract tanpa login = %d, mau 401", rec.Code)
	}

	owner := register(t, handler, "Aries", "aries@uji.id")
	body, contentType = uploadRequest(t, "struk.png", "image/png", png)
	rec = do(t, handler, owner, http.MethodPost, "/api/extract", body, contentType)
	// Kontrak Phase 2: upload mengantrekan job (202), bukan hasil langsung.
	if rec.Code != http.StatusAccepted {
		t.Fatalf("POST extract = %d, mau 202; body %s", rec.Code, rec.Body)
	}
	var queued struct {
		Job struct {
			ID     string `json:"id"`
			Status string `json:"status"`
		} `json:"job"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &queued); err != nil {
		t.Fatal(err)
	}
	if queued.Job.ID == "" || queued.Job.Status != "queued" {
		t.Fatalf("job awal harus queued: %s", rec.Body)
	}

	processed, err := svc.ProcessOneJob(httptest.NewRequest(http.MethodGet, "/", nil).Context())
	if err != nil || !processed {
		t.Fatalf("ProcessOneJob = %v, %v", processed, err)
	}
	rec = do(t, handler, owner, http.MethodGet, "/api/extract/jobs/"+queued.Job.ID, nil, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET job = %d; body %s", rec.Code, rec.Body)
	}
	var done struct {
		Job struct {
			Status string `json:"status"`
			Result struct {
				Mode       string `json:"mode"`
				Extraction struct {
					Merchant string `json:"merchant"`
					Total    int64  `json:"total"`
				} `json:"extraction"`
			} `json:"result"`
		} `json:"job"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &done); err != nil {
		t.Fatal(err)
	}
	if done.Job.Status != "done" || done.Job.Result.Mode != "contoh" ||
		done.Job.Result.Extraction.Total <= 0 || done.Job.Result.Extraction.Merchant == "" {
		t.Errorf("hasil ekstraksi contoh tidak masuk akal: %s", rec.Body)
	}
}

func TestExtractRejectsBadTypeAndOversize(t *testing.T) {
	handler := testServer(t)
	owner := register(t, handler, "Aries", "aries@uji.id")

	body, contentType := uploadRequest(t, "dokumen.pdf", "application/pdf", []byte("%PDF"))
	rec := do(t, handler, owner, http.MethodPost, "/api/extract", body, contentType)
	if rec.Code != http.StatusUnsupportedMediaType {
		t.Errorf("tipe PDF = %d, mau 415", rec.Code)
	}

	big := make([]byte, extractor.MaxFileBytes+1)
	body, contentType = uploadRequest(t, "besar.png", "image/png", big)
	rec = do(t, handler, owner, http.MethodPost, "/api/extract", body, contentType)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("file besar = %d, mau 413; body %s", rec.Code, rec.Body)
	}
}

// TestRuntimeSmokeHTTP menjalankan server HTTP sungguhan (httptest)
// dengan cookie jar, meniru alur browser: daftar -> simpan -> statistik.
func TestRuntimeSmokeHTTP(t *testing.T) {
	server := httptest.NewServer(testServer(t))
	defer server.Close()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	httpClient := &http.Client{Jar: jar}

	resp, err := httpClient.Post(server.URL+"/api/auth/register", "application/json",
		strings.NewReader(`{"name":"Smoke","email":"smoke@uji.id","password":"password-uji-123","workspaceName":"Smoke"}`))
	if err != nil {
		t.Fatal(err)
	}
	var auth struct {
		Workspaces []struct {
			ID string `json:"id"`
		} `json:"workspaces"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&auth); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated || len(auth.Workspaces) != 1 {
		t.Fatalf("register smoke = %d workspaces=%d", resp.StatusCode, len(auth.Workspaces))
	}

	req, _ := http.NewRequest(http.MethodPost, server.URL+"/api/transactions",
		strings.NewReader(validPayload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(WorkspaceHeader, auth.Workspaces[0].ID)
	resp, err = httpClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create smoke = %d", resp.StatusCode)
	}

	req, _ = http.NewRequest(http.MethodGet, server.URL+"/api/stats?month=2026-12", nil)
	req.Header.Set(WorkspaceHeader, auth.Workspaces[0].ID)
	resp, err = httpClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), `"total":90000`) {
		t.Errorf("stats smoke = %d body %s", resp.StatusCode, body)
	}
}
