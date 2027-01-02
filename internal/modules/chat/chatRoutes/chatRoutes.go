package chatRoutes

import (
	"VartalapService/internal/infrastructure/middleware/auth/jwts"
	chatHandler "VartalapService/internal/modules/chat/chatHandler"

	"github.com/gin-gonic/gin"
)

func ChatRoutes(router gin.IRoutes, wsHandler *chatHandler.WSHandler, jwtValidator *jwts.JWTValidator) {
	authMiddleware := jwts.JWTAuthMiddleware(jwtValidator)
	// /ws handles its own authentication via single-use ticket (browsers) or Bearer header.
	router.GET("/ws", wsHandler.HandleWebSocket)
	router.POST("/api/ws/ticket", authMiddleware, wsHandler.IssueWebSocketTicket)
	router.GET("/api/messages/:peerUserId", authMiddleware, wsHandler.GetMessageHistory)
	router.GET("/getUserContacts", authMiddleware, wsHandler.GetContactDetails)
	router.GET("/getusercontact", authMiddleware, wsHandler.GetContactDetails)
	router.POST("/savecontacts", authMiddleware, wsHandler.SaveContactDetails)
	router.POST("/api/contacts/:contactId/start-talking", authMiddleware, wsHandler.StartTalking)
	router.PATCH("/startConversation", authMiddleware, wsHandler.SaveContactDetails)
	router.POST("/chatprofile", authMiddleware, wsHandler.SaveChatProfile)
}
