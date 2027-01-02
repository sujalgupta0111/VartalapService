package request

import (
	"encoding/json"
	"time"
)

// WSEvent is the standard envelope for incoming and outgoing WebSocket messages.
type WSEvent struct {
	Type        string          `json:"type"`
	ClientMsgID string          `json:"client_msg_id,omitempty"`
	Data        json.RawMessage `json:"data,omitempty"`
}

// IncomingMessageDTO represents a chat message payload sent by a client.
type IncomingMessageDTO struct {
	ReceiverID string `json:"receiver_id"`
	Content    string `json:"content"`
}

// MessageStatusUpdateDTO represents a delivery or read receipt sent by a client.
type MessageStatusUpdateDTO struct {
	MessageID uint   `json:"message_id"`
	SenderID  string `json:"sender_id"`
}

// OutgoingMessageDTO represents a persisted chat message sent to clients.
type OutgoingMessageDTO struct {
	ID             uint      `json:"id"`
	ConversationID string    `json:"conversation_id"`
	ClientMsgID    string    `json:"client_msg_id,omitempty"`
	SenderID       string    `json:"sender_id"`
	ReceiverID     string    `json:"receiver_id"`
	Content        string    `json:"content"`
	Status         string    `json:"status"`
	CreatedAt      time.Time `json:"created_at"`
}

// MessageStatusEventDTO notifies a sender when their message is delivered or read.
type MessageStatusEventDTO struct {
	MessageID      uint   `json:"message_id"`
	ConversationID string `json:"conversation_id"`
	Status         string `json:"status"`
}

// WSErrorDTO represents an error sent back to the originating WebSocket connection.
type WSErrorDTO struct {
	Message string `json:"message"`
}
