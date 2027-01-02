package repository

import (
	"VartalapService/internal/constants"
	"VartalapService/internal/model"
	"context"
	"errors"

	"gorm.io/gorm"
)

// MessageStore abstracts message persistence so MessageService can be tested with fakes.
type MessageStore interface {
	Save(ctx context.Context, msg *model.Message) error
	GetBySenderAndClientMsgID(ctx context.Context, senderID string, clientMsgID string) (*model.Message, error)
	GetConversationMessages(ctx context.Context, conversationID string, beforeID uint, limit int) ([]model.Message, error)
	UpdateStatusForReceiver(ctx context.Context, messageID uint, receiverID string, newStatus string) (*model.Message, bool, error)
}

type MessageRepository struct {
	db *gorm.DB
}

func NewMessageRepository(db *gorm.DB) MessageStore {
	return &MessageRepository{db: db}
}

// Save persists a new message to MySQL. Returns ErrDuplicateEntry on a duplicate client_msg_id.
func (r *MessageRepository) Save(ctx context.Context, msg *model.Message) error {
	if err := r.db.WithContext(ctx).Create(msg).Error; err != nil {
		if isDuplicateKeyError(err) {
			return ErrDuplicateEntry
		}
		return err
	}
	return nil
}

// GetBySenderAndClientMsgID returns an existing message matching the sender's idempotency key.
func (r *MessageRepository) GetBySenderAndClientMsgID(ctx context.Context, senderID string, clientMsgID string) (*model.Message, error) {
	var msg model.Message
	err := r.db.WithContext(ctx).
		Where("sender_id = ? AND client_msg_id = ?", senderID, clientMsgID).
		First(&msg).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &msg, nil
}

// GetConversationMessages fetches messages in a conversation ordered newest first (id DESC)
// using cursor pagination on beforeID.
func (r *MessageRepository) GetConversationMessages(ctx context.Context, conversationID string, beforeID uint, limit int) ([]model.Message, error) {
	query := r.db.WithContext(ctx).
		Where("conversation_id = ?", conversationID)

	if beforeID > 0 {
		query = query.Where("id < ?", beforeID)
	}

	var messages []model.Message
	err := query.
		Order("id DESC").
		Limit(limit).
		Find(&messages).Error
	if err != nil {
		return nil, err
	}
	return messages, nil
}

// UpdateStatusForReceiver transitions a message's status forward only (sent -> delivered -> read)
// and ensures only the message's receiver can acknowledge delivery or read state.
func (r *MessageRepository) UpdateStatusForReceiver(ctx context.Context, messageID uint, receiverID string, newStatus string) (*model.Message, bool, error) {
	var msg model.Message
	err := r.db.WithContext(ctx).
		Where("id = ? AND receiver_id = ?", messageID, receiverID).
		First(&msg).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}

	if !isForwardStatusTransition(msg.Status, newStatus) {
		return &msg, false, nil
	}

	result := r.db.WithContext(ctx).
		Model(&model.Message{}).
		Where("id = ? AND receiver_id = ? AND status = ?", messageID, receiverID, msg.Status).
		Update("status", newStatus)
	if result.Error != nil {
		return nil, false, result.Error
	}
	if result.RowsAffected == 0 {
		return &msg, false, nil
	}

	msg.Status = newStatus
	return &msg, true, nil
}

func isForwardStatusTransition(current string, next string) bool {
	return statusRank(next) > statusRank(current)
}

func statusRank(status string) int {
	switch status {
	case constants.MessageStatusSent:
		return 1
	case constants.MessageStatusDelivered:
		return 2
	case constants.MessageStatusRead:
		return 3
	default:
		return 0
	}
}
