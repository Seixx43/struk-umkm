package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/Seixx43/struk-umkm/backend/internal/domain"
	"github.com/Seixx43/struk-umkm/backend/internal/extractor"
	"github.com/Seixx43/struk-umkm/backend/internal/repository"
	"github.com/Seixx43/struk-umkm/backend/internal/storage"
)

// MaxJobAttempts: satu job ekstraksi diproses maksimal 3 kali total
// (percobaan awal + retry), attempts naik setiap kali diproses.
const MaxJobAttempts = 3

// CreateExtractionJob menyimpan gambar asli ke storage dan membuat
// job queued. Ekstraksi sesungguhnya dikerjakan worker di latar.
func (s *Service) CreateExtractionJob(ctx context.Context, actor Actor, file extractor.File) (domain.ExtractionJob, error) {
	jobID := newUUID()
	key := "extractions/" + actor.WorkspaceID + "/" + jobID + extensionFor(file.MIMEType)
	if err := s.storage.Put(ctx, key, file.MIMEType, file.Bytes); err != nil {
		return domain.ExtractionJob{}, fmt.Errorf("menyimpan gambar struk: %w", err)
	}
	now := s.now()
	job, err := s.repo.CreateJob(ctx, domain.ExtractionJob{
		ID:           jobID,
		WorkspaceID:  actor.WorkspaceID,
		CreatedBy:    actor.User.ID,
		Status:       domain.JobQueued,
		StorageKey:   key,
		ContentType:  file.MIMEType,
		SizeBytes:    int64(len(file.Bytes)),
		OriginalName: file.Name,
		CreatedAt:    now,
		UpdatedAt:    now,
	})
	if err != nil {
		_ = s.storage.Delete(ctx, key)
		return domain.ExtractionJob{}, err
	}
	s.audit(ctx, actor.WorkspaceID, actor.User.ID, "extraction.create", "extraction_job",
		job.ID, file.Name)
	return job, nil
}

// GetExtractionJob ter-scope workspace: job workspace lain 404.
func (s *Service) GetExtractionJob(ctx context.Context, actor Actor, id string) (domain.ExtractionJob, error) {
	if !isUUID(id) {
		return domain.ExtractionJob{}, repository.ErrNotFound
	}
	return s.repo.GetJob(ctx, actor.WorkspaceID, id)
}

// RetryExtractionJob mengantrekan ulang job yang failed. Boleh oleh
// pembuat job atau owner/admin; maksimal MaxJobAttempts percobaan.
func (s *Service) RetryExtractionJob(ctx context.Context, actor Actor, id string) (domain.ExtractionJob, error) {
	job, err := s.GetExtractionJob(ctx, actor, id)
	if err != nil {
		return domain.ExtractionJob{}, err
	}
	if job.CreatedBy != actor.User.ID && !actor.Role.CanReview() {
		return domain.ExtractionJob{}, fmt.Errorf(
			"%w: hanya pembuat job atau owner/admin yang boleh mencoba lagi ekstraksi ini",
			ErrForbidden)
	}
	if job.Status != domain.JobFailed {
		return domain.ExtractionJob{}, fmt.Errorf(
			"%w: hanya ekstraksi yang gagal yang bisa dicoba lagi (status sekarang %s)",
			ErrConflict, job.Status)
	}
	if job.Attempts >= MaxJobAttempts {
		return domain.ExtractionJob{}, fmt.Errorf(
			"%w: ekstraksi ini sudah dicoba %d kali dan tetap gagal; unggah ulang foto struknya",
			ErrConflict, job.Attempts)
	}
	retried, err := s.repo.RetryJob(ctx, actor.WorkspaceID, id, MaxJobAttempts, s.now())
	if errors.Is(err, repository.ErrConflict) {
		return domain.ExtractionJob{}, fmt.Errorf(
			"%w: ekstraksi ini sudah tidak bisa dicoba lagi", ErrConflict)
	}
	if err != nil {
		return domain.ExtractionJob{}, err
	}
	s.audit(ctx, actor.WorkspaceID, actor.User.ID, "extraction.retry", "extraction_job",
		job.ID, fmt.Sprintf("percobaan ke-%d", job.Attempts+1))
	return retried, nil
}

// ProcessOneJob mengklaim dan memproses satu job queued tertua.
// Mengembalikan processed=false bila antrean kosong. Kegagalan
// ekstraksi dicatat ke job (status failed) dan bukan galat fungsi
// ini; error hanya untuk kegagalan infrastruktur (klaim/simpan).
// Diekspor supaya test bisa menggerakkan worker secara deterministik
// tanpa tidur/polling.
func (s *Service) ProcessOneJob(ctx context.Context) (bool, error) {
	job, found, err := s.repo.ClaimNextJob(ctx, s.now())
	if err != nil || !found {
		return found, err
	}

	fail := func(message string) (bool, error) {
		if err := s.repo.FailJob(ctx, job.ID, message, s.now()); err != nil {
			return true, fmt.Errorf("mencatat kegagalan job %s: %w", job.ID, err)
		}
		return true, nil
	}

	data, _, err := s.storage.Get(ctx, job.StorageKey)
	if errors.Is(err, storage.ErrNotFound) {
		return fail("Gambar struk tidak ditemukan di penyimpanan; unggah ulang foto struknya.")
	}
	if err != nil {
		return fail("Gagal membaca gambar struk dari penyimpanan; coba lagi nanti.")
	}

	extraction, err := s.extractor.Extract(ctx, extractor.File{
		Bytes: data, MIMEType: job.ContentType, Name: job.OriginalName,
	})
	if err != nil {
		return fail(err.Error())
	}

	result, err := json.Marshal(ExtractResult{
		Mode:       s.extractor.Mode(),
		Extraction: extraction,
		Warnings:   extraction.Warnings(s.now()),
	})
	if err != nil {
		return fail("Hasil ekstraksi tidak bisa disimpan; coba lagi nanti.")
	}
	if err := s.repo.CompleteJob(ctx, job.ID, result, s.now()); err != nil {
		return true, fmt.Errorf("menyimpan hasil job %s: %w", job.ID, err)
	}
	return true, nil
}

// RunWorker memproses antrean sampai ctx dibatalkan: menguras semua
// job queued, lalu menunggu pollInterval sebelum memeriksa lagi.
// Berhenti bersih saat ctx selesai (graceful shutdown server).
func (s *Service) RunWorker(ctx context.Context, pollInterval time.Duration) {
	if pollInterval <= 0 {
		pollInterval = 500 * time.Millisecond
	}
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()
	for {
		for {
			processed, err := s.ProcessOneJob(ctx)
			if err != nil {
				if ctx.Err() != nil {
					return
				}
				s.log().Error("worker ekstraksi", "error", err)
				break
			}
			if !processed {
				break
			}
			if ctx.Err() != nil {
				return
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
