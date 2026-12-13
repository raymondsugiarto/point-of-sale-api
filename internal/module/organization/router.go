package organization

import "github.com/gofiber/fiber/v3"

// RegisterRoutes mounts the module under /api/v1. It implements app.Module.
//
//	GET    /api/v1/branding                   organization of this domain (public, for the login page)
//	GET    /api/v1/organizations              list (search, status, pagination); ?view=summary = monitoring numbers
//	POST   /api/v1/organizations              create (name, domain, timezone) with its ADMIN + DRIVER roles
//	GET    /api/v1/organizations/:id          detail
//	PATCH  /api/v1/organizations/:id          partial update (name, timezone, status, origin)
//
// The organization routes are Platform Console routes (platform ADMIN users); the guard names the
// permission each one needs.
func (h *Handler) RegisterRoutes(r fiber.Router) {
	r.Get("/branding", h.branding)

	g := r.Group("/organizations")
	g.Get("/", h.guard.Platform("organization.read", "dashboard.read"), h.list)
	g.Post("/", h.guard.Platform("organization.create"), h.create)
	g.Get("/:id", h.guard.Platform("organization.read"), h.get)
	g.Patch("/:id", h.guard.Platform("organization.update"), h.update)
}
