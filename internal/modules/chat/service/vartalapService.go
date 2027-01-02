package service

import (
	"VartalapService/internal/connector/userService"
	"VartalapService/internal/constants"
	"VartalapService/internal/dtos/request"
	"VartalapService/internal/dtos/response"
	"VartalapService/internal/infrastructure/middleware/auth/jwts"
	"VartalapService/internal/model"
	"VartalapService/internal/modules/chat/repository"
	"VartalapService/internal/modules/chat/ws"
	"context"
	"encoding/json"
	"errors"
	"log"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	maxMessageContentChars = 4000
	defaultHistoryLimit    = 50
	maxHistoryLimit        = 100
	dbOperationTimeout     = 5 * time.Second
)

var (
	ErrInvalidMessageInput = errors.New("invalid message input")
)

type MessageServiceDependencies struct {
	MessageRepo           repository.MessageStore
	ContactRepository     repository.ContactStore
	ChatProfileRepository repository.ChatProfileStore
	Hub                   *ws.Hub
	UserServiceConnector  *userService.UserServiceConnector
	JwtValidator          *jwts.JWTValidator
}

type MessageService struct {
	repo                 repository.MessageStore
	contactRepo          repository.ContactStore
	hub                  *ws.Hub
	userServiceConnector *userService.UserServiceConnector
}

func NewMessageService(dependencies *MessageServiceDependencies) *MessageService {
	return &MessageService{
		repo:                 dependencies.MessageRepo,
		contactRepo:          dependencies.ContactRepository,
		hub:                  dependencies.Hub,
		userServiceConnector: dependencies.UserServiceConnector,
	}
}

// HandleIncomingMessage routes a typed WebSocket event sent by client.
func (s *MessageService) HandleIncomingMessage(client *ws.Client, rawPayload []byte) {
	var event request.WSEvent
	if err := json.Unmarshal(rawPayload, &event); err != nil {
		log.Printf("Invalid JSON event | UserID: %s | ConnID: %s | Err: %v", client.UserID, client.ConnID, err)
		s.sendError(client, "invalid JSON format")
		return
	}

	switch strings.TrimSpace(event.Type) {
	case constants.WSEventMessageSend:
		s.handleSendMessage(client, event.ClientMsgID, event.Data)
	case constants.WSEventMessageDelivered:
		s.handleStatusUpdate(client, event.Data, constants.MessageStatusDelivered)
	case constants.WSEventMessageRead:
		s.handleStatusUpdate(client, event.Data, constants.MessageStatusRead)
	default:
		s.sendError(client, "unsupported event type")
	}
}

func (s *MessageService) handleSendMessage(client *ws.Client, rawClientMsgID string, data json.RawMessage) {
	var req request.IncomingMessageDTO
	if err := json.Unmarshal(data, &req); err != nil {
		s.sendError(client, "invalid message payload")
		return
	}

	senderID := client.UserID
	receiverID := strings.TrimSpace(req.ReceiverID)
	content := strings.TrimSpace(req.Content)
	clientMsgID := strings.TrimSpace(rawClientMsgID)

	if receiverID == "" || content == "" {
		s.sendError(client, "receiver_id and content are required")
		return
	}
	if utf8.RuneCountInString(content) > maxMessageContentChars {
		s.sendError(client, "message exceeds maximum allowed length")
		return
	}
	if len(clientMsgID) > 64 {
		s.sendError(client, "client_msg_id must be 64 characters or fewer")
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), dbOperationTimeout)
	defer cancel()

	// Verify contact relationship and block state for two distinct users.
	if receiverID != senderID {
		if errMsg := s.checkMessagingAllowed(ctx, senderID, receiverID); errMsg != "" {
			s.sendError(client, errMsg)
			return
		}
	}

	// Idempotency: return the already-persisted message if the client retried with the same client_msg_id.
	if clientMsgID != "" {
		existing, err := s.repo.GetBySenderAndClientMsgID(ctx, senderID, clientMsgID)
		if err != nil {
			log.Printf("Failed idempotency lookup | UserID: %s | Err: %v", senderID, err)
			s.sendError(client, "failed to save message")
			return
		}
		if existing != nil {
			s.emitMessageToClient(client, existing)
			return
		}
	}

	var clientMsgIDPtr *string
	if clientMsgID != "" {
		clientMsgIDPtr = &clientMsgID
	}

	msg := &model.Message{
		ConversationID: model.BuildConversationID(senderID, receiverID),
		ClientMsgID:    clientMsgIDPtr,
		SenderID:       senderID,
		ReceiverID:     receiverID,
		Content:        content,
		Status:         constants.MessageStatusSent,
	}

	if err := s.repo.Save(ctx, msg); err != nil {
		if errors.Is(err, repository.ErrDuplicateEntry) && clientMsgID != "" {
			existing, lookupErr := s.repo.GetBySenderAndClientMsgID(ctx, senderID, clientMsgID)
			if lookupErr == nil && existing != nil {
				s.emitMessageToClient(client, existing)
				return
			}
		}
		log.Printf("Failed to save message from %s to %s: %v", senderID, receiverID, err)
		s.sendError(client, "failed to save message")
		return
	}

	payload, err := marshalMessageEvent(msg)
	if err != nil {
		log.Printf("Failed to marshal outgoing message: %v", err)
		return
	}

	// Deliver to all online devices of the receiver; offline receivers fetch via history endpoint.
	s.hub.SendToUser(receiverID, payload)

	// Sync to all devices of the sender (skip duplicate send for self-messages).
	if receiverID != senderID {
		s.hub.SendToUser(senderID, payload)
	}
}

