package model

import (
	"VartalapService/internal/constants"
	"time"
)

type Contact struct {
	ID               uint      `gorm:"primaryKey" json:"id"`
	UserID           string    `gorm:"type:varchar(64);not null;index;uniqueIndex:idx_user_contact" json:"userId"`
	ContactUserID    string    `gorm:"type:varchar(64);not null;uniqueIndex:idx_user_contact" json:"contactUserId"`
	Nickname         string    `gorm:"size:100" json:"nickname"`
	IsStartTalking   bool      `gorm:"column:is_start_talking;default:false" json:"isStartTalking"`
	IsBlocked        bool      `gorm:"column:is_blocked;default:false" json:"isBlocked"`
	FriendshipStatus bool      `gorm:"column:friendship_status;default:false" json:"friendshipStatus"`
	CreatedAt        time.Time `json:"createdAt"`
	UpdatedAt        time.Time `json:"updatedAt"`
}

// Custom table name
func (Contact) TableName() string {
	return constants.CONTACTS_TABLE_NAME
}
