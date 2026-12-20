package chatRoutes

import (
	chatHandler "VartalapService/internal/modules/chat/chatHandler"

	"github.com/gin-gonic/gin"
)

func ChatRoutes(router *gin.Engine, wsHandler *chatHandler.WSHandler) {
	router.GET("/ws", wsHandler.HandleWebSocket)
}
