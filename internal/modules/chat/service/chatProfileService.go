package service

import (
	"VartalapService/internal/dtos/request"
	"VartalapService/internal/model"
	"VartalapService/internal/modules/chat/repository"
	"context"
	"errors"
	"fmt"
	"strings"
)

var ErrInvalidChatProfileInput = errors.New("invalid chat profile input")

type ChatProfileService struct {
	repo repository.ChatProfileStore
}

func NewChatProfileService(dependencies *MessageServiceDependencies) *ChatProfileService {
	return &ChatProfileService{
		repo: dependencies.ChatProfileRepository,
	}
}

func (s *ChatProfileService) SaveChatProfile(ctx context.Context, userID string, req request.SaveChatProfileRequest) (*model.VartalapChatProfile, error) {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return nil, fmt.Errorf("%w: userId is required", ErrInvalidChatProfileInput)
	}

	firstName := strings.TrimSpace(req.FirstName)
	lastName := strings.TrimSpace(req.LastName)
	displayName := strings.TrimSpace(req.DisplayName)
	if displayName == "" {
		displayName = strings.TrimSpace(firstName + " " + lastName)
	}

	profile := &model.VartalapChatProfile{
		UserID:      userID,
		DisplayName: displayName,
		FirstName:   firstName,
		LasrName:    lastName,
		About:       strings.TrimSpace(req.About),
		Thoughts:    strings.TrimSpace(req.Thoughts),
		ProfileURL:  strings.TrimSpace(req.ProfileURL),
		Email:       strings.TrimSpace(req.Email),
		Phone:       strings.TrimSpace(req.Phone),
	}

	if err := s.repo.UpsertProfile(ctx, profile); err != nil {
		return nil, err
	}

	return profile, nil
}
