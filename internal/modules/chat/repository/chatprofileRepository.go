package repository

import (
	"VartalapService/internal/model"
	"context"
	"errors"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type ChatProfileStore interface {
	GetProfilesByUserIDs(ctx context.Context, userIDs []string) ([]model.VartalapChatProfile, error)
	CreateMissingProfiles(ctx context.Context, profiles []model.VartalapChatProfile) error
	UpsertProfile(ctx context.Context, profile *model.VartalapChatProfile) error
}

type ChatProfileRepository struct {
	db *gorm.DB
}

func NewChatProfileRepository(db *gorm.DB) *ChatProfileRepository {
	return &ChatProfileRepository{db: db}
}

// GetProfilesByUserIDs fetches chat profiles matching the given list of contact user IDs.
func (r *ChatProfileRepository) GetProfilesByUserIDs(ctx context.Context, userIDs []string) ([]model.VartalapChatProfile, error) {
	if len(userIDs) == 0 {
		return []model.VartalapChatProfile{}, nil
	}

	var profiles []model.VartalapChatProfile
	err := r.db.WithContext(ctx).
		Where("user_id IN ?", userIDs).
		Find(&profiles).Error
	if err != nil {
		return nil, err
	}
	return profiles, nil
}

// CreateMissingProfiles inserts chat profiles that do not already exist without overwriting existing ones.
func (r *ChatProfileRepository) CreateMissingProfiles(ctx context.Context, profiles []model.VartalapChatProfile) error {
	if len(profiles) == 0 {
		return nil
	}

	return r.db.WithContext(ctx).
		Clauses(clause.OnConflict{DoNothing: true}).
		Create(&profiles).Error
}

// UpsertProfile creates a chat profile or updates non-empty fields on an existing profile.
func (r *ChatProfileRepository) UpsertProfile(ctx context.Context, profile *model.VartalapChatProfile) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var existing model.VartalapChatProfile
		err := tx.Where("user_id = ?", profile.UserID).First(&existing).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return tx.Create(profile).Error
		}
		if err != nil {
			return err
		}

		updateData := model.VartalapChatProfile{
			DisplayName: profile.DisplayName,
			FirstName:   profile.FirstName,
			LasrName:    profile.LasrName,
			About:       profile.About,
			Thoughts:    profile.Thoughts,
			ProfileURL:  profile.ProfileURL,
			Email:       profile.Email,
			Phone:       profile.Phone,
		}
		if err := tx.Model(&existing).Updates(updateData).Error; err != nil {
			return err
		}

		*profile = existing
		return nil
	})
}
