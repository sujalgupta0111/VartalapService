package DI

import (
	"VartalapService/internal/config"
	"fmt"
	"log"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func StartServerAndInitializeDI(cfg *config.Config, db *gorm.DB) error {
	router := gin.Default()
	// Initialize & Register Chat WebSocket routes
	InitializeChatModuleAndItsRoutes(cfg, router, db)

	// Start HTTP server
	log.Println("Server starting on port ", cfg.Server.Port)
	address := fmt.Sprintf(":%d", cfg.Server.Port)
	err := router.Run(address)
	if err != nil {
		log.Fatalf("Server startup failed: %v", err)
		return err
	}
	return nil

}
