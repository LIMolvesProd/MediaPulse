package main

import (
	"log"
	"os"

	"mediapulse/services/payments/internal/adapters/postgres"
	"mediapulse/services/payments/internal/config"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	if err := postgres.RunMigrations(cfg.DatabaseURL); err != nil {
		log.Fatalf("migrate: %v", err)
	}

	log.Println("migrations applied")
	os.Exit(0)
}