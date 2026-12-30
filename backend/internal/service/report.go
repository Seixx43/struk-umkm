package service

import (
	"context"
	"fmt"
	"time"

	"github.com/Seixx43/struk-umkm/backend/internal/domain"
	"github.com/Seixx43/struk-umkm/backend/internal/pdfreport"
	"github.com/Seixx43/struk-umkm/backend/internal/repository"
)

// MonthlyReportPDF membuat laporan PDF satu bulan (YYYY-MM; kosong =
// bulan berjalan) berisi transaksi approved workspace aktor saja.
// Mengembalikan isi PDF dan nama berkas unduhan.
func (s *Service) MonthlyReportPDF(ctx context.Context, actor Actor, month string) ([]byte, string, error) {
	if month == "" {
		month = s.now().Format("2006-01")
	}
	if _, err := time.Parse("2006-01", month); err != nil {
		return nil, "", fmt.Errorf("%w: month harus berformat YYYY-MM", domain.ErrValidation)
	}
	workspace, err := s.repo.GetWorkspace(ctx, actor.WorkspaceID)
	if err != nil {
		return nil, "", err
	}
	transactions, err := s.repo.ListTransactions(ctx, actor.WorkspaceID,
		repository.Filter{Month: month, Status: string(domain.StatusApproved)})
	if err != nil {
		return nil, "", err
	}
	pdf := pdfreport.Generate(workspace.Name, month, transactions, s.now())
	return pdf, "laporan-strukku-" + month + ".pdf", nil
}
