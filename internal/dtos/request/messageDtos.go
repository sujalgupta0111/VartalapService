package request

import "time"

// IncomingMessageDTO: Client se aane wala JSON payload
type IncomingMessageDTO struct {
	ReceiverID string `json:"receiver_id"`
	Content    string `json:"content"`
}

// OutgoingMessageDTO: Server se client ko bheja jane wala JSON payload
type OutgoingMessageDTO struct {
	ID         uint      `json:"id"`
	SenderID   string    `json:"sender_id"`
	ReceiverID string    `json:"receiver_id"`
	Content    string    `json:"content"`
	Status     string    `json:"status"`
	CreatedAt  time.Time `json:"created_at"`
}
