// Package service berisi logika aplikasi di antara handler HTTP
// dan repository/extractor: validasi, statistik, dan seed data.
package service

import (
	"context"
	"crypto/rand"
	"fmt"
	"sort"
	"time"

	"github.com/Seixx43/struk-umkm/backend/internal/domain"
	"github.com/Seixx43/struk-umkm/backend/internal/extractor"
	"github.com/Seixx43/struk-umkm/backend/internal/repository"
)

type Service struct {
	repo      repository.Repository
	extractor extractor.Extractor
}

func New(repo repository.Repository, ext extractor.Extractor) *Service {
	return &Service{repo: repo, extractor: ext}
}

func (s *Service) Mode() extractor.Mode { return s.extractor.Mode() }

type ExtractResult struct {
	Mode       extractor.Mode    `json:"mode"`
	Extraction domain.Extraction `json:"extraction"`
	Warnings   []string          `json:"warnings"`
}

func (s *Service) Extract(ctx context.Context, file extractor.File) (ExtractResult, error) {
	extraction, err := s.extractor.Extract(ctx, file)
	if err != nil {
		return ExtractResult{}, err
	}
	return ExtractResult{
		Mode:       s.extractor.Mode(),
		Extraction: extraction,
		Warnings:   extraction.Warnings(time.Now()),
	}, nil
}

func (s *Service) List(ctx context.Context, filter repository.Filter) ([]domain.Transaction, error) {
	return s.repo.List(ctx, filter)
}

func (s *Service) Get(ctx context.Context, id string) (domain.Transaction, error) {
	return s.repo.Get(ctx, id)
}

func (s *Service) Delete(ctx context.Context, id string) error {
	return s.repo.Delete(ctx, id)
}

// Create memvalidasi ekstraksi yang sudah dikonfirmasi user lalu menyimpannya.
func (s *Service) Create(ctx context.Context, extraction domain.Extraction, source string) (domain.Transaction, error) {
	if err := extraction.Validate(); err != nil {
		return domain.Transaction{}, err
	}
	if source != "ai" && source != "contoh" && source != "manual" {
		source = "manual"
	}
	tx := domain.Transaction{
		ID:         newUUID(),
		Extraction: extraction,
		Source:     source,
		CreatedAt:  time.Now(),
	}
	return s.repo.Create(ctx, tx)
}

type CategoryTotal struct {
	Category domain.Category `json:"category"`
	Total    domain.Rupiah   `json:"total"`
	Count    int             `json:"count"`
}

type Stats struct {
	Month      string          `json:"month"`
	Total      domain.Rupiah   `json:"total"`
	Count      int             `json:"count"`
	ByCategory []CategoryTotal `json:"byCategory"`
}

func (s *Service) Stats(ctx context.Context, month string) (Stats, error) {
	if month == "" {
		month = time.Now().Format("2006-01")
	}
	txs, err := s.repo.List(ctx, repository.Filter{Month: month})
	if err != nil {
		return Stats{}, err
	}
	stats := Stats{Month: month, Count: len(txs), ByCategory: []CategoryTotal{}}
	byCategory := map[domain.Category]*CategoryTotal{}
	for _, tx := range txs {
		stats.Total += tx.Total
		entry, ok := byCategory[tx.Category]
		if !ok {
			entry = &CategoryTotal{Category: tx.Category}
			byCategory[tx.Category] = entry
		}
		entry.Total += tx.Total
		entry.Count++
	}
	for _, entry := range byCategory {
		stats.ByCategory = append(stats.ByCategory, *entry)
	}
	sort.Slice(stats.ByCategory, func(i, j int) bool {
		return stats.ByCategory[i].Total > stats.ByCategory[j].Total
	})
	return stats, nil
}

// SeedIfEmpty mengisi transaksi contoh realistis saat tabel masih kosong,
// supaya dashboard langsung hidup saat pertama dibuka.
func (s *Service) SeedIfEmpty(ctx context.Context) error {
	count, err := s.repo.Count(ctx)
	if err != nil || count > 0 {
		return err
	}
	for _, extraction := range seedExtractions() {
		if _, err := s.Create(ctx, extraction, "contoh"); err != nil {
			return fmt.Errorf("seed transaksi: %w", err)
		}
	}
	return nil
}

func newUUID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}
