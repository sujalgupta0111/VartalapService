package DI

import (
	"VartalapService/internal/config"
	"VartalapService/internal/connector/userService"
	"VartalapService/internal/infrastructure/middleware/auth/jwts"
	chatHandler "VartalapService/internal/modules/chat/chatHandler"
	"VartalapService/internal/modules/chat/chatRoutes"
	chatRepo "VartalapService/internal/modules/chat/repository"
	chatService "VartalapService/internal/modules/chat/service"
	"VartalapService/internal/modules/chat/ws"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func InitializeChatModuleAndItsRoutes(cfg *config.Config, router *gin.Engine, db *gorm.DB) {
	deps := SetUpDepndencies(cfg, db)
	msgService := chatService.NewMessageService(deps)
	wsHandler := chatHandler.NewWSHandler(deps.Hub, msgService)
	chatRoutes.ChatRoutes(router, wsHandler, deps.JwtValidator)
}

func SetUpDepndencies(cfg *config.Config, db *gorm.DB) *chatService.MessageServiceDependencies {
	validator, err := jwts.NewJWTValidator(cfg)
	if err != nil {
		return nil
	}
	return &chatService.MessageServiceDependencies{
		Repo:                 chatRepo.NewMessageRepository(db),
		Hub:                  ws.NewHub(),
		UserServiceConnector: userService.NewUserServiceConnector(cfg),
		JwtValidator:         validator,
	}

}
