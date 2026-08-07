package middleware

import (
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/limiter"

	"milkrun-backend/config"
)

// LoginLimiter throttles login attempts per IP. Keeps the API lightweight
// (in-memory store, no Redis dependency) while still blunting brute-force
// credential guessing — fine for a single-instance deployment; swap the
// storage for a shared store (Redis) if you scale to multiple instances.
func LoginLimiter(cfg *config.Config) fiber.Handler {
	return limiter.New(limiter.Config{
		Max:        cfg.LoginRateLimitMax,
		Expiration: cfg.LoginRateLimitWindow,
		KeyGenerator: func(c *fiber.Ctx) string {
			return c.IP()
		},
		LimitReached: func(c *fiber.Ctx) error {
			return c.Status(fiber.StatusTooManyRequests).JSON(fiber.Map{
				"success": false,
				"message": "too many login attempts, please try again later",
			})
		},
	})
}
