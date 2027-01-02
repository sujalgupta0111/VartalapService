package model

import (
	"VartalapService/internal/constants"
	"time"
)

type VartalapChatProfile struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	UserID      string    `gorm:"type:varchar(64);uniqueIndex;not null" json:"userId"`
	DisplayName string    `gorm:"size:100" json:"displayName"`
	FirstName   string    `gorm:"size:100" json:"firstName"`
	LasrName    string    `gorm:"size:100" json:"lasrName"`
	About       string    `gorm:"size:255" json:"about"`
	Thoughts    string    `gorm:"size:255" json:"thoughts"`
	ProfileURL  string    `gorm:"size:500" json:"profileUrl"`
	Email       string    `gorm:"size:100" json:"email"`
	Phone       string    `gorm:"size:100" json:"phone"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

func (VartalapChatProfile) TableName() string {
	return constants.CHAT_PROFILE_TABLE_NAME
}
