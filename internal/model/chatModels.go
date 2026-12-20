package model

import "time"

type Message struct {
	ID         uint      `gorm:"primaryKey;autoIncrement" json:"id"`
	SenderID   string    `gorm:"type:varchar(64);not null;index" json:"sender_id"`
	ReceiverID string    `gorm:"type:varchar(64);not null;index" json:"receiver_id"`
	Content    string    `gorm:"type:text;not null" json:"content"`
	Status     string    `gorm:"type:varchar(20);not null;default:'sent'" json:"status"`
	CreatedAt  time.Time `gorm:"autoCreateTime;index" json:"created_at"`
}
