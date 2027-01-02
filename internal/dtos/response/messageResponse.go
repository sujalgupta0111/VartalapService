package response

import (
	"VartalapService/internal/dtos/request"
	"time"
)

// WSTicketResponse is returned by POST /api/ws/ticket for browser WebSocket authentication.
type WSTicketResponse struct {
	Ticket    string    `json:"ticket"`
	ExpiresAt time.Time `json:"expiresAt"`
}

// MessageHistoryResponse is returned by GET /api/messages/:peerUserId.
type MessageHistoryResponse struct {
	Messages   []request.OutgoingMessageDTO `json:"messages"`
	HasMore    bool                         `json:"hasMore"`
	NextBefore uint                         `json:"nextBefore,omitempty"`
}
