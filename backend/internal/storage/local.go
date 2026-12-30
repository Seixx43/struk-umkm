package storage

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Local menyimpan objek sebagai berkas di bawah satu direktori root.
// Content-Type disimpan di berkas sidecar "<kunci>.contenttype"
// supaya Get mengembalikan tipe persis seperti saat Put.
type Local struct {
	dir string
}

func NewLocal(dir string) (*Local, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("membuat direktori penyimpanan struk: %w", err)
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	return &Local{dir: abs}, nil
}

func (l *Local) Kind() string { return "lokal" }

// resolve mengubah kunci menjadi path absolut di dalam root,
// menolak apa pun yang keluar dari root (lapis kedua setelah
// ValidateKey, berjaga-jaga terhadap symlink dsb).
func (l *Local) resolve(key string) (string, error) {
	if err := ValidateKey(key); err != nil {
		return "", err
	}
	full := filepath.Join(l.dir, filepath.FromSlash(key))
	rel, err := filepath.Rel(l.dir, full)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("kunci penyimpanan tidak valid: %q", key)
	}
	return full, nil
}

func (l *Local) Put(_ context.Context, key, contentType string, data []byte) error {
	full, err := l.resolve(key)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return err
	}
	// Tulis ke berkas sementara lalu rename: pembaca tidak pernah
	// melihat objek setengah tertulis.
	tmp, err := os.CreateTemp(filepath.Dir(full), ".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, full); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if contentType != "" {
		_ = os.WriteFile(full+".contenttype", []byte(contentType), 0o600)
	}
	return nil
}

func (l *Local) Get(_ context.Context, key string) ([]byte, string, error) {
	full, err := l.resolve(key)
	if err != nil {
		return nil, "", err
	}
	data, err := os.ReadFile(full)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, "", ErrNotFound
	}
	if err != nil {
		return nil, "", err
	}
	contentType := ""
	if raw, err := os.ReadFile(full + ".contenttype"); err == nil {
		contentType = strings.TrimSpace(string(raw))
	}
	if contentType == "" {
		contentType = contentTypeFromKey(key)
	}
	return data, contentType, nil
}

func (l *Local) Delete(_ context.Context, key string) error {
	full, err := l.resolve(key)
	if err != nil {
		return err
	}
	if err := os.Remove(full); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	_ = os.Remove(full + ".contenttype")
	return nil
}

func contentTypeFromKey(key string) string {
	switch strings.ToLower(filepath.Ext(key)) {
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".png":
		return "image/png"
	case ".webp":
		return "image/webp"
	default:
		return "application/octet-stream"
	}
}
