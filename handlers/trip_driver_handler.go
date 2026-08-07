package handlers

import (
	"time"

	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"

	"milkrun-backend/models"
	"milkrun-backend/services"
	"milkrun-backend/utils"
)

type DriverHandler struct {
	DB *gorm.DB
}

func NewDriverHandler(db *gorm.DB) *DriverHandler {
	return &DriverHandler{DB: db}
}

// ListTrips returns all trips for a given date (default: today) — buat date strip di halaman driver.
// Sesuai keputusan awal: belum difilter per driver/transporter, semua trip di tanggal itu ditampilkan.
func (h *DriverHandler) ListTrips(c *fiber.Ctx) error {
	dateStr := c.Query("date")
	if dateStr == "" {
		dateStr = time.Now().Format("2006-01-02")
	}
	date, err := time.Parse("2006-01-02", dateStr)
	if err != nil {
		return utils.Error(c, fiber.StatusBadRequest, "date must be in YYYY-MM-DD format")
	}

	var trips []models.Trip
	if err := h.DB.
		Preload("Route").
		Preload("TripStops.Supplier").
		Preload("TripStops.PalletType").
		Where("trip_date = ?", date).
		Order("cycle_number ASC").
		Find(&trips).Error; err != nil {
		return utils.Error(c, fiber.StatusInternalServerError, "failed to fetch trips")
	}

	return utils.Success(c, fiber.StatusOK, "ok", trips)
}

// GetTrip returns one trip + stops — buat halaman list-stop setelah driver pilih trip.
func (h *DriverHandler) GetTrip(c *fiber.Ctx) error {
	id := c.Params("id")
	var trip models.Trip
	if err := h.DB.Preload("Route").Preload("TripStops.Supplier").Preload("TripStops.PalletType").First(&trip, id).Error; err != nil {
		return utils.Error(c, fiber.StatusNotFound, "trip not found")
	}
	return utils.Success(c, fiber.StatusOK, "ok", trip)
}

type updateStopQtyInput struct {
	Type     string `json:"type"`     // "in" = pallet_dropped_qty, "out" = pallet_picked_up_qty
	Quantity int    `json:"quantity"`
}

// UpdateStopQuantity: driver update qty IN/OUT untuk satu stop aja, gak nyentuh stop lain di trip.
// Bisa diedit ulang selama trip_date-nya masih hari ini.
func (h *DriverHandler) UpdateStopQuantity(c *fiber.Ctx) error {
	tripID := c.Params("tripId")
	stopID := c.Params("stopId")

	var input updateStopQtyInput
	if err := c.BodyParser(&input); err != nil {
		return utils.Error(c, fiber.StatusBadRequest, "invalid request body")
	}
	if input.Type != "in" && input.Type != "out" {
		return utils.Error(c, fiber.StatusBadRequest, "type must be 'in' or 'out'")
	}
	if input.Quantity < 0 {
		return utils.Error(c, fiber.StatusBadRequest, "quantity must be >= 0")
	}

	var stop models.TripStop
	if err := h.DB.Preload("Trip").
		Where("id = ? AND trip_id = ?", stopID, tripID).
		First(&stop).Error; err != nil {
		return utils.Error(c, fiber.StatusNotFound, "trip stop not found")
	}

	// Edit window: hanya boleh diubah selama trip_date-nya masih hari ini.
	today := time.Now().Format("2006-01-02")
	if stop.Trip.TripDate.Format("2006-01-02") != today {
		return utils.Error(c, fiber.StatusForbidden, "this stop can no longer be edited (trip date has passed)")
	}

	userID, _ := c.Locals("userID").(uint)

	switch input.Type {
	case "in":
		stop.PalletDroppedQty = input.Quantity
	case "out":
		stop.PalletPickedUpQty = input.Quantity
	}
	stop.UpdatedBy = &userID

	if err := h.DB.Save(&stop).Error; err != nil {
		return utils.Error(c, fiber.StatusInternalServerError, "failed to update stop")
	}

	if err := h.DB.Preload("Supplier").Preload("PalletType").First(&stop, stop.ID).Error; err != nil {
		return utils.Error(c, fiber.StatusInternalServerError, "failed to reload stop data")
	}

	dailyStock, err := services.RecalculateDailyStock(h.DB, stop.SupplierID, stop.PalletTypeID, stop.Trip.TripDate, &userID)
	if err != nil {
		return utils.Error(c, fiber.StatusInternalServerError, "stop saved but daily stock recalculation failed: "+err.Error())
	}

	return utils.Success(c, fiber.StatusOK, "stop updated", fiber.Map{
		"stop":        stop,
		"daily_stock": dailyStock,
	})
}