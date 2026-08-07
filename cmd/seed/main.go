package main

// Run with: go run ./cmd/seed
// Creates the first admin user directly in the database, since the
// /auth/register endpoint requires an existing admin token to call.
// Change the username/password below (or read from env/flags) before running.

import (
	"log"

	"milkrun-backend/config"
	"milkrun-backend/database"
	"milkrun-backend/models"
	"milkrun-backend/utils"
)

func main() {
	cfg := config.Load()
	db := database.Connect(cfg)
	database.AutoMigrate(db)

	const (
		username = "admin"
		password = "ChangeMe123!" // CHANGE THIS before running in any real environment
		fullName = "System Administrator"
	)

	var existing models.User
	if err := db.Where("username = ?", username).First(&existing).Error; err == nil {
		log.Println("admin user already exists, nothing to do")
		return
	}

	hashed, err := utils.HashPassword(password)
	if err != nil {
		log.Fatalf("failed to hash password: %v", err)
	}

	admin := models.User{
		Username: username,
		Password: hashed,
		FullName: fullName,
		Role:     "admin",
		IsActive: true,
	}
	if err := db.Create(&admin).Error; err != nil {
		log.Fatalf("failed to create admin user: %v", err)
	}

	log.Printf("admin user created — username: %s, password: %s (log in and change it immediately)\n", username, password)
}