func (s *MessageService) handleStatusUpdate(client *ws.Client, data json.RawMessage, targetStatus string) {
	var req request.MessageStatusUpdateDTO
	if err := json.Unmarshal(data, &req); err != nil {
		s.sendError(client, "invalid status update payload")
		return
	}
	if req.MessageID == 0 {
		s.sendError(client, "message_id is required")
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), dbOperationTimeout)
	defer cancel()

	updatedMsg, changed, err := s.repo.UpdateStatusForReceiver(ctx, req.MessageID, client.UserID, targetStatus)
	if err != nil {
		log.Printf("Failed to update message status | MsgID: %d | UserID: %s | Err: %v", req.MessageID, client.UserID, err)
		s.sendError(client, "failed to update message status")
		return
	}
	if !changed || updatedMsg == nil {
		return
	}

	statusData, err := json.Marshal(request.MessageStatusEventDTO{
		MessageID:      updatedMsg.ID,
		ConversationID: updatedMsg.ConversationID,
		Status:         updatedMsg.Status,
	})
	if err != nil {
		return
	}
	payload, err := json.Marshal(request.WSEvent{
		Type: constants.WSEventMessageStatus,
		Data: statusData,
	})
	if err != nil {
		return
	}

	s.hub.SendToUser(updatedMsg.SenderID, payload)
}

func (s *MessageService) checkMessagingAllowed(ctx context.Context, senderID string, receiverID string) string {
	if s.contactRepo == nil {
		return ""
	}

	senderContact, err := s.contactRepo.GetByUserAndContact(ctx, senderID, receiverID)
	if err != nil {
		log.Printf("Failed to load sender contact (%s -> %s): %v", senderID, receiverID, err)
		return "unable to verify contact relationship"
	}

	receiverContact, err := s.contactRepo.GetByUserAndContact(ctx, receiverID, senderID)
	if err != nil {
		log.Printf("Failed to load receiver contact (%s -> %s): %v", receiverID, senderID, err)
		return "unable to verify contact relationship"
	}

	if senderContact == nil && receiverContact == nil {
		return "you can only message users in your contacts"
	}
	if (senderContact != nil && senderContact.IsBlocked) || (receiverContact != nil && receiverContact.IsBlocked) {
		return "messaging is blocked between these users"
	}
	return ""
}

// GetConversationHistory returns cursor-paginated messages between ownerUserID and peerUserID,
// ordered oldest to newest for display.
func (s *MessageService) GetConversationHistory(
	ctx context.Context,
	ownerUserID string,
	peerUserID string,
	beforeID uint,
	limit int,
) (*response.MessageHistoryResponse, error) {
	ownerUserID = strings.TrimSpace(ownerUserID)
	peerUserID = strings.TrimSpace(peerUserID)
	if ownerUserID == "" || peerUserID == "" {
		return nil, ErrInvalidMessageInput
	}

	if limit <= 0 {
		limit = defaultHistoryLimit
	}
	if limit > maxHistoryLimit {
		limit = maxHistoryLimit
	}

	conversationID := model.BuildConversationID(ownerUserID, peerUserID)
	// Request one extra row to determine whether older pages exist.
	rows, err := s.repo.GetConversationMessages(ctx, conversationID, beforeID, limit+1)
	if err != nil {
		return nil, err
	}

	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}

	// Reverse from id DESC to chronological (oldest -> newest).
	messages := make([]request.OutgoingMessageDTO, len(rows))
	for i := range rows {
		messages[len(rows)-1-i] = toOutgoingMessageDTO(&rows[i])
	}

	var nextBefore uint
	if hasMore && len(messages) > 0 {
		nextBefore = messages[0].ID
	}

	return &response.MessageHistoryResponse{
		Messages:   messages,
		HasMore:    hasMore,
		NextBefore: nextBefore,
	}, nil
}

func (s *MessageService) emitMessageToClient(client *ws.Client, msg *model.Message) {
	payload, err := marshalMessageEvent(msg)
	if err != nil {
		log.Printf("Failed to marshal duplicate message response: %v", err)
		return
	}
	s.hub.SendToClient(client, payload)
}

func (s *MessageService) sendError(client *ws.Client, errMsg string) {
	data, err := json.Marshal(request.WSErrorDTO{Message: errMsg})
	if err != nil {
		return
	}
	payload, err := json.Marshal(request.WSEvent{
		Type: constants.WSEventError,
		Data: data,
	})
	if err != nil {
		return
	}
	s.hub.SendToClient(client, payload)
}

func marshalMessageEvent(msg *model.Message) ([]byte, error) {
	dto := toOutgoingMessageDTO(msg)
	data, err := json.Marshal(dto)
	if err != nil {
		return nil, err
	}
	return json.Marshal(request.WSEvent{
		Type:        constants.WSEventMessageNew,
		ClientMsgID: dto.ClientMsgID,
		Data:        data,
	})
}

func toOutgoingMessageDTO(msg *model.Message) request.OutgoingMessageDTO {
	var clientMsgID string
	if msg.ClientMsgID != nil {
		clientMsgID = *msg.ClientMsgID
	}
	return request.OutgoingMessageDTO{
		ID:             msg.ID,
		ConversationID: msg.ConversationID,
		ClientMsgID:    clientMsgID,
		SenderID:       msg.SenderID,
		ReceiverID:     msg.ReceiverID,
		Content:        msg.Content,
		Status:         msg.Status,
		CreatedAt:      msg.CreatedAt,
	}
}
