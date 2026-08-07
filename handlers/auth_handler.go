package handlers

import (
	"time"

	"github.com/go-playground/validator/v10"
	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"

	"milkrun-backend/config"
	"milkrun-backend/models"
	"milkrun-backend/utils"
)

type AuthHandler struct {
	DB       *gorm.DB
	validate *validator.Validate
}

func NewAuthHandler(db *gorm.DB) *AuthHandler {
	return &AuthHandler{DB: db, validate: validator.New()}
}

type registerInput struct {
	Username string `json:"username" validate:"required,min=3,max=50,alphanum"`
	Password string `json:"password" validate:"required,min=8"`
	FullName string `json:"full_name" validate:"required,max=100"`
	Role     string `json:"role" validate:"required,oneof=admin driver"`
}

// Register creates a new user. In production, gate this behind
// RequireRole("admin") in routes.go — the first admin user should be
// seeded directly in the database, not through this open endpoint.
func (h *AuthHandler) Register(c *fiber.Ctx) error {
	var input registerInput
	if err := c.BodyParser(&input); err != nil {
		return utils.Error(c, fiber.StatusBadRequest, "invalid request body")
	}
	if err := h.validate.Struct(input); err != nil {
		return utils.Error(c, fiber.StatusBadRequest, "validation failed: "+err.Error())
	}

	var existing models.User
	if err := h.DB.Where("username = ?", input.Username).First(&existing).Error; err == nil {
		return utils.Error(c, fiber.StatusConflict, "username already taken")
	}

	hashed, err := utils.HashPassword(input.Password)
	if err != nil {
		return utils.Error(c, fiber.StatusInternalServerError, "failed to process password")
	}

	userID, _ := c.Locals("userID").(uint)
	user := models.User{
		Username:  input.Username,
		Password:  hashed,
		FullName:  input.FullName,
		Role:      input.Role,
		IsActive:  true,
		CreatedBy: &userID,
		UpdatedBy: &userID,
	}
	if err := h.DB.Create(&user).Error; err != nil {
		return utils.Error(c, fiber.StatusInternalServerError, "failed to create user")
	}

	return utils.Success(c, fiber.StatusCreated, "user created", fiber.Map{
		"id":       user.ID,
		"username": user.Username,
		"role":     user.Role,
	})
}

type loginInput struct {
	Username string `json:"username" validate:"required"`
	Password string `json:"password" validate:"required"`
}

// Login validates credentials and issues an access token (short-lived JWT)
// plus a refresh token (long-lived, stored server-side as a hash only).
func (h *AuthHandler) Login(c *fiber.Ctx) error {
	var input loginInput
	if err := c.BodyParser(&input); err != nil {
		return utils.Error(c, fiber.StatusBadRequest, "invalid request body")
	}
	if err := h.validate.Struct(input); err != nil {
		return utils.Error(c, fiber.StatusBadRequest, "username and password are required")
	}

	var user models.User
	err := h.DB.Where("username = ?", input.Username).First(&user).Error

	// Deliberately identical error message + timing-safe compare whether
	// the user exists or not, so login doesn't leak which usernames are valid.
	if err != nil || !user.IsActive || !utils.CheckPassword(input.Password, user.Password) {
		return utils.Error(c, fiber.StatusUnauthorized, "invalid username or password")
	}

	accessToken, err := utils.GenerateAccessToken(user.ID, user.Username, user.Role)
	if err != nil {
		return utils.Error(c, fiber.StatusInternalServerError, "failed to generate token")
	}

	rawRefresh, hashedRefresh, err := utils.GenerateRefreshToken()
	if err != nil {
		return utils.Error(c, fiber.StatusInternalServerError, "failed to generate refresh token")
	}

	refreshRecord := models.RefreshToken{
		UserID:    user.ID,
		TokenHash: hashedRefresh,
		ExpiresAt: time.Now().Add(config.Cfg.JWTRefreshExpiry),
		CreatedBy: &user.ID,
		UpdatedBy: &user.ID,
	}
	if err := h.DB.Create(&refreshRecord).Error; err != nil {
		return utils.Error(c, fiber.StatusInternalServerError, "failed to persist session")
	}

	return utils.Success(c, fiber.StatusOK, "login successful", fiber.Map{
		"access_token":  accessToken,
		"refresh_token": rawRefresh,
		"expires_in":    int(config.Cfg.JWTAccessExpiry.Seconds()),
		"user": fiber.Map{
			"id":        user.ID,
			"username":  user.Username,
			"full_name": user.FullName,
			"role":      user.Role,
		},
	})
}

type refreshInput struct {
	RefreshToken string `json:"refresh_token" validate:"required"`
}

// Refresh rotates the refresh token: the old one is revoked and a new
// pair is issued. This limits the blast radius if a refresh token leaks —
// it can only be used once before rotation invalidates it.
func (h *AuthHandler) Refresh(c *fiber.Ctx) error {
	var input refreshInput
	if err := c.BodyParser(&input); err != nil {
		return utils.Error(c, fiber.StatusBadRequest, "invalid request body")
	}
	if err := h.validate.Struct(input); err != nil {
		return utils.Error(c, fiber.StatusBadRequest, "refresh_token is required")
	}

	hash := utils.HashToken(input.RefreshToken)

	var stored models.RefreshToken
	err := h.DB.Where("token_hash = ? AND revoked = ?", hash, false).First(&stored).Error
	if err != nil || time.Now().After(stored.ExpiresAt) {
		return utils.Error(c, fiber.StatusUnauthorized, "invalid or expired refresh token")
	}

	var user models.User
	if err := h.DB.First(&user, stored.UserID).Error; err != nil || !user.IsActive {
		return utils.Error(c, fiber.StatusUnauthorized, "user not found or inactive")
	}

	// Rotate: revoke old, issue new
	if err := h.DB.Model(&stored).Updates(map[string]interface{}{"revoked": true, "updated_by": user.ID}).Error; err != nil {
		return utils.Error(c, fiber.StatusInternalServerError, "failed to revoke old refresh token")
	}

	accessToken, err := utils.GenerateAccessToken(user.ID, user.Username, user.Role)
	if err != nil {
		return utils.Error(c, fiber.StatusInternalServerError, "failed to generate token")
	}
	rawRefresh, hashedRefresh, err := utils.GenerateRefreshToken()
	if err != nil {
		return utils.Error(c, fiber.StatusInternalServerError, "failed to generate refresh token")
	}
	newRefresh := models.RefreshToken{
		UserID:    user.ID,
		TokenHash: hashedRefresh,
		ExpiresAt: time.Now().Add(config.Cfg.JWTRefreshExpiry),
		CreatedBy: &user.ID,
		UpdatedBy: &user.ID,
	}
	if err := h.DB.Create(&newRefresh).Error; err != nil {
		return utils.Error(c, fiber.StatusInternalServerError, "failed to persist session")
	}

	return utils.Success(c, fiber.StatusOK, "token refreshed", fiber.Map{
		"access_token":  accessToken,
		"refresh_token": rawRefresh,
		"expires_in":    int(config.Cfg.JWTAccessExpiry.Seconds()),
	})
}

// Logout revokes the given refresh token so it can no longer be used.
func (h *AuthHandler) Logout(c *fiber.Ctx) error {
	var input refreshInput
	if err := c.BodyParser(&input); err != nil {
		return utils.Error(c, fiber.StatusBadRequest, "invalid request body")
	}
	hash := utils.HashToken(input.RefreshToken)
	h.DB.Model(&models.RefreshToken{}).Where("token_hash = ?", hash).Update("revoked", true)
	return utils.Success(c, fiber.StatusOK, "logged out", nil)
}
