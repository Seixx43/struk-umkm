package service

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Seixx43/struk-umkm/backend/internal/domain"
	"github.com/Seixx43/struk-umkm/backend/internal/repository"
)

// InviteTTL: tautan undangan berlaku 7 hari.
const InviteTTL = 7 * 24 * time.Hour

// CreateInvite membuat undangan untuk email+role di workspace aktor.
// Hanya owner/admin; admin tidak boleh memberi peran owner.
// Token mentah dikembalikan sekali di sini; yang disimpan hanya
// hash SHA-256-nya.
func (s *Service) CreateInvite(ctx context.Context, actor Actor, email string, role domain.Role) (domain.Invite, string, error) {
	if !actor.Role.CanReview() {
		return domain.Invite{}, "", ErrForbidden
	}
	if !role.Valid() {
		return domain.Invite{}, "", fmt.Errorf("%w: role tidak dikenal", domain.ErrValidation)
	}
	if actor.Role == domain.RoleAdmin && role == domain.RoleOwner {
		return domain.Invite{}, "", fmt.Errorf(
			"%w: admin tidak boleh mengundang dengan peran owner; minta owner yang mengundang", ErrForbidden)
	}
	email = normalizeEmail(email)
	if err := validateEmail(email); err != nil {
		return domain.Invite{}, "", err
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return domain.Invite{}, "", err
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	now := s.now()
	invite, err := s.repo.CreateInvite(ctx, domain.Invite{
		ID:          newUUID(),
		WorkspaceID: actor.WorkspaceID,
		Email:       email,
		Role:        role,
		TokenHash:   hashToken(token),
		ExpiresAt:   now.Add(InviteTTL),
		CreatedBy:   actor.User.ID,
		CreatedAt:   now,
	})
	if err != nil {
		return domain.Invite{}, "", err
	}
	s.audit(ctx, actor.WorkspaceID, actor.User.ID, "invite.create", "invite",
		invite.ID, fmt.Sprintf("%s sebagai %s", email, role))
	return invite, token, nil
}

// ListInvites mengembalikan undangan pending workspace aktor
// (owner/admin saja).
func (s *Service) ListInvites(ctx context.Context, actor Actor) ([]domain.Invite, error) {
	if !actor.Role.CanReview() {
		return nil, ErrForbidden
	}
	invites, err := s.repo.ListPendingInvites(ctx, actor.WorkspaceID, s.now())
	if invites == nil {
		invites = []domain.Invite{}
	}
	return invites, err
}

// RevokeInvite mencabut undangan pending (owner/admin saja).
func (s *Service) RevokeInvite(ctx context.Context, actor Actor, id string) error {
	if !actor.Role.CanReview() {
		return ErrForbidden
	}
	if !isUUID(id) {
		return repository.ErrNotFound
	}
	invite, err := s.repo.RevokeInvite(ctx, actor.WorkspaceID, id, s.now())
	if errors.Is(err, repository.ErrConflict) {
		return fmt.Errorf("%w: undangan itu sudah diterima atau sudah dicabut", ErrConflict)
	}
	if err != nil {
		return err
	}
	s.audit(ctx, actor.WorkspaceID, actor.User.ID, "invite.revoke", "invite",
		invite.ID, invite.Email)
	return nil
}

// AcceptInvite menerima undangan untuk user yang sedang login
// (tanpa konteks workspace). Email user harus sama dengan email
// undangan (tidak peka huruf besar/kecil).
//
// Keputusan desain: bila user sudah menjadi member workspace itu,
// penerimaan ditolak konflik (409) dan undangan TIDAK terkonsumsi —
// tautan tetap bisa dipakai setelah ia dikeluarkan dari workspace,
// atau dicabut manual oleh owner/admin. Penerimaan yang berhasil
// bersifat sekali pakai bahkan saat race (lihat repository).
func (s *Service) AcceptInvite(ctx context.Context, user domain.User, token string) (domain.WorkspaceMembership, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return domain.WorkspaceMembership{}, fmt.Errorf(
			"%w: token undangan wajib diisi", domain.ErrValidation)
	}
	invite, err := s.repo.GetInviteByTokenHash(ctx, hashToken(token))
	if errors.Is(err, repository.ErrNotFound) {
		return domain.WorkspaceMembership{}, fmt.Errorf(
			"%w: tautan undangan tidak valid; periksa kembali tautan yang Anda terima",
			domain.ErrValidation)
	}
	if err != nil {
		return domain.WorkspaceMembership{}, err
	}
	now := s.now()
	switch {
	case invite.RevokedAt != nil:
		return domain.WorkspaceMembership{}, fmt.Errorf(
			"%w: undangan ini sudah dicabut oleh pengelola workspace; minta undangan baru",
			domain.ErrValidation)
	case invite.AcceptedAt != nil:
		return domain.WorkspaceMembership{}, fmt.Errorf(
			"%w: undangan ini sudah pernah digunakan", ErrConflict)
	case !now.Before(invite.ExpiresAt):
		return domain.WorkspaceMembership{}, fmt.Errorf(
			"%w: undangan ini sudah kedaluwarsa; minta undangan baru kepada pengelola workspace",
			domain.ErrValidation)
	case !strings.EqualFold(user.Email, invite.Email):
		return domain.WorkspaceMembership{}, fmt.Errorf(
			"%w: undangan ini ditujukan untuk email %s; masuk dengan akun email tersebut untuk menerimanya",
			domain.ErrValidation, invite.Email)
	}
	if _, err := s.repo.GetMembership(ctx, invite.WorkspaceID, user.ID); err == nil {
		return domain.WorkspaceMembership{}, fmt.Errorf(
			"%w: Anda sudah menjadi member workspace ini", ErrConflict)
	}

	accepted, err := s.repo.AcceptInvite(ctx, invite.TokenHash, user.ID, now)
	if errors.Is(err, repository.ErrConflict) {
		// Kalah race dari penerimaan bersamaan, atau baru saja
		// menjadi member lewat jalur lain.
		return domain.WorkspaceMembership{}, fmt.Errorf(
			"%w: undangan ini sudah digunakan atau Anda sudah menjadi member workspace ini",
			ErrConflict)
	}
	if errors.Is(err, repository.ErrNotFound) {
		return domain.WorkspaceMembership{}, fmt.Errorf(
			"%w: tautan undangan tidak valid; periksa kembali tautan yang Anda terima",
			domain.ErrValidation)
	}
	if err != nil {
		return domain.WorkspaceMembership{}, err
	}
	workspace, err := s.repo.GetWorkspace(ctx, accepted.WorkspaceID)
	if err != nil {
		return domain.WorkspaceMembership{}, err
	}
	s.audit(ctx, accepted.WorkspaceID, user.ID, "invite.accept", "invite",
		accepted.ID, fmt.Sprintf("%s bergabung sebagai %s", user.Email, accepted.Role))
	return domain.WorkspaceMembership{Workspace: workspace, Role: accepted.Role}, nil
}
