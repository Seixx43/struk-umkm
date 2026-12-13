package extractor

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/Seixx43/struk-umkm/backend/internal/domain"
)

const geminiPrompt = `Kamu adalah mesin ekstraksi struk belanja Indonesia. Baca foto struk/invoice ini dan kembalikan HANYA JSON valid (tanpa markdown, tanpa penjelasan) dengan struktur persis:
{
  "merchant": string,
  "date": "YYYY-MM-DD",
  "items": [{"name": string, "qty": integer, "unitPrice": integer}],
  "subtotal": integer,
  "tax": integer,
  "discount": integer,
  "total": integer,
  "paymentMethod": string,
  "category": salah satu dari ["bahan-baku","kemasan","transport","listrik-air","sewa","gaji","pemasaran","peralatan","operasional","lainnya"]
}
Aturan:
- Semua nominal integer rupiah tanpa titik/koma/desimal (contoh: 125000).
- qty bilangan bulat; bila struk memakai satuan berat, bulatkan qty ke atas dan sesuaikan unitPrice agar qty*unitPrice mendekati subtotal item.
- Bila pajak/diskon tidak ada, isi 0. Bila metode pembayaran tidak terbaca, isi "Tunai".
- category adalah kategori pengeluaran UMKM yang paling masuk akal untuk struk ini.
- Bila tanggal tidak terbaca, gunakan tanggal hari ini.`

// Gemini mengekstraksi struk memakai Gemini vision (free tier).
// Output model tidak pernah dipercaya begitu saja: JSON di-parse lalu
// divalidasi ketat oleh domain sebelum dipakai.
type Gemini struct {
	apiKey string
	model  string
	client *http.Client
}

func NewGemini(apiKey, model string) Gemini {
	return Gemini{apiKey: apiKey, model: model, client: &http.Client{Timeout: 60 * time.Second}}
}

func (Gemini) Mode() Mode { return ModeAI }

type geminiRequest struct {
	Contents []struct {
		Parts []map[string]any `json:"parts"`
	} `json:"contents"`
	GenerationConfig map[string]any `json:"generationConfig"`
}

type geminiResponse struct {
	Candidates []struct {
		Content struct {
			Parts []struct {
				Text string `json:"text"`
			} `json:"parts"`
		} `json:"content"`
	} `json:"candidates"`
}

func (g Gemini) Extract(ctx context.Context, file File) (domain.Extraction, error) {
	var reqBody geminiRequest
	reqBody.Contents = append(reqBody.Contents, struct {
		Parts []map[string]any `json:"parts"`
	}{Parts: []map[string]any{
		{"text": geminiPrompt},
		{"inline_data": map[string]string{
			"mime_type": file.MIMEType,
			"data":      base64.StdEncoding.EncodeToString(file.Bytes),
		}},
	}})
	reqBody.GenerationConfig = map[string]any{
		"responseMimeType": "application/json",
		"temperature":      0,
	}

	payload, err := json.Marshal(reqBody)
	if err != nil {
		return domain.Extraction{}, err
	}
	url := fmt.Sprintf("https://generativelanguage.googleapis.com/v1beta/models/%s:generateContent", g.model)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return domain.Extraction{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", g.apiKey)

	resp, err := g.client.Do(req)
	if err != nil {
		return domain.Extraction{}, fmt.Errorf("tidak dapat menghubungi layanan AI: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return domain.Extraction{}, err
	}
	if resp.StatusCode != http.StatusOK {
		return domain.Extraction{}, fmt.Errorf(
			"layanan AI menolak permintaan (status %d); periksa GEMINI_API_KEY dan kuota free tier", resp.StatusCode)
	}

	var parsed geminiResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return domain.Extraction{}, fmt.Errorf("respons AI tidak terbaca: %w", err)
	}
	if len(parsed.Candidates) == 0 || len(parsed.Candidates[0].Content.Parts) == 0 {
		return domain.Extraction{}, fmt.Errorf("layanan AI tidak mengembalikan hasil ekstraksi")
	}
	text := ""
	for _, part := range parsed.Candidates[0].Content.Parts {
		text += part.Text
	}

	var extraction domain.Extraction
	decoder := json.NewDecoder(bytes.NewReader([]byte(text)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&extraction); err != nil {
		return domain.Extraction{}, fmt.Errorf("hasil ekstraksi AI bukan JSON yang valid: %w", err)
	}
	if err := extraction.Validate(); err != nil {
		return domain.Extraction{}, fmt.Errorf("hasil ekstraksi AI tidak lolos validasi: %w", err)
	}
	return extraction, nil
}
