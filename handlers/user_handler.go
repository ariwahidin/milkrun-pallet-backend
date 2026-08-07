package handlers

import (
	"strconv"

	"github.com/go-playground/validator/v10"
	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"

	"milkrun-backend/models"
	"milkrun-backend/utils"
)

type UserHandler struct {
	DB       *gorm.DB
	validate *validator.Validate
}

func NewUserHandler(db *gorm.DB) *UserHandler {
	return &UserHandler{DB: db, validate: validator.New()}
}

type userUpdateInput struct {
	FullName string  `json:"full_name" validate:"required,max=100"`
	Role     string  `json:"role" validate:"required,oneof=admin driver"`
	Password *string `json:"password" validate:"omitempty,min=8"` // Optional password update
	IsActive bool    `json:"is_active"`
}

// List returns paginated users with optional search
func (h *UserHandler) List(c *fiber.Ctx) error {
	page, _ := strconv.Atoi(c.Query("page", "1"))
	limit, _ := strconv.Atoi(c.Query("limit", "20"))
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}
	search := c.Query("search", "")

	query := h.DB.Model(&models.User{})
	if search != "" {
		query = query.Where("username LIKE ? OR full_name LIKE ?", "%"+search+"%", "%"+search+"%")
	}

	var total int64
	query.Count(&total)

	var users []models.User
	if err := query.Offset((page - 1) * limit).Limit(limit).Order("created_at DESC").Find(&users).Error; err != nil {
		return utils.Error(c, fiber.StatusInternalServerError, "failed to fetch users")
	}

	return utils.Success(c, fiber.StatusOK, "ok", fiber.Map{
		"items": users,
		"page":  page,
		"limit": limit,
		"total": total,
	})
}

// Get returns a single user by ID
func (h *UserHandler) Get(c *fiber.Ctx) error {
	id := c.Params("id")
	var user models.User
	if err := h.DB.First(&user, id).Error; err != nil {
		return utils.Error(c, fiber.StatusNotFound, "user not found")
	}
	return utils.Success(c, fiber.StatusOK, "ok", user)
}

// Update modifies an existing user
func (h *UserHandler) Update(c *fiber.Ctx) error {
	id := c.Params("id")
	var user models.User
	if err := h.DB.First(&user, id).Error; err != nil {
		return utils.Error(c, fiber.StatusNotFound, "user not found")
	}

	var input userUpdateInput
	if err := c.BodyParser(&input); err != nil {
		return utils.Error(c, fiber.StatusBadRequest, "invalid request body")
	}
	if err := h.validate.Struct(input); err != nil {
		return utils.Error(c, fiber.StatusBadRequest, "validation failed: "+err.Error())
	}

	user.FullName = input.FullName
	user.Role = input.Role
	user.IsActive = input.IsActive
	userID, _ := c.Locals("userID").(uint)
	user.UpdatedBy = &userID

	// Update password if provided
	if input.Password != nil && *input.Password != "" {
		hashed, err := utils.HashPassword(*input.Password)
		if err != nil {
			return utils.Error(c, fiber.StatusInternalServerError, "failed to hash password")
		}
		user.Password = hashed
	}

	if err := h.DB.Save(&user).Error; err != nil {
		return utils.Error(c, fiber.StatusInternalServerError, "failed to update user")
	}

	return utils.Success(c, fiber.StatusOK, "user updated", user)
}

// Delete removes a user (soft delete by deactivating)
func (h *UserHandler) Delete(c *fiber.Ctx) error {
	id := c.Params("id")

	// Prevent deleting yourself
	userID, _ := c.Locals("userID").(uint)
	if strconv.FormatUint(uint64(userID), 10) == id {
		return utils.Error(c, fiber.StatusBadRequest, "cannot delete your own account")
	}

	if err := h.DB.Model(&models.User{}).Where("id = ?", id).Updates(map[string]interface{}{"is_active": false, "updated_by": userID}).Error; err != nil {
		return utils.Error(c, fiber.StatusInternalServerError, "failed to deactivate user")
	}
	return utils.Success(c, fiber.StatusOK, "user deactivated", nil)
}
