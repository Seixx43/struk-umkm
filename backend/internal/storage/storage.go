// Package storage adalah abstraksi penyimpanan objek gambar struk.
// Driver lokal menulis ke direktori di disk (default pengembangan dan
// deploy satu instance); driver S3-kompatibel berbicara HTTP + AWS
// SigV4 murni stdlib, cocok untuk Cloudflare R2 / MinIO / AWS S3.
//
// Kunci objek selalu relatif bergaya path, contoh
// "extractions/<workspaceID>/<jobID>.png". Kunci yang mencoba keluar
// dari root penyimpanan (path traversal) ditolak semua driver.
package storage

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"strings"
)

var ErrNotFound = errors.New("objek tidak ditemukan di penyimpanan")

type Storage interface {
	Put(ctx context.Context, key, contentType string, data []byte) error
	Get(ctx context.Context, key string) (data []byte, contentType string, err error)
	// Delete idempoten: menghapus kunci yang tidak ada bukan galat.
	Delete(ctx context.Context, key string) error
	// Kind: "lokal" atau "s3", untuk log startup.
	Kind() string
}

// ValidateKey menolak kunci kosong, absolut, atau mengandung segmen
// ".." / "." / backslash, supaya kunci tidak pernah bisa menunjuk
// keluar dari root penyimpanan.
func ValidateKey(key string) error {
	if key == "" || strings.HasPrefix(key, "/") || strings.Contains(key, "\\") {
		return fmt.Errorf("kunci penyimpanan tidak valid: %q", key)
	}
	if path.Clean(key) != key {
		return fmt.Errorf("kunci penyimpanan tidak valid: %q", key)
	}
	for _, segment := range strings.Split(key, "/") {
		if segment == "" || segment == "." || segment == ".." {
			return fmt.Errorf("kunci penyimpanan tidak valid: %q", key)
		}
	}
	return nil
}

// FromEnv memilih driver dari environment: S3 dipakai bila
// S3_BUCKET + S3_ACCESS_KEY + S3_SECRET_KEY terisi; selain itu lokal
// di RECEIPT_STORAGE_DIR (default ./data/receipts).
func FromEnv() (Storage, error) {
	bucket := os.Getenv("S3_BUCKET")
	accessKey := os.Getenv("S3_ACCESS_KEY")
	secretKey := os.Getenv("S3_SECRET_KEY")
	if bucket != "" && accessKey != "" && secretKey != "" {
		region := os.Getenv("S3_REGION")
		if region == "" {
			region = "us-east-1"
		}
		endpoint := os.Getenv("S3_ENDPOINT")
		if endpoint == "" {
			endpoint = "https://s3." + region + ".amazonaws.com"
		}
		return NewS3(S3Config{
			Endpoint:  endpoint,
			Bucket:    bucket,
			AccessKey: accessKey,
			SecretKey: secretKey,
			Region:    region,
		}), nil
	}
	dir := os.Getenv("RECEIPT_STORAGE_DIR")
	if dir == "" {
		dir = "./data/receipts"
	}
	return NewLocal(dir)
}
