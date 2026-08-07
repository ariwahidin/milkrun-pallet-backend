package database

import (
	"fmt"
	"log"

	"gorm.io/driver/sqlserver"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"milkrun-backend/config"
	"milkrun-backend/models"
)

var DB *gorm.DB

// Connect opens the SQL Server connection with a tuned pool and
// GORM settings optimized for API workloads (no per-request
// transaction overhead, prepared statement caching).
func Connect(cfg *config.Config) *gorm.DB {
	dsn := fmt.Sprintf(
		"sqlserver://%s:%s@%s:%s?database=%s",
		cfg.DBUser, cfg.DBPassword, cfg.DBHost, cfg.DBPort, cfg.DBName,
	)

	logLevel := logger.Silent
	if cfg.AppEnv == "development" {
		logLevel = logger.Warn
	}

	db, err := gorm.Open(sqlserver.Open(dsn), &gorm.Config{
		Logger:                 logger.Default.LogMode(logLevel),
		SkipDefaultTransaction: true, // avoid implicit tx wrapping every write — big perf win
		PrepareStmt:            true, // cache prepared statements per connection
	})
	if err != nil {
		log.Fatalf("failed to connect to database: %v", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		log.Fatalf("failed to get underlying sql.DB: %v", err)
	}
	sqlDB.SetMaxOpenConns(cfg.DBMaxOpenConns)
	sqlDB.SetMaxIdleConns(cfg.DBMaxIdleConns)
	sqlDB.SetConnMaxLifetime(cfg.DBConnMaxLifetime)

	DB = db
	return db
}

// AutoMigrate keeps schema in sync. Run manually/once in controlled
// environments if you'd rather manage migrations by hand later.
func AutoMigrate(db *gorm.DB) {
	err := db.AutoMigrate(
		&models.User{},
		&models.RefreshToken{},
		&models.Supplier{},
		&models.PalletType{},
		&models.Route{},
		&models.RouteStop{},
		&models.Trip{},
		&models.TripStop{},
		&models.DailyStock{},
	)
	if err != nil {
		log.Fatalf("auto migration failed: %v", err)
	}
}
