// Package service berisi logika aplikasi di antara handler HTTP
// dan repository/extractor: auth, RBAC, approval, budget, statistik.
package service

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"sort"
	"time"

	"github.com/Seixx43/struk-umkm/backend/internal/domain"
	"github.com/Seixx43/struk-umkm/backend/internal/extractor"
	"github.com/Seixx43/struk-umkm/backend/internal/repository"
	"github.com/Seixx43/struk-umkm/backend/internal/storage"
)

type Service struct {
	repo      repository.Repository
	extractor extractor.Extractor
	storage   storage.Storage
	// Now adalah jam yang bisa disuntik untuk pengujian (mis. expiry
	// undangan). Nil berarti time.Now.
	Now func() time.Time
	// Logger opsional untuk kegagalan best-effort (hapus objek struk,
	// worker). Nil berarti slog.Default().
	Logger *slog.Logger
}

// New membuat service dengan penyimpanan struk lokal di direktori
// sementara, supaya test dan pemakaian sederhana tidak mengotori
// repo. Produksi memakai NewWithStorage dengan storage dari env.
func New(repo repository.Repository, ext extractor.Extractor) *Service {
	dir, err := os.MkdirTemp("", "strukku-receipts-*")
	if err != nil {
		dir = "./data/receipts"
	}
	local, err := storage.NewLocal(dir)
	if err != nil {
		// Direktori sementara hampir tidak pernah gagal dibuat;
		// bila gagal, Put akan melaporkan galatnya saat dipakai.
		local, _ = storage.NewLocal(os.TempDir())
	}
	return NewWithStorage(repo, ext, local)
}

func NewWithStorage(repo repository.Repository, ext extractor.Extractor, store storage.Storage) *Service {
	return &Service{repo: repo, extractor: ext, storage: store}
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Service) log() *slog.Logger {
	if s.Logger != nil {
		return s.Logger
	}
	return slog.Default()
}

// StorageKind untuk log startup ("lokal" / "s3").
func (s *Service) StorageKind() string { return s.storage.Kind() }

// isUUID memeriksa format UUID kanonis. ID dari klien yang bukan
// UUID diperlakukan sebagai tidak ditemukan (404), bukan galat
// database 500 saat dibandingkan ke kolom UUID PostgreSQL.
func isUUID(id string) bool {
	if len(id) != 36 {
		return false
	}
	for i, c := range id {
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return false
			}
		default:
			if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F') {
				return false
			}
		}
	}
	return true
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
		Warnings:   extraction.Warnings(s.now()),
	}, nil
}

// --- Transaksi & approval ---
//
// Aturan status awal (didokumentasikan di README):
//   - staff membuat transaksi  -> pending, menunggu review owner/admin.
//   - owner/admin membuat      -> langsung approved (mereka reviewer-nya).
// Statistik dashboard dan ekspor CSV hanya menghitung approved.

func (s *Service) ListTransactions(ctx context.Context, actor Actor, filter repository.Filter) ([]domain.Transaction, error) {
	if filter.Status != "" && !domain.TxStatus(filter.Status).Valid() {
		return nil, fmt.Errorf("%w: status tidak dikenal", domain.ErrValidation)
	}
	return s.repo.ListTransactions(ctx, actor.WorkspaceID, filter)
}

func (s *Service) GetTransaction(ctx context.Context, actor Actor, id string) (domain.Transaction, error) {
	if !isUUID(id) {
		return domain.Transaction{}, repository.ErrNotFound
	}
	return s.repo.GetTransaction(ctx, actor.WorkspaceID, id)
}

func normalizeSource(source string) string {
	if source != "ai" && source != "contoh" && source != "manual" {
		return "manual"
	}
	return source
}

func (s *Service) CreateTransaction(ctx context.Context, actor Actor, extraction domain.Extraction, source string) (domain.Transaction, error) {
	return s.CreateTransactionFromJob(ctx, actor, extraction, source, "")
}

