package chatRoutes

import (
	"VartalapService/internal/infrastructure/middleware/auth/jwts"
	chatHandler "VartalapService/internal/modules/chat/chatHandler"

	"github.com/gin-gonic/gin"
)

func ChatRoutes(router gin.IRoutes, wsHandler *chatHandler.WSHandler, jwtValidator *jwts.JWTValidator) {
	router.GET("/ws", jwts.JWTAuthMiddleware(jwtValidator), wsHandler.HandleWebSocket)
}
