package services

import (
	"context"
	"testing"
	"time"

	"github.com/emailverifierpro/backend/internal/database"
	"github.com/emailverifierpro/backend/internal/models"
)

func TestUserService(t *testing.T) {
	db := database.NewClient("postgres://dummy")
	svc := NewUserService(db)

	ctx := context.Background()

	t.Run("Default derived profile", func(t *testing.T) {
		profile, err := svc.GetUserProfile(ctx, "usr_abc", "john.doe@example.com", "authenticated")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if profile.ID != "usr_abc" {
			t.Errorf("expected ID usr_abc, got %s", profile.ID)
		}
		if profile.Email != "john.doe@example.com" {
			t.Errorf("expected email john.doe@example.com, got %s", profile.Email)
		}
		if profile.Credits < 0 {
			t.Errorf("expected non-negative credits, got %d", profile.Credits)
		}
	})

	t.Run("Mocked profile lookup", func(t *testing.T) {
		customUser := &models.User{
			ID:        "usr_pro",
			Email:     "pro@enterprise.com",
			FullName:  "Pro User",
			Company:   "Acme Corp",
			Role:      "enterprise",
			Credits:   50000,
			CreatedAt: time.Now(),
		}
		svc.SetMockUser(customUser)

		profile, err := svc.GetUserProfile(ctx, "usr_pro", "pro@enterprise.com", "enterprise")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if profile.Credits != 50000 {
			t.Errorf("expected 50000 credits, got %d", profile.Credits)
		}
		if profile.Company != "Acme Corp" {
			t.Errorf("expected Acme Corp company, got %s", profile.Company)
		}
	})
}