// CreateTransactionFromJob seperti CreateTransaction, plus opsional
// melekatkan gambar struk asli dari job ekstraksi yang sudah done.
//
// Keputusan desain: gambar DISALIN ke objek tersendiri per transaksi
// (receipts/<workspaceID>/<transactionID>.<ext>), bukan berbagi kunci
// job. Jadi job yang sama boleh dipakai dua transaksi, dan menghapus
// satu transaksi tidak pernah merusak gambar transaksi lainnya.
func (s *Service) CreateTransactionFromJob(ctx context.Context, actor Actor, extraction domain.Extraction, source, extractionJobID string) (domain.Transaction, error) {
	if err := extraction.Validate(); err != nil {
		return domain.Transaction{}, err
	}
	now := s.now()
	tx := domain.Transaction{
		ID:          newUUID(),
		Extraction:  extraction,
		Source:      normalizeSource(source),
		WorkspaceID: actor.WorkspaceID,
		CreatedBy:   actor.User.ID,
		CreatedAt:   now,
	}
	if actor.Role.CanReview() {
		tx.Status = domain.StatusApproved
		tx.ReviewedBy = actor.User.ID
		tx.ReviewedAt = &now
	} else {
		tx.Status = domain.StatusPending
	}

	if extractionJobID != "" {
		if !isUUID(extractionJobID) {
			return domain.Transaction{}, repository.ErrNotFound
		}
		// Job workspace lain terlihat persis seperti tidak ada (404).
		job, err := s.repo.GetJob(ctx, actor.WorkspaceID, extractionJobID)
		if err != nil {
			return domain.Transaction{}, err
		}
		if job.Status != domain.JobDone {
			return domain.Transaction{}, fmt.Errorf(
				"%w: ekstraksi struk belum selesai (status %s), tunggu sampai selesai sebelum menyimpan transaksi",
				ErrConflict, job.Status)
		}
		data, _, err := s.storage.Get(ctx, job.StorageKey)
		if err != nil {
			return domain.Transaction{}, fmt.Errorf("membaca gambar struk dari penyimpanan: %w", err)
		}
		key := receiptKey(actor.WorkspaceID, tx.ID, job.ContentType)
		if err := s.storage.Put(ctx, key, job.ContentType, data); err != nil {
			return domain.Transaction{}, fmt.Errorf("menyimpan gambar struk: %w", err)
		}
		tx.ReceiptKey = key
		tx.ReceiptContentType = job.ContentType
		tx.ReceiptSize = int64(len(data))
		tx.ExtractionJobID = job.ID
	}

	created, err := s.repo.CreateTransaction(ctx, tx)
	if err != nil {
		if tx.ReceiptKey != "" {
			// Jangan tinggalkan objek yatim bila simpan DB gagal.
			_ = s.storage.Delete(ctx, tx.ReceiptKey)
		}
		return domain.Transaction{}, err
	}
	s.audit(ctx, actor.WorkspaceID, actor.User.ID, "transaction.create", "transaction",
		created.ID, fmt.Sprintf("%s %d (%s)", created.Merchant, created.Total, created.Status))
	return created, nil
}

func receiptKey(workspaceID, transactionID, contentType string) string {
	return "receipts/" + workspaceID + "/" + transactionID + extensionFor(contentType)
}

func extensionFor(contentType string) string {
	switch contentType {
	case "image/jpeg":
		return ".jpg"
	case "image/png":
		return ".png"
	case "image/webp":
		return ".webp"
	default:
		return ".bin"
	}
}

// Receipt adalah gambar struk asli satu transaksi.
type Receipt struct {
	Data        []byte
	ContentType string
	Filename    string
}

