package main

import (
	"log"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/cors"
	"github.com/gofiber/fiber/v2/middleware/helmet"
	"github.com/gofiber/fiber/v2/middleware/logger"
	"github.com/gofiber/fiber/v2/middleware/recover"

	"milkrun-backend/config"
	"milkrun-backend/database"
	"milkrun-backend/routes"
)

func main() {
	cfg := config.Load()

	db := database.Connect(cfg)
	database.AutoMigrate(db)

	app := fiber.New(fiber.Config{
		// Lean settings: no default banner, disable startup message clutter,
		// trust proxy headers off by default (enable explicitly if behind a
		// reverse proxy that sets them correctly).
		DisableStartupMessage: cfg.AppEnv == "production",
		ReadTimeout:           10_000_000_000, // 10s, in ns
		WriteTimeout:          10_000_000_000,
	})

	app.Use(recover.New()) // convert panics into 500s instead of crashing the process
	app.Use(helmet.New())  // security headers (X-Frame-Options, CSP baseline, etc.)
	app.Use(cors.New(cors.Config{
		AllowOrigins:     joinOrigins(cfg.AllowedOrigins),
		AllowHeaders:     "Origin, Content-Type, Accept, Authorization",
		AllowMethods:     "GET, POST, PUT, PATCH, DELETE, OPTIONS",
		AllowCredentials: true,
	}))
	if cfg.AppEnv == "development" {
		app.Use(logger.New())
	}

	routes.Setup(app, db, cfg)

	log.Fatal(app.Listen(":" + cfg.AppPort))
}

func joinOrigins(origins []string) string {
	result := ""
	for i, o := range origins {
		if i > 0 {
			result += ","
		}
		result += o
	}
	return result
}
