// Package extractor mendefinisikan kontrak provider ekstraksi struk.
// Implementasi bisa diganti (Gemini, OCR lokal, vendor lain) tanpa
// menyentuh handler atau service.
package extractor

import (
	"context"
	"os"

	"github.com/Seixx43/struk-umkm/backend/internal/domain"
)

type Mode string

const (
	ModeAI     Mode = "ai"
	ModeContoh Mode = "contoh"
)

type File struct {
	Bytes    []byte
	MIMEType string
	Name     string
}

type Extractor interface {
	Mode() Mode
	Extract(ctx context.Context, file File) (domain.Extraction, error)
}

const MaxFileBytes = 5 << 20 // 5MB

var AllowedMIMETypes = map[string]bool{
	"image/jpeg": true,
	"image/png":  true,
	"image/webp": true,
}

// FromEnv memilih provider dari environment: ada GEMINI_API_KEY ->
// ekstraksi AI asli; tidak ada -> mode contoh tanpa biaya.
func FromEnv() Extractor {
	if key := os.Getenv("GEMINI_API_KEY"); key != "" {
		model := os.Getenv("GEMINI_MODEL")
		if model == "" {
			model = "gemini-2.5-flash"
		}
		return NewGemini(key, model)
	}
	return NewSample()
}
