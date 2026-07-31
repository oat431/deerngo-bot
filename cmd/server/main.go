package main

import (
	"log"

	"oat431/deerngo-bot/internal/config"
	"oat431/deerngo-bot/internal/server"
)

func main() {
	cfg := config.Load()
	app := server.New(cfg)

	log.Printf("deerngo-bot listening on :%s", cfg.Port)
	if err := app.Listen(":" + cfg.Port); err != nil {
		log.Fatalf("server stopped: %v", err)
	}
}
