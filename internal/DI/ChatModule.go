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

func InitializeChatModuleAndItsRoutes(cfg *config.Config, router *gin.Engine, db *gorm.DB, allowedOrigins map[string]struct{}) (*ws.Hub, error) {
	deps, err := SetUpDepndencies(cfg, db)
	if err != nil {
		return nil, err
	}
	ticketStore := ws.NewTicketStore(ws.DefaultTicketTTL)
	msgService := chatService.NewMessageService(deps)
	contactService := chatService.NewContactService(deps)
	chatProfileService := chatService.NewChatProfileService(deps)
	wsHandler := chatHandler.NewWSHandler(
		deps.Hub,
		ticketStore,
		deps.JwtValidator,
		allowedOrigins,
		msgService,
		contactService,
		chatProfileService,
	)
	chatRoutes.ChatRoutes(router, wsHandler, deps.JwtValidator)
	return deps.Hub, nil
}

func SetUpDepndencies(cfg *config.Config, db *gorm.DB) (*chatService.MessageServiceDependencies, error) {
	validator, err := jwts.NewJWTValidator(cfg)
	if err != nil {
		return nil, err
	}
	return &chatService.MessageServiceDependencies{
		ContactRepository:     chatRepo.NewContactRepository(db),
		ChatProfileRepository: chatRepo.NewChatProfileRepository(db),
		MessageRepo:           chatRepo.NewMessageRepository(db),
		Hub:                   ws.NewHub(),
		UserServiceConnector:  userService.NewUserServiceConnector(cfg),
		JwtValidator:          validator,
	}, nil
}
