package chatHandler

import (
	"VartalapService/internal/constants"
	"VartalapService/internal/dtos/request"
	"VartalapService/internal/dtos/response"
	"VartalapService/internal/infrastructure/middleware/auth/jwts"
	"VartalapService/internal/modules/chat/service"
	"VartalapService/internal/modules/chat/ws"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

type WSHandler struct {
	hub                *ws.Hub
	ticketStore        *ws.TicketStore
	jwtValidator       *jwts.JWTValidator
	upgrader           websocket.Upgrader
	messageService     *service.MessageService
	contactService     *service.ContactService
	chatProfileService *service.ChatProfileService
}

func NewWSHandler(
	hub *ws.Hub,
	ticketStore *ws.TicketStore,
	jwtValidator *jwts.JWTValidator,
	allowedOrigins map[string]struct{},
	messageService *service.MessageService,
	contactService *service.ContactService,
	chatProfileService *service.ChatProfileService,
) *WSHandler {
	return &WSHandler{
		hub:          hub,
		ticketStore:  ticketStore,
		jwtValidator: jwtValidator,
		upgrader: websocket.Upgrader{
			ReadBufferSize:  1024,
			WriteBufferSize: 1024,
			CheckOrigin: func(r *http.Request) bool {
				origin := strings.TrimRight(r.Header.Get("Origin"), "/")
				// Allow non-browser clients that omit Origin; enforce allowlist for browsers.
				if origin == "" {
					return true
				}
				_, ok := allowedOrigins[origin]
				return ok
			},
		},
		messageService:     messageService,
		contactService:     contactService,
		chatProfileService: chatProfileService,
	}
}

// IssueWebSocketTicket mints a short-lived, single-use ticket for browser WebSocket connections.
func (h *WSHandler) IssueWebSocketTicket(c *gin.Context) {
	userID, ok := getUserIDFromContext(c)
	if !ok {
		return
	}

	var tokenExpiresAt time.Time
	if rawExp, exists := c.Get("tokenExpiresAt"); exists {
		if exp, valid := rawExp.(time.Time); valid {
			tokenExpiresAt = exp
		}
	}

	ticket, expiresAt, err := h.ticketStore.Issue(userID, tokenExpiresAt)
	if err != nil {
		log.Printf("Failed to issue WebSocket ticket for user %s: %v", userID, err)
		c.JSON(http.StatusInternalServerError, gin.H{"message": "failed to issue websocket ticket"})
		return
	}

	c.JSON(http.StatusOK, response.APIResponse[response.WSTicketResponse]{
		Success: true,
		Message: "WebSocket ticket issued",
		Data: response.WSTicketResponse{
			Ticket:    ticket,
			ExpiresAt: expiresAt,
		},
	})
}

// HandleWebSocket upgrades an authenticated connection using either a one-time ?ticket=...
// (for browsers) or an Authorization: Bearer <token> header (for non-browser clients).
func (h *WSHandler) HandleWebSocket(c *gin.Context) {
	userID, tokenExpiresAt, err := h.authenticateWebSocket(c)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"message": err.Error()})
		return
	}

	conn, err := h.upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		log.Printf("WebSocket upgrade failed for user %s: %v", userID, err)
		return
	}

	client := ws.NewClient(userID, conn, h.hub, tokenExpiresAt, h.messageService.HandleIncomingMessage)
	h.hub.Register(client)
	client.Start()
}

func (h *WSHandler) authenticateWebSocket(c *gin.Context) (string, time.Time, error) {
	if ticket := strings.TrimSpace(c.Query("ticket")); ticket != "" {
		return h.ticketStore.Consume(ticket)
	}

	// Fallback for non-browser clients sending an Authorization header.
	authHeader := c.GetHeader("Authorization")
	if authHeader == "" {
		return "", time.Time{}, errors.New("missing websocket ticket or authorization header")
	}
	if !strings.HasPrefix(authHeader, constants.BearerPrefix) {
		return "", time.Time{}, errors.New("invalid authorization header")
	}
	tokenString := strings.TrimSpace(strings.TrimPrefix(authHeader, constants.BearerPrefix))
	if tokenString == "" {
		return "", time.Time{}, errors.New("access token is missing")
	}

	claims, err := h.jwtValidator.ValidateAccessToken(tokenString)
	if err != nil {
		return "", time.Time{}, errors.New("invalid or expired access token")
	}

	var tokenExpiresAt time.Time
	if claims.ExpiresAt != nil {
		tokenExpiresAt = claims.ExpiresAt.Time
	}
	return strings.TrimSpace(claims.UserID), tokenExpiresAt, nil
}

// GetMessageHistory returns cursor-paginated chat history between the authenticated user
// and :peerUserId.
func (h *WSHandler) GetMessageHistory(c *gin.Context) {
	userID, ok := getUserIDFromContext(c)
	if !ok {
		return
	}

	peerUserID := strings.TrimSpace(c.Param("peerUserId"))
	if peerUserID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"message": "peerUserId is required"})
		return
	}

	var beforeID uint
	if rawBefore := strings.TrimSpace(c.Query("beforeId")); rawBefore != "" {
		parsed, err := strconv.ParseUint(rawBefore, 10, 64)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"message": "invalid beforeId"})
			return
		}
		beforeID = uint(parsed)
	}

	var limit int
	if rawLimit := strings.TrimSpace(c.Query("limit")); rawLimit != "" {
		parsed, err := strconv.Atoi(rawLimit)
		if err != nil || parsed <= 0 {
			c.JSON(http.StatusBadRequest, gin.H{"message": "invalid limit"})
			return
		}
		limit = parsed
	}

	history, err := h.messageService.GetConversationHistory(c.Request.Context(), userID, peerUserID, beforeID, limit)
	if err != nil {
		if errors.Is(err, service.ErrInvalidMessageInput) {
			c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
			return
		}
		log.Printf("Failed to fetch message history for user %s and peer %s: %v", userID, peerUserID, err)
		c.JSON(http.StatusInternalServerError, gin.H{"message": "failed to fetch message history"})
		return
	}

	c.JSON(http.StatusOK, response.APIResponse[*response.MessageHistoryResponse]{
		Success: true,
		Message: "Message history fetched successfully",
		Data:    history,
	})
}

