package main

import (
	"context"
	"log"

	"oat431/deerngo-bot/internal/config"
	"oat431/deerngo-bot/internal/database"
	"oat431/deerngo-bot/internal/handler"
	"oat431/deerngo-bot/internal/repository"
	"oat431/deerngo-bot/internal/server"
	"oat431/deerngo-bot/internal/service"
)

func main() {
	cfg := config.Load()

	db, err := database.Open(context.Background(), cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("open database: %v", err)
	}
	defer db.Close()

	subscriberRepository := repository.NewSubscriberRepository(db)
	subscriberService := service.NewSubscriberService(subscriberRepository)
	subscriberHandler := handler.NewSubscriberHandler(subscriberService)
	app := server.New(cfg, server.Dependencies{
		SubscriberHandler: subscriberHandler.Create,
	})

	log.Printf("deerngo-bot listening on :%s", cfg.Port)
	if err := app.Listen(":" + cfg.Port); err != nil {
		log.Fatalf("server stopped: %v", err)
	}
}
