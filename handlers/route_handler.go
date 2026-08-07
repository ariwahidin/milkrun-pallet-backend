package handlers

import (
	"github.com/go-playground/validator/v10"
	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"

	"milkrun-backend/models"
	"milkrun-backend/utils"
)

type RouteHandler struct {
	DB       *gorm.DB
	validate *validator.Validate
}

func NewRouteHandler(db *gorm.DB) *RouteHandler {
	return &RouteHandler{DB: db, validate: validator.New()}
}

type routeStopInput struct {
	SupplierID    uint `json:"supplier_id" validate:"required"`
	SequenceOrder int  `json:"sequence_order" validate:"required,gte=1"`
}

type routeInput struct {
	Code  string           `json:"code" validate:"required,max=50"`
	Name  string           `json:"name" validate:"max=150"`
	Stops []routeStopInput `json:"stops" validate:"required,min=1,dive"`
}

// List returns routes with their ordered stops eager-loaded.
func (h *RouteHandler) List(c *fiber.Ctx) error {
	var routes []models.Route
	err := h.DB.Where("is_active = ?", true).
		Preload("RouteStops", func(db *gorm.DB) *gorm.DB {
			return db.Order("sequence_order")
		}).
		Preload("RouteStops.Supplier").
		Order("code").
		Find(&routes).Error
	if err != nil {
		return utils.Error(c, fiber.StatusInternalServerError, "failed to fetch routes")
	}
	return utils.Success(c, fiber.StatusOK, "ok", routes)
}

func (h *RouteHandler) Get(c *fiber.Ctx) error {
	id := c.Params("id")
	var route models.Route
	err := h.DB.Preload("RouteStops", func(db *gorm.DB) *gorm.DB {
		return db.Order("sequence_order")
	}).Preload("RouteStops.Supplier").First(&route, id).Error
	if err != nil {
		return utils.Error(c, fiber.StatusNotFound, "route not found")
	}
	return utils.Success(c, fiber.StatusOK, "ok", route)
}

// Create builds a Route plus its ordered RouteStops in a single transaction.
func (h *RouteHandler) Create(c *fiber.Ctx) error {
	var input routeInput
	if err := c.BodyParser(&input); err != nil {
		return utils.Error(c, fiber.StatusBadRequest, "invalid request body")
	}
	if err := h.validate.Struct(input); err != nil {
		return utils.Error(c, fiber.StatusBadRequest, "validation failed: "+err.Error())
	}

	userID, _ := c.Locals("userID").(uint)
	var result models.Route
	err := h.DB.Transaction(func(tx *gorm.DB) error {
		route := models.Route{Code: input.Code, Name: input.Name, IsActive: true, CreatedBy: &userID, UpdatedBy: &userID}
		if err := tx.Create(&route).Error; err != nil {
			return err
		}
		for _, s := range input.Stops {
			stop := models.RouteStop{
				RouteID:       route.ID,
				SupplierID:    s.SupplierID,
				SequenceOrder: s.SequenceOrder,
				CreatedBy:     &userID,
				UpdatedBy:     &userID,
			}
			if err := tx.Create(&stop).Error; err != nil {
				return err
			}
		}
		result = route
		return nil
	})
	if err != nil {
		return utils.Error(c, fiber.StatusInternalServerError, "failed to create route (code may already exist)")
	}

	h.DB.Preload("RouteStops.Supplier").First(&result, result.ID)
	return utils.Success(c, fiber.StatusCreated, "route created", result)
}

// UpdateStops replaces the full stop list for a route (simplest correct
// approach — reordering piecemeal is error-prone, so we just rewrite it).
func (h *RouteHandler) UpdateStops(c *fiber.Ctx) error {
	id := c.Params("id")

	userID, _ := c.Locals("userID").(uint)
	var input struct {
		Stops []routeStopInput `json:"stops" validate:"required,min=1,dive"`
	}
	if err := c.BodyParser(&input); err != nil {
		return utils.Error(c, fiber.StatusBadRequest, "invalid request body")
	}
	if err := h.validate.Struct(input); err != nil {
		return utils.Error(c, fiber.StatusBadRequest, "validation failed: "+err.Error())
	}

	err := h.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&models.Route{}).Where("id = ?", id).Update("updated_by", userID).Error; err != nil {
			return err
		}
		if err := tx.Where("route_id = ?", id).Delete(&models.RouteStop{}).Error; err != nil {
			return err
		}
		for _, s := range input.Stops {
			stop := models.RouteStop{RouteID: parseUint(id), SupplierID: s.SupplierID, SequenceOrder: s.SequenceOrder, CreatedBy: &userID, UpdatedBy: &userID}
			if err := tx.Create(&stop).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return utils.Error(c, fiber.StatusInternalServerError, "failed to update route stops")
	}

	var route models.Route
	h.DB.Preload("RouteStops.Supplier").First(&route, id)
	return utils.Success(c, fiber.StatusOK, "route stops updated", route)
}

func (h *RouteHandler) Delete(c *fiber.Ctx) error {
	id := c.Params("id")
	userID, _ := c.Locals("userID").(uint)
	if err := h.DB.Model(&models.Route{}).Where("id = ?", id).Updates(map[string]interface{}{"is_active": false, "updated_by": userID}).Error; err != nil {
		return utils.Error(c, fiber.StatusInternalServerError, "failed to deactivate route")
	}
	return utils.Success(c, fiber.StatusOK, "route deactivated", nil)
}

func parseUint(s string) uint {
	var n uint
	for _, r := range s {
		if r < '0' || r > '9' {
			return n
		}
		n = n*10 + uint(r-'0')
	}
	return n
}
