package service

import (
	"VartalapService/internal/connector/userService"
	"VartalapService/internal/dtos/request"
	"VartalapService/internal/infrastructure/middleware/auth/jwts"
	"VartalapService/internal/model"
	"VartalapService/internal/modules/chat/repository"
	"VartalapService/internal/modules/chat/ws"
	"context"
	"encoding/json"
	"log"
	"strings"
	"time"
)

type MessageServiceDependencies struct {
	Repo                 *repository.MessageRepository
	Hub                  *ws.Hub
	UserServiceConnector *userService.UserServiceConnector
	JwtValidator         *jwts.JWTValidator
}

type MessageService struct {
	repo                 *repository.MessageRepository
	hub                  *ws.Hub
	userServiceConnector *userService.UserServiceConnector
}

func NewMessageService(
	dependencies *MessageServiceDependencies,
) *MessageService {
	return &MessageService{
		repo:                 dependencies.Repo,
		hub:                  dependencies.Hub,
		userServiceConnector: dependencies.UserServiceConnector,
	}
}

// HandleIncomingMessage WebSocket se aaye raw message ko process, save aur route karta hai
func (s *MessageService) HandleIncomingMessage(senderID string, rawPayload []byte) {
	var req request.IncomingMessageDTO
	if err := json.Unmarshal(rawPayload, &req); err != nil {
		log.Printf("Invalid JSON from user %s: %v", senderID, err)
		s.sendError(senderID, "invalid JSON format")
		return
	}

	req.ReceiverID = strings.TrimSpace(req.ReceiverID)
	req.Content = strings.TrimSpace(req.Content)

	if req.ReceiverID == "" || req.Content == "" {
		s.sendError(senderID, "receiver_id and content are required")
		return
	}

	// 1. Message model banao aur MySQL mein save karo
	msg := &model.Message{
		SenderID:   senderID,
		ReceiverID: req.ReceiverID,
		Content:    req.Content,
		Status:     "sent",
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := s.repo.Save(ctx, msg); err != nil {
		log.Printf("Failed to save message from %s to %s: %v", senderID, req.ReceiverID, err)
		s.sendError(senderID, "failed to save message")
		return
	}

	// 2. Outgoing DTO prepare karo
	resp := request.OutgoingMessageDTO{
		ID:         msg.ID,
		SenderID:   msg.SenderID,
		ReceiverID: msg.ReceiverID,
		Content:    msg.Content,
		Status:     msg.Status,
		CreatedAt:  msg.CreatedAt,
	}

	payload, err := json.Marshal(resp)
	if err != nil {
		log.Printf("Failed to marshal outgoing message: %v", err)
		return
	}

	// 3. Receiver ko deliver karo (agar online hai toh turant milega; offline hai toh DB mein already saved hai)
	s.hub.SendToUser(req.ReceiverID, payload)

	// 4. Sender ke sabhi devices par bhi sync karo (agar self-message nahi hai)
	if req.ReceiverID != senderID {
		s.hub.SendToUser(senderID, payload)
	}
}

func (s *MessageService) sendError(userID string, errMsg string) {
	errPayload, _ := json.Marshal(map[string]string{"error": errMsg})
	s.hub.SendToUser(userID, errPayload)
}
