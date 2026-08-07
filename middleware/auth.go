package middleware

import (
	"strings"

	"github.com/gofiber/fiber/v2"

	"milkrun-backend/utils"
)

// RequireAuth validates the Bearer access token and stores the
// authenticated user's claims in c.Locals for downstream handlers.
func RequireAuth(c *fiber.Ctx) error {
	authHeader := c.Get("Authorization")
	if authHeader == "" || !strings.HasPrefix(authHeader, "Bearer ") {
		return utils.Error(c, fiber.StatusUnauthorized, "missing or invalid authorization header")
	}

	tokenString := strings.TrimPrefix(authHeader, "Bearer ")
	claims, err := utils.ParseAccessToken(tokenString)
	if err != nil {
		return utils.Error(c, fiber.StatusUnauthorized, "invalid or expired token")
	}

	c.Locals("userID", claims.UserID)
	c.Locals("username", claims.Username)
	c.Locals("role", claims.Role)

	return c.Next()
}

// RequireRole restricts an endpoint to specific roles. Call after RequireAuth.
func RequireRole(roles ...string) fiber.Handler {
	return func(c *fiber.Ctx) error {
		role, ok := c.Locals("role").(string)
		if !ok {
			return utils.Error(c, fiber.StatusForbidden, "role not found in context")
		}
		for _, r := range roles {
			if r == role {
				return c.Next()
			}
		}
		return utils.Error(c, fiber.StatusForbidden, "insufficient permissions")
	}
}
