package main

import (
	"VartalapService/internal/config"
	"VartalapService/internal/dependencyInjection"
	"VartalapService/internal/infrastructure/database"
	chatRoutes "VartalapService/internal/modules/chat/chatRoutes"
	"VartalapService/internal/modules/user/routes"
	"fmt"
	"log"

	"github.com/gin-gonic/gin"
)

func main() {
	// Load application configuration
	cfg, err := config.LoadConfig()
	if err != nil {
		log.Fatalf("Startup failed: %v", err)
	}
	// Initialize database connection
	db, err := database.LoadDatabase(cfg)
	if err != nil {
		log.Fatalf("Database startup failed: %v", err)
	}
	// Initialize Gin server
	router := gin.Default()

	// Initialize User module dependencies
	userHandler := dependencyInjection.InitializeUserModule(db)
	// Register User API routes
	routes.UserRoutes(router, userHandler)

	// Initialize & Register Chat WebSocket routes

	wsHandler := dependencyInjection.InitializeChatModule(db)
	chatRoutes.ChatRoutes(router, wsHandler)

	// Start HTTP server
	log.Println("Server starting on port ", cfg.Server.Port)
	address := fmt.Sprintf(":%d", cfg.Server.Port)
	err = router.Run(address)
	if err != nil {
		log.Fatalf("Server startup failed: %v", err)
	}
}
