package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/Seixx43/struk-umkm/backend/internal/domain"
	"github.com/Seixx43/struk-umkm/backend/internal/repository"
)

var (
	ErrUnauthorized = errors.New("sesi tidak valid atau sudah berakhir")
	ErrForbidden    = errors.New("peran Anda tidak mengizinkan tindakan ini")
	ErrConflict     = errors.New("data sudah ada")
)

// Actor adalah user terautentikasi beserta konteks workspace aktifnya.
// Role selalu dibaca dari membership di database, tidak pernah dari klien.
type Actor struct {
	User        domain.User
	WorkspaceID string
	Role        domain.Role
}

const SessionTTL = 7 * 24 * time.Hour

// Hash bcrypt dummy agar login email tak dikenal menempuh jalur
// verifikasi yang sama lamanya dengan password salah.
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("bukan-password-siapa-pun"), bcrypt.DefaultCost)

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func validateEmail(email string) error {
	parts := strings.Split(email, "@")
	if len(parts) != 2 || parts[0] == "" || !strings.Contains(parts[1], ".") ||
		strings.Contains(email, " ") || len(email) > 254 {
		return fmt.Errorf("%w: email tidak valid", domain.ErrValidation)
	}
	return nil
}

func (s *Service) audit(ctx context.Context, workspaceID, actorID, action, entityType, entityID, detail string) {
	// Audit bersifat best-effort: kegagalan mencatat tidak boleh
	// membatalkan operasi utama yang sudah berhasil.
	_ = s.repo.CreateAudit(ctx, domain.AuditLog{
		ID: newUUID(), WorkspaceID: workspaceID, ActorID: actorID,
		Action: action, EntityType: entityType, EntityID: entityID, Detail: detail,
		CreatedAt: time.Now(),
	})
}

type AuthResult struct {
	User       domain.User                  `json:"user"`
	Workspaces []domain.WorkspaceMembership `json:"workspaces"`
	Token      string                       `json:"-"`
}

func (s *Service) startSession(ctx context.Context, user domain.User) (AuthResult, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return AuthResult{}, err
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	if err := s.repo.CreateSession(ctx, hashToken(token), user.ID, time.Now().Add(SessionTTL)); err != nil {
		return AuthResult{}, err
	}
	workspaces, err := s.repo.ListWorkspacesForUser(ctx, user.ID)
	if err != nil {
		return AuthResult{}, err
	}
	if workspaces == nil {
		workspaces = []domain.WorkspaceMembership{}
	}
	return AuthResult{User: user, Workspaces: workspaces, Token: token}, nil
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// Register membuat user baru + workspace pertamanya sebagai owner.
func (s *Service) Register(ctx context.Context, name, email, password, workspaceName string) (AuthResult, error) {
	name = strings.TrimSpace(name)
	email = normalizeEmail(email)
	workspaceName = strings.TrimSpace(workspaceName)
	if name == "" {
		return AuthResult{}, fmt.Errorf("%w: nama wajib diisi", domain.ErrValidation)
	}
	if err := validateEmail(email); err != nil {
		return AuthResult{}, err
	}
	if len(password) < 8 {
		return AuthResult{}, fmt.Errorf("%w: password minimal 8 karakter", domain.ErrValidation)
	}
	if workspaceName == "" {
		workspaceName = "Bisnis " + name
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return AuthResult{}, err
	}
	user, err := s.repo.CreateUser(ctx, domain.User{
		ID: newUUID(), Name: name, Email: email, PasswordHash: string(hash),
	})
	if errors.Is(err, repository.ErrConflict) {
		return AuthResult{}, fmt.Errorf("%w: email sudah terdaftar, silakan masuk", ErrConflict)
	}
	if err != nil {
		return AuthResult{}, err
	}
	ws, err := s.repo.CreateWorkspace(ctx, domain.Workspace{ID: newUUID(), Name: workspaceName}, user.ID)
	if err != nil {
		return AuthResult{}, err
	}
	s.audit(ctx, ws.ID, user.ID, "workspace.create", "workspace", ws.ID, ws.Name)
	return s.startSession(ctx, user)
}

// Login memverifikasi kredensial dengan pesan galat generik:
// tidak membedakan email tak dikenal vs password salah.
func (s *Service) Login(ctx context.Context, email, password string) (AuthResult, error) {
	email = normalizeEmail(email)
	user, err := s.repo.GetUserByEmail(ctx, email)
	if err != nil {
		_ = bcrypt.CompareHashAndPassword(dummyHash, []byte(password))
		return AuthResult{}, ErrUnauthorized
	}
	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)) != nil {
		return AuthResult{}, ErrUnauthorized
	}
	return s.startSession(ctx, user)
}

func (s *Service) Logout(ctx context.Context, token string) error {
	if token == "" {
		return nil
	}
	return s.repo.DeleteSession(ctx, hashToken(token))
}

// Authenticate menukar token cookie menjadi user, memeriksa kedaluwarsa.
func (s *Service) Authenticate(ctx context.Context, token string) (domain.User, error) {
	if token == "" {
		return domain.User{}, ErrUnauthorized
	}
	user, expiresAt, err := s.repo.GetSessionUser(ctx, hashToken(token))
	if err != nil {
		return domain.User{}, ErrUnauthorized
	}
	if time.Now().After(expiresAt) {
		_ = s.repo.DeleteSession(ctx, hashToken(token))
		return domain.User{}, ErrUnauthorized
	}
	return user, nil
}

func (s *Service) Me(ctx context.Context, user domain.User) (AuthResult, error) {
	workspaces, err := s.repo.ListWorkspacesForUser(ctx, user.ID)
	if err != nil {
		return AuthResult{}, err
	}
	if workspaces == nil {
		workspaces = []domain.WorkspaceMembership{}
	}
	return AuthResult{User: user, Workspaces: workspaces}, nil
}

