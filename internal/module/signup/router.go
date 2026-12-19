package signup

import "github.com/gofiber/fiber/v3"

// RegisterRoutes mounts the module under /api/v1. It implements app.Module.
//
//	POST /api/v1/auth/sign-up   public, rate limited: business name + owner → organization (no domain), roles, admin user
func (h *Handler) RegisterRoutes(r fiber.Router) {
	r.Post("/auth/sign-up", rateLimit(), h.signUp)
}
