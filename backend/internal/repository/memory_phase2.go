package repository

import (
	"context"
	"sort"
	"time"

	"github.com/Seixx43/struk-umkm/backend/internal/domain"
)

// Implementasi in-memory Phase 2. Semua operasi di bawah mutex yang
// sama dengan sisa Memory, sehingga AcceptInvite dan ClaimNextJob
// atomik persis seperti versi PostgreSQL-nya.

// --- Undangan ---

func (m *Memory) CreateInvite(_ context.Context, invite domain.Invite) (domain.Invite, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.invites[invite.ID]; exists {
		return domain.Invite{}, ErrConflict
	}
	for _, existing := range m.invites {
		if existing.TokenHash == invite.TokenHash {
			return domain.Invite{}, ErrConflict
		}
	}
	if invite.CreatedAt.IsZero() {
		invite.CreatedAt = time.Now()
	}
	m.invites[invite.ID] = invite
	return invite, nil
}

func (m *Memory) ListPendingInvites(_ context.Context, workspaceID string, now time.Time) ([]domain.Invite, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	result := []domain.Invite{}
	for _, invite := range m.invites {
		if invite.WorkspaceID == workspaceID && invite.Pending(now) {
			result = append(result, invite)
		}
	}
	sort.Slice(result, func(i, j int) bool { return result[i].CreatedAt.After(result[j].CreatedAt) })
	return result, nil
}

func (m *Memory) RevokeInvite(_ context.Context, workspaceID, id string, now time.Time) (domain.Invite, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	invite, ok := m.invites[id]
	if !ok || invite.WorkspaceID != workspaceID {
		return domain.Invite{}, ErrNotFound
	}
	if invite.AcceptedAt != nil || invite.RevokedAt != nil {
		return domain.Invite{}, ErrConflict
	}
	invite.RevokedAt = &now
	m.invites[id] = invite
	return invite, nil
}

func (m *Memory) GetInviteByTokenHash(_ context.Context, tokenHash string) (domain.Invite, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, invite := range m.invites {
		if invite.TokenHash == tokenHash {
			return invite, nil
		}
	}
	return domain.Invite{}, ErrNotFound
}

func (m *Memory) AcceptInvite(_ context.Context, tokenHash, userID string, now time.Time) (domain.Invite, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var invite domain.Invite
	found := false
	for _, candidate := range m.invites {
		if candidate.TokenHash == tokenHash {
			invite, found = candidate, true
			break
		}
	}
	if !found {
		return domain.Invite{}, ErrNotFound
	}
	if !invite.Pending(now) {
		return domain.Invite{}, ErrConflict
	}
	user, ok := m.users[userID]
	if !ok {
		return domain.Invite{}, ErrNotFound
	}
	if m.members[invite.WorkspaceID] == nil {
		m.members[invite.WorkspaceID] = map[string]domain.Member{}
	}
	if _, exists := m.members[invite.WorkspaceID][userID]; exists {
		// Sudah member: konflik, undangan tidak terkonsumsi.
		return domain.Invite{}, ErrConflict
	}
	invite.AcceptedAt = &now
	m.invites[invite.ID] = invite
	m.members[invite.WorkspaceID][userID] = domain.Member{
		UserID: userID, Name: user.Name, Email: user.Email,
		Role: invite.Role, CreatedAt: now,
	}
	return invite, nil
}

// --- Antrean ekstraksi ---

func (m *Memory) CreateJob(_ context.Context, job domain.ExtractionJob) (domain.ExtractionJob, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.jobs[job.ID]; exists {
		return domain.ExtractionJob{}, ErrConflict
	}
	now := time.Now()
	if job.CreatedAt.IsZero() {
		job.CreatedAt = now
	}
	if job.UpdatedAt.IsZero() {
		job.UpdatedAt = job.CreatedAt
	}
	if job.Status == "" {
		job.Status = domain.JobQueued
	}
	m.jobs[job.ID] = job
	return job, nil
}

func (m *Memory) GetJob(_ context.Context, workspaceID, id string) (domain.ExtractionJob, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	job, ok := m.jobs[id]
	if !ok || job.WorkspaceID != workspaceID {
		return domain.ExtractionJob{}, ErrNotFound
	}
	return job, nil
}

func (m *Memory) ClaimNextJob(_ context.Context, now time.Time) (domain.ExtractionJob, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var oldest *domain.ExtractionJob
	for id := range m.jobs {
		job := m.jobs[id]
		if job.Status != domain.JobQueued {
			continue
		}
		if oldest == nil || job.CreatedAt.Before(oldest.CreatedAt) {
			candidate := job
			oldest = &candidate
		}
	}
	if oldest == nil {
		return domain.ExtractionJob{}, false, nil
	}
	job := *oldest
	job.Status = domain.JobProcessing
	job.Attempts++
	job.Error = ""
	job.StartedAt = &now
	job.FinishedAt = nil
	job.UpdatedAt = now
	m.jobs[job.ID] = job
	return job, true, nil
}

func (m *Memory) CompleteJob(_ context.Context, id string, resultJSON []byte, now time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	job, ok := m.jobs[id]
	if !ok {
		return ErrNotFound
	}
	if job.Status != domain.JobProcessing {
		return ErrConflict
	}
	job.Status = domain.JobDone
	job.Result = resultJSON
	job.Error = ""
	job.FinishedAt = &now
	job.UpdatedAt = now
	m.jobs[id] = job
	return nil
}

func (m *Memory) FailJob(_ context.Context, id, message string, now time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	job, ok := m.jobs[id]
	if !ok {
		return ErrNotFound
	}
	if job.Status != domain.JobProcessing {
		return ErrConflict
	}
	job.Status = domain.JobFailed
	job.Error = message
	job.FinishedAt = &now
	job.UpdatedAt = now
	m.jobs[id] = job
	return nil
}

func (m *Memory) RetryJob(_ context.Context, workspaceID, id string, maxAttempts int, now time.Time) (domain.ExtractionJob, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	job, ok := m.jobs[id]
	if !ok || job.WorkspaceID != workspaceID {
		return domain.ExtractionJob{}, ErrNotFound
	}
	if job.Status != domain.JobFailed || job.Attempts >= maxAttempts {
		return domain.ExtractionJob{}, ErrConflict
	}
	job.Status = domain.JobQueued
	job.Error = ""
	job.StartedAt = nil
	job.FinishedAt = nil
	job.UpdatedAt = now
	m.jobs[id] = job
	return job, nil
}
