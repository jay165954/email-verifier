package services

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/emailverifierpro/backend/internal/database"
	"github.com/emailverifierpro/backend/internal/models"
)

var (
	ErrUserNotFound = errors.New("user profile not found")
)

// UserService defines user profile and account operations
type UserService interface {
	GetUserProfile(ctx context.Context, userID, email, role string) (*models.User, error)
	GetCredits(ctx context.Context, userID string) (int64, error)
	SetMockUser(user *models.User)
}

// DefaultUserService provides user profile retrieval backed by database or defaults
type DefaultUserService struct {
	db        database.Database
	mockUsers map[string]*models.User
	verifySvc VerificationService
	mu        sync.RWMutex
}

// NewUserService creates a new UserService instance
func NewUserService(db database.Database) *DefaultUserService {
	return &DefaultUserService{
		db:        db,
		mockUsers: make(map[string]*models.User),
	}
}

// SetVerificationService attaches a verification service to synchronize credit ledger
func (s *DefaultUserService) SetVerificationService(vs VerificationService) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.verifySvc = vs
}

// SetMockUser allows injecting test user data
func (s *DefaultUserService) SetMockUser(user *models.User) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.mockUsers[user.ID] = user
}

// GetUserProfile retrieves user metadata, role, and current credit balance
func (s *DefaultUserService) GetUserProfile(ctx context.Context, userID, email, role string) (*models.User, error) {
	s.mu.RLock()
	user, exists := s.mockUsers[userID]
	vs := s.verifySvc
	s.mu.RUnlock()

	if exists {
		return user, nil
	}

	// Default profile derived from authenticated claims
	namePart := strings.Split(email, "@")[0]
	capitalized := strings.Title(strings.ReplaceAll(namePart, ".", " "))

	credits := int64(100)
	if vs != nil {
		if c, err := vs.GetCredits(ctx, userID); err == nil {
			credits = c
		}
	}

	return &models.User{
		ID:        userID,
		Email:     email,
		FullName:  capitalized,
		Company:   "Email Verifier Pro",
		Role:      role,
		Credits:   credits,
		CreatedAt: time.Now().UTC().Add(-24 * time.Hour),
	}, nil
}

// GetCredits retrieves remaining verification credits for user
func (s *DefaultUserService) GetCredits(ctx context.Context, userID string) (int64, error) {
	s.mu.RLock()
	vs := s.verifySvc
	s.mu.RUnlock()

	if vs != nil {
		return vs.GetCredits(ctx, userID)
	}

	profile, err := s.GetUserProfile(ctx, userID, "", "authenticated")
	if err != nil {
		return 0, err
	}
	return profile.Credits, nil
}
