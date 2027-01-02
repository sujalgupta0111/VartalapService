package model

import (
	"VartalapService/internal/constants"
	"time"
)

type Message struct {
	ID             uint      `gorm:"primaryKey;autoIncrement" json:"id"`
	ConversationID string    `gorm:"type:varchar(130);not null;index:idx_conversation_id,priority:1" json:"conversation_id"`
	ClientMsgID    *string   `gorm:"type:varchar(64);uniqueIndex:idx_sender_client_msg,priority:2" json:"client_msg_id,omitempty"`
	SenderID       string    `gorm:"type:varchar(64);not null;index;uniqueIndex:idx_sender_client_msg,priority:1" json:"sender_id"`
	ReceiverID     string    `gorm:"type:varchar(64);not null;index:idx_receiver_status,priority:1" json:"receiver_id"`
	Content        string    `gorm:"type:text;not null" json:"content"`
	Status         string    `gorm:"type:varchar(20);not null;default:'sent';index:idx_receiver_status,priority:2" json:"status"`
	CreatedAt      time.Time `gorm:"autoCreateTime;index" json:"created_at"`
}

func (Message) TableName() string {
	return constants.MESSAGE_TABLE_NAME
}

// BuildConversationID returns a deterministic, order-independent key for a pair of users.
func BuildConversationID(userA string, userB string) string {
	if userA <= userB {
		return userA + ":" + userB
	}
	return userB + ":" + userA
}