func (h *WSHandler) GetContactDetails(c *gin.Context) {
	userID, ok := getUserIDFromContext(c)
	if !ok {
		return
	}
	token := c.GetHeader("Authorization")
	contacts, err := h.contactService.GetAllContacts(c.Request.Context(), userID, token)
	if err != nil {
		log.Printf("Failed to fetch contacts for user %s: %v", userID, err)
		writeContactError(c, err, "failed to fetch contacts")
		return
	}

	c.JSON(http.StatusOK, contacts)
}

func (h *WSHandler) SaveContactDetails(c *gin.Context) {
	userID, ok := getUserIDFromContext(c)
	if !ok {
		return
	}

	rawBody, err := io.ReadAll(io.LimitReader(c.Request.Body, 1<<20))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "failed to read request body"})
		return
	}

	trimmedBody := bytes.TrimSpace(rawBody)
	if len(trimmedBody) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "request body is required"})
		return
	}

	token := c.GetHeader("Authorization")

	// Support both a single contact object ({ contactUserId, ... }) and an array ([{ contactUserId, ... }])
	if trimmedBody[0] == '[' {
		var reqs []request.SaveContactRequest
		if err := json.Unmarshal(trimmedBody, &reqs); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body", "details": err.Error()})
			return
		}
		saved, err := h.contactService.SaveContacts(c.Request.Context(), userID, token, reqs)
		if err != nil {
			log.Printf("Failed to save contacts for user %s: %v", userID, err)
			writeContactError(c, err, "failed to save contacts")
			return
		}
		c.JSON(http.StatusCreated, saved)
		return
	}

	var req request.SaveContactRequest
	if err := json.Unmarshal(trimmedBody, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body", "details": err.Error()})
		return
	}

	saved, err := h.contactService.SaveContact(c.Request.Context(), userID, token, req)
	if err != nil {
		log.Printf("Failed to save contact for user %s: %v", userID, err)
		writeContactError(c, err, "failed to save contact")
		return
	}

	c.JSON(http.StatusCreated, saved)
}

func (h *WSHandler) StartTalking(c *gin.Context) {
	userID, ok := getUserIDFromContext(c)
	if !ok {
		return
	}

	rawContactID := strings.TrimSpace(c.Param("contactId"))
	parsedID, err := strconv.ParseUint(rawContactID, 10, 64)
	if err != nil || parsedID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"message": "invalid contactId"})
		return
	}

	token := c.GetHeader("Authorization")
	result, err := h.contactService.StartTalking(c.Request.Context(), userID, uint(parsedID), token)
	if err != nil {
		log.Printf("Failed to start talking for user %s contact %d: %v", userID, parsedID, err)
		writeContactError(c, err, "failed to start conversation")
		return
	}

	c.JSON(http.StatusOK, response.APIResponse[*response.StartTalkingResponse]{
		Success: true,
		Message: "Conversation started successfully",
		Data:    result,
	})
}

func (h *WSHandler) SaveChatProfile(c *gin.Context) {
	userID, ok := getUserIDFromContext(c)
	if !ok {
		return
	}

	var req request.SaveChatProfileRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body", "details": err.Error()})
		return
	}

	profile, err := h.chatProfileService.SaveChatProfile(c.Request.Context(), userID, req)
	if err != nil {
		log.Printf("Failed to save chat profile for user %s: %v", userID, err)
		if errors.Is(err, service.ErrInvalidChatProfileInput) {
			c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"message": "failed to save chat profile"})
		return
	}

	c.JSON(http.StatusOK, profile)
}

func writeContactError(c *gin.Context, err error, fallback string) {
	switch {
	case errors.Is(err, service.ErrSelfContact):
		c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
	case errors.Is(err, service.ErrInvalidContactInput):
		c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
	case errors.Is(err, service.ErrContactForbidden):
		c.JSON(http.StatusForbidden, gin.H{"message": err.Error()})
	case errors.Is(err, service.ErrContactNotFound), errors.Is(err, service.ErrContactProfileNotFound):
		c.JSON(http.StatusNotFound, gin.H{"message": err.Error()})
	case errors.Is(err, service.ErrUserNotFound):
		c.JSON(http.StatusNotFound, gin.H{"message": err.Error()})
	case errors.Is(err, service.ErrDuplicateContact):
		c.JSON(http.StatusConflict, gin.H{"message": err.Error()})
	case errors.Is(err, service.ErrUserServiceFailure):
		c.JSON(http.StatusBadGateway, gin.H{"message": "Unable to verify user with UserService"})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"message": fallback})
	}
}

func getUserIDFromContext(c *gin.Context) (string, bool) {
	rawUserID, exists := c.Get("userId")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"message": "User ID not found in access token"})
		return "", false
	}

	userID, ok := rawUserID.(string)
	if !ok || strings.TrimSpace(userID) == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"message": "User ID not found in access token"})
		return "", false
	}

	return strings.TrimSpace(userID), true
}
