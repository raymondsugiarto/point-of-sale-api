package user

import "github.com/gofiber/fiber/v3"

// RegisterRoutes mounts the module under /api/v1. It implements app.Module. All routes are
// Platform Console routes (platform ADMIN users).
//
//	GET    /api/v1/organizations/:organization_id/users        list staff users
//	POST   /api/v1/organizations/:organization_id/users        add a staff user (default role ADMIN)
//	PATCH  /api/v1/organizations/:organization_id/users/:id    set a new password
//	DELETE /api/v1/organizations/:organization_id/users/:id    remove (soft); 409 for the only staff user
func (h *Handler) RegisterRoutes(r fiber.Router) {
	g := r.Group("/organizations/:organization_id/users")
	g.Get("/", h.guard.Platform("organization_user.read", "organization_user.create"), h.list)
	g.Post("/", h.guard.Platform("organization_user.create"), h.create)
	g.Patch("/:id", h.guard.Platform("organization_user.update"), h.update)
	g.Delete("/:id", h.guard.Platform("organization_user.delete"), h.delete)
}
