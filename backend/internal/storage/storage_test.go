package storage

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func TestLocalRoundtripAndTraversal(t *testing.T) {
	ctx := context.Background()
	local, err := NewLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	key := "extractions/ws-1/job-1.png"
	data := []byte{0x89, 0x50, 0x4E, 0x47}
	if err := local.Put(ctx, key, "image/png", data); err != nil {
		t.Fatal(err)
	}
	got, contentType, err := local.Get(ctx, key)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(data) || contentType != "image/png" {
		t.Errorf("roundtrip = %v %q", got, contentType)
	}
	if err := local.Delete(ctx, key); err != nil {
		t.Fatal(err)
	}
	if _, _, err := local.Get(ctx, key); !errors.Is(err, ErrNotFound) {
		t.Errorf("get setelah hapus = %v, mau ErrNotFound", err)
	}
	// Delete idempoten.
	if err := local.Delete(ctx, key); err != nil {
		t.Errorf("delete ulang harus nil: %v", err)
	}

	for _, bad := range []string{
		"", "/absolut.png", "../keluar.png", "a/../../keluar.png",
		"a//b.png", "a/./b.png", `a\b.png`, "..",
	} {
		if err := local.Put(ctx, bad, "image/png", data); err == nil {
			t.Errorf("Put kunci traversal %q harus ditolak", bad)
		}
		if _, _, err := local.Get(ctx, bad); err == nil {
			t.Errorf("Get kunci traversal %q harus ditolak", bad)
		}
		if err := local.Delete(ctx, bad); err == nil {
			t.Errorf("Delete kunci traversal %q harus ditolak", bad)
		}
	}
}

// fakeS3 adalah server S3-kompatibel palsu yang mencatat request dan
// menyimpan objek di memori.
type fakeS3 struct {
	mu      sync.Mutex
	objects map[string][]byte
	types   map[string]string
	log     []string
	auth    []string
}

func (f *fakeS3) handler(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.log = append(f.log, r.Method+" "+r.URL.Path)
	f.auth = append(f.auth, r.Header.Get("Authorization"))
	switch r.Method {
	case http.MethodPut:
		body, _ := io.ReadAll(r.Body)
		f.objects[r.URL.Path] = body
		f.types[r.URL.Path] = r.Header.Get("Content-Type")
		w.WriteHeader(http.StatusOK)
	case http.MethodGet:
		body, ok := f.objects[r.URL.Path]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", f.types[r.URL.Path])
		_, _ = w.Write(body)
	case http.MethodDelete:
		delete(f.objects, r.URL.Path)
		w.WriteHeader(http.StatusNoContent)
	}
}

func TestS3AgainstFakeServer(t *testing.T) {
	ctx := context.Background()
	fake := &fakeS3{objects: map[string][]byte{}, types: map[string]string{}}
	server := httptest.NewServer(http.HandlerFunc(fake.handler))
	defer server.Close()

	s3 := NewS3(S3Config{
		Endpoint:  server.URL,
		Bucket:    "strukku",
		AccessKey: "AKIAUJI",
		SecretKey: "rahasia-uji",
		Region:    "auto",
	})
	key := "receipts/ws-1/tx-1.jpg"
	data := []byte{0xff, 0xd8, 0xff}
	if err := s3.Put(ctx, key, "image/jpeg", data); err != nil {
		t.Fatal(err)
	}
	got, contentType, err := s3.Get(ctx, key)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(data) || contentType != "image/jpeg" {
		t.Errorf("roundtrip S3 = %v %q", got, contentType)
	}
	if err := s3.Delete(ctx, key); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s3.Get(ctx, key); !errors.Is(err, ErrNotFound) {
		t.Errorf("get setelah hapus = %v, mau ErrNotFound", err)
	}
	if err := s3.Put(ctx, "../keluar.jpg", "image/jpeg", data); err == nil {
		t.Error("Put kunci traversal harus ditolak sebelum request")
	}

	wantLog := []string{
		"PUT /strukku/receipts/ws-1/tx-1.jpg",
		"GET /strukku/receipts/ws-1/tx-1.jpg",
		"DELETE /strukku/receipts/ws-1/tx-1.jpg",
		"GET /strukku/receipts/ws-1/tx-1.jpg",
	}
	if len(fake.log) != len(wantLog) {
		t.Fatalf("log request = %v, mau %v", fake.log, wantLog)
	}
	for i, want := range wantLog {
		if fake.log[i] != want {
			t.Errorf("request %d = %q, mau %q", i, fake.log[i], want)
		}
		auth := fake.auth[i]
		for _, fragment := range []string{
			"AWS4-HMAC-SHA256 Credential=AKIAUJI/",
			"/auto/s3/aws4_request",
			"SignedHeaders=",
			"host",
			"x-amz-content-sha256",
			"x-amz-date",
			"Signature=",
		} {
			if !strings.Contains(auth, fragment) {
				t.Errorf("Authorization request %d tidak berisi %q: %s", i, fragment, auth)
			}
		}
	}
	// PUT menandatangani content-type juga.
	if !strings.Contains(fake.auth[0], "content-type") {
		t.Errorf("SignedHeaders PUT harus berisi content-type: %s", fake.auth[0])
	}
}

func TestFromEnvSelectsLocalByDefault(t *testing.T) {
	t.Setenv("S3_BUCKET", "")
	t.Setenv("S3_ACCESS_KEY", "")
	t.Setenv("S3_SECRET_KEY", "")
	t.Setenv("RECEIPT_STORAGE_DIR", t.TempDir())
	store, err := FromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if store.Kind() != "lokal" {
		t.Errorf("Kind = %q, mau lokal", store.Kind())
	}

	t.Setenv("S3_BUCKET", "strukku")
	t.Setenv("S3_ACCESS_KEY", "AKIAUJI")
	t.Setenv("S3_SECRET_KEY", "rahasia")
	t.Setenv("S3_ENDPOINT", "https://contoh.r2.cloudflarestorage.com")
	store, err = FromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if store.Kind() != "s3" {
		t.Errorf("Kind = %q, mau s3", store.Kind())
	}
}