// GetReceipt mengambil gambar struk transaksi, ter-scope workspace:
// transaksi workspace lain dan transaksi tanpa gambar sama-sama 404.
func (s *Service) GetReceipt(ctx context.Context, actor Actor, transactionID string) (Receipt, error) {
	tx, err := s.GetTransaction(ctx, actor, transactionID)
	if err != nil {
		return Receipt{}, err
	}
	if tx.ReceiptKey == "" {
		return Receipt{}, repository.ErrNotFound
	}
	data, storedType, err := s.storage.Get(ctx, tx.ReceiptKey)
	if errors.Is(err, storage.ErrNotFound) {
		return Receipt{}, repository.ErrNotFound
	}
	if err != nil {
		return Receipt{}, err
	}
	contentType := tx.ReceiptContentType
	if contentType == "" {
		contentType = storedType
	}
	return Receipt{
		Data:        data,
		ContentType: contentType,
		Filename:    "struk-" + tx.ID + extensionFor(contentType),
	}, nil
}

// UpdateTransaction: owner/admin boleh mengubah transaksi apa pun;
// staff hanya transaksi pending miliknya sendiri.
func (s *Service) UpdateTransaction(ctx context.Context, actor Actor, id string, extraction domain.Extraction, source string) (domain.Transaction, error) {
	existing, err := s.GetTransaction(ctx, actor, id)
	if err != nil {
		return domain.Transaction{}, err
	}
	if !actor.Role.CanReview() &&
		(existing.CreatedBy != actor.User.ID || existing.Status != domain.StatusPending) {
		return domain.Transaction{}, ErrForbidden
	}
	if err := extraction.Validate(); err != nil {
		return domain.Transaction{}, err
	}
	existing.Extraction = extraction
	existing.Source = normalizeSource(source)
	updated, err := s.repo.UpdateTransaction(ctx, existing)
	if err != nil {
		return domain.Transaction{}, err
	}
	s.audit(ctx, actor.WorkspaceID, actor.User.ID, "transaction.update", "transaction", id, updated.Merchant)
	return updated, nil
}

// ReviewTransaction menangani approve/reject; hanya owner/admin,
// hanya dari status pending.
func (s *Service) ReviewTransaction(ctx context.Context, actor Actor, id string, approve bool) (domain.Transaction, error) {
	if !actor.Role.CanReview() {
		return domain.Transaction{}, ErrForbidden
	}
	tx, err := s.GetTransaction(ctx, actor, id)
	if err != nil {
		return domain.Transaction{}, err
	}
	if tx.Status != domain.StatusPending {
		return domain.Transaction{}, fmt.Errorf("%w: transaksi sudah berstatus %s", ErrConflict, tx.Status)
	}
	now := time.Now()
	if approve {
		tx.Status = domain.StatusApproved
	} else {
		tx.Status = domain.StatusRejected
	}
	tx.ReviewedBy = actor.User.ID
	tx.ReviewedAt = &now
	updated, err := s.repo.UpdateTransaction(ctx, tx)
	if err != nil {
		return domain.Transaction{}, err
	}
	action := "transaction.reject"
	if approve {
		action = "transaction.approve"
	}
	s.audit(ctx, actor.WorkspaceID, actor.User.ID, action, "transaction", id, updated.Merchant)
	return updated, nil
}

// DeleteTransaction: owner/admin boleh menghapus apa pun; staff hanya
// transaksi pending miliknya sendiri.
func (s *Service) DeleteTransaction(ctx context.Context, actor Actor, id string) error {
	existing, err := s.GetTransaction(ctx, actor, id)
	if err != nil {
		return err
	}
	if !actor.Role.CanReview() &&
		(existing.CreatedBy != actor.User.ID || existing.Status != domain.StatusPending) {
		return ErrForbidden
	}
	if err := s.repo.DeleteTransaction(ctx, actor.WorkspaceID, id); err != nil {
		return err
	}
	if existing.ReceiptKey != "" {
		// Best-effort: objek salinan milik transaksi ini saja, jadi
		// aman dihapus; kegagalan dicatat, tidak membatalkan hapus.
		if err := s.storage.Delete(ctx, existing.ReceiptKey); err != nil {
			s.log().Error("menghapus gambar struk gagal",
				"transaction_id", id, "error", err)
		}
	}
	s.audit(ctx, actor.WorkspaceID, actor.User.ID, "transaction.delete", "transaction", id, existing.Merchant)
	return nil
}

