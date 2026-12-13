package main

import (
	"VartalapService/internal/config"
	"VartalapService/internal/infrastructure/database"
	"log"
)

func main() {
	cfg, err := config.LoadConfig()
	if err != nil {
		log.Fatalf("Startup failed: %v", err)
	}
	if _, err := database.LoadDatabase(cfg); err != nil {
		log.Fatalf("Database startup failed: %v", err)
	}
	log.Println("Database connected and migrated successfully")

}
