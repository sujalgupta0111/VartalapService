package DI

import (
	chatHandler "VartalapService/internal/modules/chat/chatHandler"
	"VartalapService/internal/modules/chat/chatRoutes"
	chatRepo "VartalapService/internal/modules/chat/repository"
	chatService "VartalapService/internal/modules/chat/service"
	"VartalapService/internal/modules/chat/ws"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func InitializeChatModuleAndItsRoutes(router *gin.Engine, db *gorm.DB) {
	hub := ws.NewHub()
	msgRepo := chatRepo.NewMessageRepository(db)
	msgService := chatService.NewMessageService(msgRepo, hub)
	wsHandler := chatHandler.NewWSHandler(hub, msgService)
	chatRoutes.ChatRoutes(router, wsHandler)
}
