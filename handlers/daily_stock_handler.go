package handlers

import (
	"strconv"
	"time"

	"github.com/go-playground/validator/v10"
	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"

	"milkrun-backend/models"
	"milkrun-backend/services"
	"milkrun-backend/utils"
)

type DailyStockHandler struct {
	DB       *gorm.DB
	validate *validator.Validate
}

func NewDailyStockHandler(db *gorm.DB) *DailyStockHandler {
	return &DailyStockHandler{DB: db, validate: validator.New()}
}

// List is the main replacement for the Excel sheet view — filterable by
// supplier, pallet type, date range, and status (e.g. status=NG for alerts).
func (h *DailyStockHandler) List(c *fiber.Ctx) error {
	query := h.DB.Model(&models.DailyStock{}).Preload("Supplier").Preload("PalletType")

	if supplierID := c.Query("supplier_id"); supplierID != "" {
		query = query.Where("supplier_id = ?", supplierID)
	}
	if palletTypeID := c.Query("pallet_type_id"); palletTypeID != "" {
		query = query.Where("pallet_type_id = ?", palletTypeID)
	}
	if from := c.Query("from"); from != "" {
		query = query.Where("stock_date >= ?", from)
	}
	if to := c.Query("to"); to != "" {
		query = query.Where("stock_date <= ?", to)
	}
	if status := c.Query("status"); status != "" {
		query = query.Where("status = ?", status)
	}

	page, _ := strconv.Atoi(c.Query("page", "1"))
	limit, _ := strconv.Atoi(c.Query("limit", "30"))
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 200 {
		limit = 30
	}

	var total int64
	query.Count(&total)

	var items []models.DailyStock
	if err := query.Offset((page - 1) * limit).Limit(limit).Order("stock_date DESC").Find(&items).Error; err != nil {
		return utils.Error(c, fiber.StatusInternalServerError, "failed to fetch daily stock")
	}

	return utils.Success(c, fiber.StatusOK, "ok", fiber.Map{
		"items": items, "page": page, "limit": limit, "total": total,
	})
}

type forecastInput struct {
	SupplierID   uint   `json:"supplier_id" validate:"required"`
	PalletTypeID uint   `json:"pallet_type_id" validate:"required"`
	StockDate    string `json:"stock_date" validate:"required"` // YYYY-MM-DD
	ForecastQty  int    `json:"forecast_qty" validate:"gte=0"`
}

// SetForecast is how admin/PIC manually enters Forecast D-1 for a given
// supplier + pallet type + date. Recomputes Balance/Status immediately.
func (h *DailyStockHandler) SetForecast(c *fiber.Ctx) error {
	var input forecastInput
	if err := c.BodyParser(&input); err != nil {
		return utils.Error(c, fiber.StatusBadRequest, "invalid request body")
	}
	if err := h.validate.Struct(input); err != nil {
		return utils.Error(c, fiber.StatusBadRequest, "validation failed: "+err.Error())
	}

	date, err := time.Parse("2006-01-02", input.StockDate)
	if err != nil {
		return utils.Error(c, fiber.StatusBadRequest, "stock_date must be in YYYY-MM-DD format")
	}
	userID, _ := c.Locals("userID").(uint)

	record, err := services.SetForecast(h.DB, input.SupplierID, input.PalletTypeID, date, input.ForecastQty, &userID)
	if err != nil {
		return utils.Error(c, fiber.StatusInternalServerError, "failed to set forecast")
	}

	return utils.Success(c, fiber.StatusOK, "forecast updated", record)
}