// --- Statistik (approved saja) ---

type CategoryTotal struct {
	Category domain.Category `json:"category"`
	Total    domain.Rupiah   `json:"total"`
	Count    int             `json:"count"`
}

type Stats struct {
	Month        string          `json:"month"`
	Total        domain.Rupiah   `json:"total"`
	Count        int             `json:"count"`
	PendingCount int             `json:"pendingCount"`
	ByCategory   []CategoryTotal `json:"byCategory"`
}

func (s *Service) Stats(ctx context.Context, actor Actor, month string) (Stats, error) {
	if month == "" {
		month = time.Now().Format("2006-01")
	}
	if _, err := time.Parse("2006-01", month); err != nil {
		return Stats{}, fmt.Errorf("%w: month harus berformat YYYY-MM", domain.ErrValidation)
	}
	approved, err := s.repo.ListTransactions(ctx, actor.WorkspaceID,
		repository.Filter{Month: month, Status: string(domain.StatusApproved)})
	if err != nil {
		return Stats{}, err
	}
	pending, err := s.repo.ListTransactions(ctx, actor.WorkspaceID,
		repository.Filter{Month: month, Status: string(domain.StatusPending)})
	if err != nil {
		return Stats{}, err
	}
	stats := Stats{Month: month, Count: len(approved), PendingCount: len(pending), ByCategory: []CategoryTotal{}}
	byCategory := map[domain.Category]*CategoryTotal{}
	for _, tx := range approved {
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

// --- Budget ---

func validateBudget(category domain.Category, period string, limit domain.Rupiah) error {
	if !category.Valid() {
		return fmt.Errorf("%w: category tidak dikenal", domain.ErrValidation)
	}
	if _, err := time.Parse("2006-01", period); err != nil {
		return fmt.Errorf("%w: period harus berformat YYYY-MM", domain.ErrValidation)
	}
	if limit <= 0 {
		return fmt.Errorf("%w: limitAmount harus lebih dari Rp0", domain.ErrValidation)
	}
	return nil
}

func (s *Service) ListBudgets(ctx context.Context, actor Actor, period string) ([]domain.Budget, error) {
	if period == "" {
		period = time.Now().Format("2006-01")
	}
	result, err := s.repo.ListBudgets(ctx, actor.WorkspaceID, period)
	if result == nil {
		result = []domain.Budget{}
	}
	return result, err
}

func (s *Service) CreateBudget(ctx context.Context, actor Actor, category domain.Category, period string, limit domain.Rupiah) (domain.Budget, error) {
	if !actor.Role.CanReview() {
		return domain.Budget{}, ErrForbidden
	}
	if period == "" {
		period = time.Now().Format("2006-01")
	}
	if err := validateBudget(category, period, limit); err != nil {
		return domain.Budget{}, err
	}
	budget, err := s.repo.CreateBudget(ctx, domain.Budget{
		ID: newUUID(), WorkspaceID: actor.WorkspaceID,
		Category: category, Period: period, LimitAmount: limit,
	})
	if errors.Is(err, repository.ErrConflict) {
		return domain.Budget{}, fmt.Errorf("%w: budget kategori itu untuk periode ini sudah ada", ErrConflict)
	}
	if err != nil {
		return domain.Budget{}, err
	}
	s.audit(ctx, actor.WorkspaceID, actor.User.ID, "budget.create", "budget", budget.ID,
		fmt.Sprintf("%s %s limit %d", category, period, limit))
	return budget, nil
}

func (s *Service) UpdateBudget(ctx context.Context, actor Actor, id string, category domain.Category, period string, limit domain.Rupiah) (domain.Budget, error) {
	if !actor.Role.CanReview() {
		return domain.Budget{}, ErrForbidden
	}
	if period == "" {
		period = time.Now().Format("2006-01")
	}
	if err := validateBudget(category, period, limit); err != nil {
		return domain.Budget{}, err
	}
	budget, err := s.repo.UpdateBudget(ctx, domain.Budget{
		ID: id, WorkspaceID: actor.WorkspaceID,
		Category: category, Period: period, LimitAmount: limit,
	})
	if errors.Is(err, repository.ErrConflict) {
		return domain.Budget{}, fmt.Errorf("%w: budget kategori itu untuk periode ini sudah ada", ErrConflict)
	}
	if err != nil {
		return domain.Budget{}, err
	}
	s.audit(ctx, actor.WorkspaceID, actor.User.ID, "budget.update", "budget", id,
		fmt.Sprintf("%s %s limit %d", category, period, limit))
	return budget, nil
}

func (s *Service) DeleteBudget(ctx context.Context, actor Actor, id string) error {
	if !actor.Role.CanReview() {
		return ErrForbidden
	}
	if err := s.repo.DeleteBudget(ctx, actor.WorkspaceID, id); err != nil {
		return err
	}
	s.audit(ctx, actor.WorkspaceID, actor.User.ID, "budget.delete", "budget", id, "")
	return nil
}

type BudgetSummaryRow struct {
	Category      domain.Category `json:"category"`
	Period        string          `json:"period"`
	LimitAmount   domain.Rupiah   `json:"limitAmount"`
	ApprovedSpend domain.Rupiah   `json:"approvedSpend"`
	PendingSpend  domain.Rupiah   `json:"pendingSpend"`
	PercentUsed   float64         `json:"percentUsed"`
}

type BudgetSummary struct {
	Period string             `json:"period"`
	Rows   []BudgetSummaryRow `json:"rows"`
}

// BudgetSummary menggabungkan budget periode berjalan dengan belanja
// approved + pending per kategori (kategori tanpa budget ikut tampil
// dengan limit 0 supaya pengeluaran tak teranggarkan tetap terlihat).
func (s *Service) BudgetSummary(ctx context.Context, actor Actor, period string) (BudgetSummary, error) {
	if period == "" {
		period = time.Now().Format("2006-01")
	}
	if _, err := time.Parse("2006-01", period); err != nil {
		return BudgetSummary{}, fmt.Errorf("%w: period harus berformat YYYY-MM", domain.ErrValidation)
	}
	budgets, err := s.repo.ListBudgets(ctx, actor.WorkspaceID, period)
	if err != nil {
		return BudgetSummary{}, err
	}
	txs, err := s.repo.ListTransactions(ctx, actor.WorkspaceID, repository.Filter{Month: period})
	if err != nil {
		return BudgetSummary{}, err
	}
	rows := map[domain.Category]*BudgetSummaryRow{}
	ensure := func(category domain.Category) *BudgetSummaryRow {
		row, ok := rows[category]
		if !ok {
			row = &BudgetSummaryRow{Category: category, Period: period}
			rows[category] = row
		}
		return row
	}
	for _, budget := range budgets {
		ensure(budget.Category).LimitAmount = budget.LimitAmount
	}
	for _, tx := range txs {
		switch tx.Status {
		case domain.StatusApproved:
			ensure(tx.Category).ApprovedSpend += tx.Total
		case domain.StatusPending:
			ensure(tx.Category).PendingSpend += tx.Total
		}
	}
	summary := BudgetSummary{Period: period, Rows: []BudgetSummaryRow{}}
	for _, row := range rows {
		if row.LimitAmount > 0 {
			row.PercentUsed = float64(row.ApprovedSpend) / float64(row.LimitAmount) * 100
		}
		summary.Rows = append(summary.Rows, *row)
	}
	sort.Slice(summary.Rows, func(i, j int) bool {
		return summary.Rows[i].Category < summary.Rows[j].Category
	})
	return summary, nil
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
