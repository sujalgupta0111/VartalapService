package dependencyInjection

import (
	chatHandler "VartalapService/internal/modules/chat/chatHandler"
	chatRepo "VartalapService/internal/modules/chat/repository"
	chatService "VartalapService/internal/modules/chat/service"
	"VartalapService/internal/modules/chat/ws"

	"gorm.io/gorm"
)

func InitializeChatModule(db *gorm.DB) *chatHandler.WSHandler {
	hub := ws.NewHub()
	msgRepo := chatRepo.NewMessageRepository(db)
	msgService := chatService.NewMessageService(msgRepo, hub)
	wsHandler := chatHandler.NewWSHandler(hub, msgService)
	return wsHandler
}
