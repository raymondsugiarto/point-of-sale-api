package auth

import "github.com/gofiber/fiber/v3"

// RegisterRoutes mounts the module under /api/v1. It implements app.Module.
//
//	POST /api/v1/auth/login            Admin Console sign-in (organization users, bound to the request's domain)
//	POST /api/v1/auth/platform/login   Platform Console sign-in (platform users)
//	GET  /api/v1/auth/me               profile, roles and permissions of the signed-in user (either console)
//	POST /api/v1/auth/password         change the signed-in user's own password
func (h *Handler) RegisterRoutes(r fiber.Router) {
	g := r.Group("/auth")
	g.Post("/login", h.login)
	g.Post("/platform/login", h.platformLogin)
	g.Get("/me", h.me)
	g.Post("/password", h.changePassword)
}