// ResolveActor memvalidasi membership user pada workspace yang diminta.
// Workspace yang tidak ada / bukan milik user sama-sama ErrNotFound,
// supaya keberadaan workspace orang lain tidak bocor.
func (s *Service) ResolveActor(ctx context.Context, user domain.User, workspaceID string) (Actor, error) {
	if strings.TrimSpace(workspaceID) == "" {
		return Actor{}, fmt.Errorf("%w: header X-Workspace-ID wajib diisi", domain.ErrValidation)
	}
	role, err := s.repo.GetMembership(ctx, workspaceID, user.ID)
	if err != nil {
		return Actor{}, repository.ErrNotFound
	}
	return Actor{User: user, WorkspaceID: workspaceID, Role: role}, nil
}

func (s *Service) ListWorkspaces(ctx context.Context, user domain.User) ([]domain.WorkspaceMembership, error) {
	result, err := s.repo.ListWorkspacesForUser(ctx, user.ID)
	if result == nil {
		result = []domain.WorkspaceMembership{}
	}
	return result, err
}

func (s *Service) CreateWorkspace(ctx context.Context, user domain.User, name string) (domain.WorkspaceMembership, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return domain.WorkspaceMembership{}, fmt.Errorf("%w: nama workspace wajib diisi", domain.ErrValidation)
	}
	ws, err := s.repo.CreateWorkspace(ctx, domain.Workspace{ID: newUUID(), Name: name}, user.ID)
	if err != nil {
		return domain.WorkspaceMembership{}, err
	}
	s.audit(ctx, ws.ID, user.ID, "workspace.create", "workspace", ws.ID, ws.Name)
	return domain.WorkspaceMembership{Workspace: ws, Role: domain.RoleOwner}, nil
}

func (s *Service) ListMembers(ctx context.Context, actor Actor) ([]domain.Member, error) {
	return s.repo.ListMembers(ctx, actor.WorkspaceID)
}

// AddMember: hanya owner yang mengelola member. User yang ditambahkan
// harus sudah terdaftar (undangan via token email adalah fase berikutnya).
func (s *Service) AddMember(ctx context.Context, actor Actor, email string, role domain.Role) (domain.Member, error) {
	if actor.Role != domain.RoleOwner {
		return domain.Member{}, ErrForbidden
	}
	if !role.Valid() {
		return domain.Member{}, fmt.Errorf("%w: role tidak dikenal", domain.ErrValidation)
	}
	user, err := s.repo.GetUserByEmail(ctx, normalizeEmail(email))
	if err != nil {
		return domain.Member{}, fmt.Errorf("%w: pengguna dengan email itu belum terdaftar; minta ia daftar dulu", domain.ErrValidation)
	}
	if err := s.repo.AddMember(ctx, actor.WorkspaceID, user.ID, role); err != nil {
		if errors.Is(err, repository.ErrConflict) {
			return domain.Member{}, fmt.Errorf("%w: pengguna sudah menjadi member workspace ini", ErrConflict)
		}
		return domain.Member{}, err
	}
	s.audit(ctx, actor.WorkspaceID, actor.User.ID, "member.add", "member", user.ID,
		fmt.Sprintf("%s sebagai %s", user.Email, role))
	return domain.Member{UserID: user.ID, Name: user.Name, Email: user.Email, Role: role}, nil
}

func (s *Service) guardLastOwner(ctx context.Context, actor Actor, targetUserID string) error {
	role, err := s.repo.GetMembership(ctx, actor.WorkspaceID, targetUserID)
	if err != nil {
		return repository.ErrNotFound
	}
	if role != domain.RoleOwner {
		return nil
	}
	owners, err := s.repo.CountOwners(ctx, actor.WorkspaceID)
	if err != nil {
		return err
	}
	if owners <= 1 {
		return fmt.Errorf("%w: owner terakhir tidak bisa diturunkan perannya atau dihapus", domain.ErrValidation)
	}
	return nil
}

func (s *Service) ChangeMemberRole(ctx context.Context, actor Actor, targetUserID string, role domain.Role) error {
	if actor.Role != domain.RoleOwner {
		return ErrForbidden
	}
	if !role.Valid() {
		return fmt.Errorf("%w: role tidak dikenal", domain.ErrValidation)
	}
	if role != domain.RoleOwner {
		if err := s.guardLastOwner(ctx, actor, targetUserID); err != nil {
			return err
		}
	}
	if err := s.repo.UpdateMemberRole(ctx, actor.WorkspaceID, targetUserID, role); err != nil {
		return err
	}
	s.audit(ctx, actor.WorkspaceID, actor.User.ID, "member.role", "member", targetUserID, string(role))
	return nil
}

func (s *Service) RemoveMember(ctx context.Context, actor Actor, targetUserID string) error {
	if actor.Role != domain.RoleOwner {
		return ErrForbidden
	}
	if err := s.guardLastOwner(ctx, actor, targetUserID); err != nil {
		return err
	}
	if err := s.repo.RemoveMember(ctx, actor.WorkspaceID, targetUserID); err != nil {
		return err
	}
	s.audit(ctx, actor.WorkspaceID, actor.User.ID, "member.remove", "member", targetUserID, "")
	return nil
}

func (s *Service) ListAudit(ctx context.Context, actor Actor, limit int) ([]domain.AuditLog, error) {
	if !actor.Role.CanReview() {
		return nil, ErrForbidden
	}
	return s.repo.ListAudit(ctx, actor.WorkspaceID, limit)
}
