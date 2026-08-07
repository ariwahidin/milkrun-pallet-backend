package routes

import (
	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"

	"milkrun-backend/config"
	"milkrun-backend/handlers"
	"milkrun-backend/middleware"
)

func Setup(app *fiber.App, db *gorm.DB, cfg *config.Config) {
	authHandler := handlers.NewAuthHandler(db)
	userHandler := handlers.NewUserHandler(db)
	supplierHandler := handlers.NewSupplierHandler(db)
	palletTypeHandler := handlers.NewPalletTypeHandler(db)
	routeHandler := handlers.NewRouteHandler(db)
	tripHandler := handlers.NewTripHandler(db)
	dailyStockHandler := handlers.NewDailyStockHandler(db)

	app.Get("/health", func(c *fiber.Ctx) error {
		return c.JSON(fiber.Map{"status": "ok"})
	})

	api := app.Group("/api/v1")

	// --- Public auth routes ---
	auth := api.Group("/auth")
	auth.Post("/login", middleware.LoginLimiter(cfg), authHandler.Login)
	auth.Post("/refresh", authHandler.Refresh)
	auth.Post("/logout", authHandler.Logout)

	// --- Protected routes (valid access token required) ---
	protected := api.Group("", middleware.RequireAuth)

	// User management — admin only
	protected.Post("/auth/register", middleware.RequireRole("admin"), authHandler.Register)

	users := protected.Group("/users", middleware.RequireRole("admin"))
	users.Get("/", userHandler.List)
	users.Get("/:id", userHandler.Get)
	users.Put("/:id", userHandler.Update)
	users.Delete("/:id", userHandler.Delete)

	// Master data
	suppliers := protected.Group("/suppliers")
	suppliers.Get("/", supplierHandler.List)
	suppliers.Get("/:id", supplierHandler.Get)
	suppliers.Post("/", middleware.RequireRole("admin"), supplierHandler.Create)
	suppliers.Put("/:id", middleware.RequireRole("admin"), supplierHandler.Update)
	suppliers.Delete("/:id", middleware.RequireRole("admin"), supplierHandler.Delete)

	palletTypes := protected.Group("/pallet-types")
	palletTypes.Get("/", palletTypeHandler.List)
	palletTypes.Post("/", middleware.RequireRole("admin"), palletTypeHandler.Create)
	palletTypes.Put("/:id", middleware.RequireRole("admin"), palletTypeHandler.Update)
	palletTypes.Delete("/:id", middleware.RequireRole("admin"), palletTypeHandler.Delete)

	routesGroup := protected.Group("/routes")
	routesGroup.Get("/", routeHandler.List)
	routesGroup.Get("/:id", routeHandler.Get)
	routesGroup.Post("/", middleware.RequireRole("admin"), routeHandler.Create)
	routesGroup.Put("/:id/stops", middleware.RequireRole("admin"), routeHandler.UpdateStops)
	routesGroup.Delete("/:id", middleware.RequireRole("admin"), routeHandler.Delete)

	// Trips — drivers record these in the field, admin can also create/view
	trips := protected.Group("/trips")
	trips.Get("/", tripHandler.List)
	trips.Get("/template", middleware.RequireRole("admin", "driver"), tripHandler.DownloadTemplate)
	trips.Post("/", middleware.RequireRole("admin", "driver"), tripHandler.Create)
	trips.Post("/bulk-upload", middleware.RequireRole("admin", "driver"), tripHandler.BulkUpload)
	trips.Get("/:id", tripHandler.Get)
	trips.Put("/:id", middleware.RequireRole("admin", "driver"), tripHandler.Update)
	trips.Delete("/:id", middleware.RequireRole("admin"), tripHandler.Delete)

	driverHandler := handlers.NewDriverHandler(db)
	// ...
	driver := protected.Group("/driver", middleware.RequireRole("driver"))
	driver.Get("/trips", driverHandler.ListTrips)              // ?date=YYYY-MM-DD, default hari ini
	driver.Get("/trips/:id", driverHandler.GetTrip)
	driver.Patch("/trips/:tripId/stops/:stopId", driverHandler.UpdateStopQuantity)

	// Daily stock ledger — the Excel replacement view
	dailyStock := protected.Group("/daily-stocks")
	dailyStock.Get("/", dailyStockHandler.List)
	dailyStock.Put("/forecast", middleware.RequireRole("admin"), dailyStockHandler.SetForecast)
}
