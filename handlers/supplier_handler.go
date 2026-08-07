package handlers

import (
	"strconv"

	"github.com/go-playground/validator/v10"
	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"

	"milkrun-backend/models"
	"milkrun-backend/utils"
)

type SupplierHandler struct {
	DB       *gorm.DB
	validate *validator.Validate
}

func NewSupplierHandler(db *gorm.DB) *SupplierHandler {
	return &SupplierHandler{DB: db, validate: validator.New()}
}

type supplierInput struct {
	Code        string `json:"code" validate:"required,max=50"`
	Name        string `json:"name" validate:"required,max=150"`
	SafetyStock int    `json:"safety_stock" validate:"gte=0"`
}

// List returns paginated, optionally search-filtered suppliers.
// Pagination is mandatory-by-default (capped page size) so a growing
// supplier table never turns into an unbounded response.
func (h *SupplierHandler) List(c *fiber.Ctx) error {
	page, _ := strconv.Atoi(c.Query("page", "1"))
	limit, _ := strconv.Atoi(c.Query("limit", "20"))
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}
	search := c.Query("search", "")

	query := h.DB.Model(&models.Supplier{})
	if search != "" {
		query = query.Where("name LIKE ? OR code LIKE ?", "%"+search+"%", "%"+search+"%")
	}

	var total int64
	query.Count(&total)

	var suppliers []models.Supplier
	if err := query.Offset((page - 1) * limit).Limit(limit).Order("name").Find(&suppliers).Error; err != nil {
		return utils.Error(c, fiber.StatusInternalServerError, "failed to fetch suppliers")
	}

	return utils.Success(c, fiber.StatusOK, "ok", fiber.Map{
		"items": suppliers,
		"page":  page,
		"limit": limit,
		"total": total,
	})
}

func (h *SupplierHandler) Get(c *fiber.Ctx) error {
	id := c.Params("id")
	var supplier models.Supplier
	if err := h.DB.First(&supplier, id).Error; err != nil {
		return utils.Error(c, fiber.StatusNotFound, "supplier not found")
	}
	return utils.Success(c, fiber.StatusOK, "ok", supplier)
}

func (h *SupplierHandler) Create(c *fiber.Ctx) error {
	var input supplierInput
	if err := c.BodyParser(&input); err != nil {
		return utils.Error(c, fiber.StatusBadRequest, "invalid request body")
	}
	if err := h.validate.Struct(input); err != nil {
		return utils.Error(c, fiber.StatusBadRequest, "validation failed: "+err.Error())
	}

	userID, _ := c.Locals("userID").(uint)
	supplier := models.Supplier{
		Code:        input.Code,
		Name:        input.Name,
		SafetyStock: input.SafetyStock,
		IsActive:    true,
		CreatedBy:   &userID,
		UpdatedBy:   &userID,
	}
	if err := h.DB.Create(&supplier).Error; err != nil {
		return utils.Error(c, fiber.StatusInternalServerError, "failed to create supplier (code may already exist)")
	}
	return utils.Success(c, fiber.StatusCreated, "supplier created", supplier)
}

func (h *SupplierHandler) Update(c *fiber.Ctx) error {
	id := c.Params("id")
	var supplier models.Supplier
	if err := h.DB.First(&supplier, id).Error; err != nil {
		return utils.Error(c, fiber.StatusNotFound, "supplier not found")
	}

	var input supplierInput
	if err := c.BodyParser(&input); err != nil {
		return utils.Error(c, fiber.StatusBadRequest, "invalid request body")
	}
	if err := h.validate.Struct(input); err != nil {
		return utils.Error(c, fiber.StatusBadRequest, "validation failed: "+err.Error())
	}

	supplier.Code = input.Code
	supplier.Name = input.Name
	supplier.SafetyStock = input.SafetyStock
	userID, _ := c.Locals("userID").(uint)
	supplier.UpdatedBy = &userID

	if err := h.DB.Save(&supplier).Error; err != nil {
		return utils.Error(c, fiber.StatusInternalServerError, "failed to update supplier")
	}
	return utils.Success(c, fiber.StatusOK, "supplier updated", supplier)
}

// Delete is a soft delete (deactivate) — suppliers are referenced by
// historical trips/daily stock, so hard-deleting would break FKs and
// destroy audit history.
func (h *SupplierHandler) Delete(c *fiber.Ctx) error {
	id := c.Params("id")
	userID, _ := c.Locals("userID").(uint)
	if err := h.DB.Model(&models.Supplier{}).Where("id = ?", id).Updates(map[string]interface{}{"is_active": false, "updated_by": userID}).Error; err != nil {
		return utils.Error(c, fiber.StatusInternalServerError, "failed to deactivate supplier")
	}
	return utils.Success(c, fiber.StatusOK, "supplier deactivated", nil)
}
