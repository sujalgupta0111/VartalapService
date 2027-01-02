package main

import (
	"VartalapService/internal/DI"
	"VartalapService/internal/config"
	"VartalapService/internal/infrastructure/database"
	"log"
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

	if err := DI.StartServerAndInitializeDI(cfg, db); err != nil {
		log.Fatalf("Server stopped with error: %v", err)
	}

}
