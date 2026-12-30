package storage

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

// S3Config mengatur driver S3-kompatibel (AWS S3, Cloudflare R2,
// MinIO, dsb) dengan URL path-style: <endpoint>/<bucket>/<kunci>.
type S3Config struct {
	Endpoint  string // contoh https://<account>.r2.cloudflarestorage.com
	Bucket    string
	AccessKey string
	SecretKey string
	Region    string // R2 memakai "auto"
	// HTTPClient opsional; default http.DefaultClient dengan timeout.
	HTTPClient *http.Client
	// Now opsional untuk pengujian tanda tangan; default time.Now.
	Now func() time.Time
}

type S3 struct {
	config S3Config
	client *http.Client
}

func NewS3(config S3Config) *S3 {
	client := config.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	if config.Region == "" {
		config.Region = "us-east-1"
	}
	config.Endpoint = strings.TrimRight(config.Endpoint, "/")
	return &S3{config: config, client: client}
}

func (s *S3) Kind() string { return "s3" }

func (s *S3) now() time.Time {
	if s.config.Now != nil {
		return s.config.Now()
	}
	return time.Now()
}

func (s *S3) objectURL(key string) string {
	segments := strings.Split(key, "/")
	for i, segment := range segments {
		segments[i] = url.PathEscape(segment)
	}
	return s.config.Endpoint + "/" + url.PathEscape(s.config.Bucket) +
		"/" + strings.Join(segments, "/")
}

func (s *S3) Put(ctx context.Context, key, contentType string, data []byte) error {
	if err := ValidateKey(key); err != nil {
		return err
	}
	resp, err := s.do(ctx, http.MethodPut, key, contentType, data)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	defer func() { _, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20)) }()
	return checkStatus(resp, http.MethodPut, key)
}

func (s *S3) Get(ctx context.Context, key string) ([]byte, string, error) {
	if err := ValidateKey(key); err != nil {
		return nil, "", err
	}
	resp, err := s.do(ctx, http.MethodGet, key, "", nil)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, "", ErrNotFound
	}
	if err := checkStatus(resp, http.MethodGet, key); err != nil {
		return nil, "", err
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return nil, "", err
	}
	contentType := resp.Header.Get("Content-Type")
	if contentType == "" {
		contentType = contentTypeFromKey(key)
	}
	return data, contentType, nil
}

func (s *S3) Delete(ctx context.Context, key string) error {
	if err := ValidateKey(key); err != nil {
		return err
	}
	resp, err := s.do(ctx, http.MethodDelete, key, "", nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	defer func() { _, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20)) }()
	if resp.StatusCode == http.StatusNotFound {
		return nil // idempoten
	}
	return checkStatus(resp, http.MethodDelete, key)
}

// checkStatus memeriksa status tanpa menyentuh body sukses
// (Get masih harus membacanya); body galat dibaca untuk pesan.
func checkStatus(resp *http.Response, method, key string) error {
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	return fmt.Errorf("penyimpanan S3 %s %s gagal: status %d: %s",
		method, key, resp.StatusCode, strings.TrimSpace(string(body)))
}

// do membangun request bertanda tangan AWS Signature Version 4
// (stdlib saja, tanpa SDK). Header yang ditandatangani: host,
// x-amz-content-sha256, x-amz-date, dan content-type bila ada.
func (s *S3) do(ctx context.Context, method, key, contentType string, data []byte) (*http.Response, error) {
	var body io.Reader
	if data != nil {
		body = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, s.objectURL(key), body)
	if err != nil {
		return nil, err
	}
	if data != nil {
		req.ContentLength = int64(len(data))
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}

	now := s.now().UTC()
	amzDate := now.Format("20060102T150405Z")
	dateStamp := now.Format("20060102")
	payloadHash := sha256Hex(data)
	req.Header.Set("X-Amz-Date", amzDate)
	req.Header.Set("X-Amz-Content-Sha256", payloadHash)

	signed := map[string]string{
		"host":                 req.URL.Host,
		"x-amz-content-sha256": payloadHash,
		"x-amz-date":           amzDate,
	}
	if contentType != "" {
		signed["content-type"] = contentType
	}
	names := make([]string, 0, len(signed))
	for name := range signed {
		names = append(names, name)
	}
	sort.Strings(names)
	var canonicalHeaders strings.Builder
	for _, name := range names {
		canonicalHeaders.WriteString(name + ":" + strings.TrimSpace(signed[name]) + "\n")
	}
	signedHeaders := strings.Join(names, ";")

	canonicalRequest := strings.Join([]string{
		method,
		req.URL.EscapedPath(),
		"", // query string kosong
		canonicalHeaders.String(),
		signedHeaders,
		payloadHash,
	}, "\n")

	scope := dateStamp + "/" + s.config.Region + "/s3/aws4_request"
	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		scope,
		sha256Hex([]byte(canonicalRequest)),
	}, "\n")

	signingKey := hmacSHA256([]byte("AWS4"+s.config.SecretKey), dateStamp)
	signingKey = hmacSHA256(signingKey, s.config.Region)
	signingKey = hmacSHA256(signingKey, "s3")
	signingKey = hmacSHA256(signingKey, "aws4_request")
	signature := hex.EncodeToString(hmacSHA256(signingKey, stringToSign))

	req.Header.Set("Authorization", fmt.Sprintf(
		"AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s",
		s.config.AccessKey, scope, signedHeaders, signature))
	return s.client.Do(req)
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func hmacSHA256(key []byte, data string) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(data))
	return mac.Sum(nil)
}
