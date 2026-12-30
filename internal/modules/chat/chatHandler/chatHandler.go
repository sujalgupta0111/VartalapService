package chatHandler

import (
	"VartalapService/internal/modules/chat/service"
	"VartalapService/internal/modules/chat/ws"
	"log"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin: func(r *http.Request) bool {
		return true
	},
}

type WSHandler struct {
	hub            *ws.Hub
	messageService *service.MessageService
}

func NewWSHandler(hub *ws.Hub, messageService *service.MessageService) *WSHandler {
	return &WSHandler{
		hub:            hub,
		messageService: messageService,
	}
}

func (h *WSHandler) HandleWebSocket(c *gin.Context) {
	//userIDa, exists := c.Get("userId")
	//if !exists || userIDa == "" {
	//	c.JSON(http.StatusUnauthorized, gin.H{"message": "User ID not found in access token"})
	//	return
	//}

	userID := c.Query("user_id")

	if userID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "user_id query parameter is required"})
		return
	}

	conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		log.Printf("WebSocket upgrade failed for user %s: %v", userID, err)
		return
	}

	client := ws.NewClient(userID, conn, h.hub, h.messageService.HandleIncomingMessage)
	h.hub.Register(client)

	go client.WritePump()
	go client.ReadPump()
}
