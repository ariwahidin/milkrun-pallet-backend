package handlers

import (
	"github.com/go-playground/validator/v10"
	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"

	"milkrun-backend/models"
	"milkrun-backend/utils"
)

type PalletTypeHandler struct {
	DB       *gorm.DB
	validate *validator.Validate
}

func NewPalletTypeHandler(db *gorm.DB) *PalletTypeHandler {
	return &PalletTypeHandler{DB: db, validate: validator.New()}
}

type palletTypeInput struct {
	Code string `json:"code" validate:"required,max=50"`
	Name string `json:"name" validate:"max=100"`
}

func (h *PalletTypeHandler) List(c *fiber.Ctx) error {
	var items []models.PalletType
	if err := h.DB.Where("is_active = ?", true).Order("code").Find(&items).Error; err != nil {
		return utils.Error(c, fiber.StatusInternalServerError, "failed to fetch pallet types")
	}
	return utils.Success(c, fiber.StatusOK, "ok", items)
}

func (h *PalletTypeHandler) Create(c *fiber.Ctx) error {
	var input palletTypeInput
	if err := c.BodyParser(&input); err != nil {
		return utils.Error(c, fiber.StatusBadRequest, "invalid request body")
	}
	if err := h.validate.Struct(input); err != nil {
		return utils.Error(c, fiber.StatusBadRequest, "validation failed: "+err.Error())
	}

	userID, _ := c.Locals("userID").(uint)
	item := models.PalletType{Code: input.Code, Name: input.Name, IsActive: true, CreatedBy: &userID, UpdatedBy: &userID}
	if err := h.DB.Create(&item).Error; err != nil {
		return utils.Error(c, fiber.StatusInternalServerError, "failed to create pallet type (code may already exist)")
	}
	return utils.Success(c, fiber.StatusCreated, "pallet type created", item)
}

func (h *PalletTypeHandler) Update(c *fiber.Ctx) error {
	id := c.Params("id")
	var item models.PalletType
	if err := h.DB.First(&item, id).Error; err != nil {
		return utils.Error(c, fiber.StatusNotFound, "pallet type not found")
	}

	var input palletTypeInput
	if err := c.BodyParser(&input); err != nil {
		return utils.Error(c, fiber.StatusBadRequest, "invalid request body")
	}
	if err := h.validate.Struct(input); err != nil {
		return utils.Error(c, fiber.StatusBadRequest, "validation failed: "+err.Error())
	}

	item.Code = input.Code
	item.Name = input.Name
	userID, _ := c.Locals("userID").(uint)
	item.UpdatedBy = &userID
	if err := h.DB.Save(&item).Error; err != nil {
		return utils.Error(c, fiber.StatusInternalServerError, "failed to update pallet type")
	}
	return utils.Success(c, fiber.StatusOK, "pallet type updated", item)
}

func (h *PalletTypeHandler) Delete(c *fiber.Ctx) error {
	id := c.Params("id")
	userID, _ := c.Locals("userID").(uint)
	if err := h.DB.Model(&models.PalletType{}).Where("id = ?", id).Updates(map[string]interface{}{"is_active": false, "updated_by": userID}).Error; err != nil {
		return utils.Error(c, fiber.StatusInternalServerError, "failed to deactivate pallet type")
	}
	return utils.Success(c, fiber.StatusOK, "pallet type deactivated", nil)
}
