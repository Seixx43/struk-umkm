package httpapi

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Seixx43/struk-umkm/backend/internal/extractor"
	"github.com/Seixx43/struk-umkm/backend/internal/repository"
	"github.com/Seixx43/struk-umkm/backend/internal/service"
)

func testServer(t *testing.T) http.Handler {
	t.Helper()
	svc := service.New(repository.NewMemory(), extractor.NewSample())
	return New(svc, slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func do(t *testing.T, handler http.Handler, method, path string, body io.Reader, contentType string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, body)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

const validPayload = `{
  "merchant": "Toko Uji", "date": "2026-12-10",
  "items": [{"name": "Kopi 200g", "qty": 2, "unitPrice": 45000}],
  "subtotal": 90000, "tax": 0, "discount": 0, "total": 90000,
  "paymentMethod": "QRIS", "category": "bahan-baku", "source": "manual"
}`

func TestCreateListGetDeleteTransaction(t *testing.T) {
	handler := testServer(t)

	rec := do(t, handler, http.MethodPost, "/api/transactions", strings.NewReader(validPayload), "application/json")
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST = %d, mau 201; body %s", rec.Code, rec.Body)
	}
	var created struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil || created.ID == "" {
		t.Fatalf("respons POST tidak berisi id: %v %s", err, rec.Body)
	}

	rec = do(t, handler, http.MethodGet, "/api/transactions?month=2026-12", nil, "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Toko Uji") {
		t.Errorf("GET list = %d body %s", rec.Code, rec.Body)
	}

	rec = do(t, handler, http.MethodGet, "/api/transactions/"+created.ID, nil, "")
	if rec.Code != http.StatusOK {
		t.Errorf("GET detail = %d, mau 200", rec.Code)
	}

	rec = do(t, handler, http.MethodGet, "/api/stats?month=2026-12", nil, "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"total":90000`) {
		t.Errorf("GET stats = %d body %s", rec.Code, rec.Body)
	}

	rec = do(t, handler, http.MethodDelete, "/api/transactions/"+created.ID, nil, "")
	if rec.Code != http.StatusNoContent {
		t.Errorf("DELETE = %d, mau 204", rec.Code)
	}
	rec = do(t, handler, http.MethodGet, "/api/transactions/"+created.ID, nil, "")
	if rec.Code != http.StatusNotFound {
		t.Errorf("GET setelah hapus = %d, mau 404", rec.Code)
	}
}

func TestCreateValidationError(t *testing.T) {
	handler := testServer(t)
	rec := do(t, handler, http.MethodPost, "/api/transactions",
		strings.NewReader(`{"merchant":"","date":"2026-12-10","items":[],"total":0,"category":"bahan-baku"}`),
		"application/json")
	if rec.Code != http.StatusBadRequest {
		t.Errorf("POST invalid = %d, mau 400; body %s", rec.Code, rec.Body)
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

func TestExtractSampleMode(t *testing.T) {
	handler := testServer(t)
	// PNG 1x1 transparan.
	png := []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}
	body, contentType := uploadRequest(t, "struk.png", "image/png", png)
	rec := do(t, handler, http.MethodPost, "/api/extract", body, contentType)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST extract = %d; body %s", rec.Code, rec.Body)
	}
	var result struct {
		Mode       string `json:"mode"`
		Extraction struct {
			Merchant string `json:"merchant"`
			Total    int64  `json:"total"`
		} `json:"extraction"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Mode != "contoh" || result.Extraction.Total <= 0 || result.Extraction.Merchant == "" {
		t.Errorf("hasil ekstraksi contoh tidak masuk akal: %+v", result)
	}
}

func TestExtractRejectsBadTypeAndOversize(t *testing.T) {
	handler := testServer(t)

	body, contentType := uploadRequest(t, "dokumen.pdf", "application/pdf", []byte("%PDF"))
	rec := do(t, handler, http.MethodPost, "/api/extract", body, contentType)
	if rec.Code != http.StatusUnsupportedMediaType {
		t.Errorf("tipe PDF = %d, mau 415", rec.Code)
	}

	big := make([]byte, extractor.MaxFileBytes+1)
	body, contentType = uploadRequest(t, "besar.png", "image/png", big)
	rec = do(t, handler, http.MethodPost, "/api/extract", body, contentType)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("file besar = %d, mau 413; body %s", rec.Code, rec.Body)
	}
}

func TestCSVExport(t *testing.T) {
	handler := testServer(t)
	do(t, handler, http.MethodPost, "/api/transactions", strings.NewReader(validPayload), "application/json")
	rec := do(t, handler, http.MethodGet, "/api/transactions?format=csv", nil, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("CSV = %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "tanggal,merchant,kategori") ||
		!strings.Contains(rec.Body.String(), "Toko Uji") {
		t.Errorf("isi CSV tidak sesuai: %s", rec.Body)
	}
}
