package service

import (
	"VartalapService/internal/dtos/request"
	"context"
	"errors"
	"testing"
)

func TestChatProfileServiceSaveChatProfile(t *testing.T) {
	t.Run("rejects blank userID", func(t *testing.T) {
		svc := &ChatProfileService{repo: &fakeChatProfileRepo{}}
		_, err := svc.SaveChatProfile(context.Background(), "   ", request.SaveChatProfileRequest{FirstName: "Alice"})
		if !errors.Is(err, ErrInvalidChatProfileInput) {
			t.Fatalf("expected ErrInvalidChatProfileInput, got %v", err)
		}
	})

	t.Run("creates profile computing displayName from first and last name and preserves existing about on update", func(t *testing.T) {
		repo := &fakeChatProfileRepo{}
		svc := &ChatProfileService{repo: repo}

		created, err := svc.SaveChatProfile(context.Background(), "user-1", request.SaveChatProfileRequest{
			FirstName:  " Alice ",
			LastName:   " Smith ",
			About:      "Hello!",
			Email:      "alice@example.com",
			Phone:      "9999999999",
			ProfileURL: "https://example.com/alice.png",
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if created.UserID != "user-1" || created.DisplayName != "Alice Smith" || created.FirstName != "Alice" || created.LasrName != "Smith" {
			t.Fatalf("unexpected created profile: %+v", created)
		}

		updated, err := svc.SaveChatProfile(context.Background(), "user-1", request.SaveChatProfileRequest{
			FirstName: "Alice",
			LastName:  "Jones",
			Email:     "alice.jones@example.com",
		})
		if err != nil {
			t.Fatalf("unexpected error on update: %v", err)
		}
		if updated.DisplayName != "Alice Jones" || updated.Email != "alice.jones@example.com" || updated.About != "Hello!" {
			t.Fatalf("expected update to preserve About and update name/email, got %+v", updated)
		}
	})
}
