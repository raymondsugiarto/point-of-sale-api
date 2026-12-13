package variant

import "github.com/gofiber/fiber/v3"

// RegisterRoutes mounts the module under /api/v1. It implements app.Module. Admin Console routes
// (organization users); reading needs item.read, writing item.manage.
//
//	GET    /api/v1/variants        list (search, is_active + pagination)
//	POST   /api/v1/variants        create
//	GET    /api/v1/variants/:id    detail
//	PATCH  /api/v1/variants/:id    partial update
//	DELETE /api/v1/variants/:id    delete (soft); 409 while items offer it
func (h *Handler) RegisterRoutes(r fiber.Router) {
	g := r.Group("/variants")
	g.Get("/", h.guard.Organization("item.read", "item.manage"), h.list)
	g.Post("/", h.guard.Organization("item.manage"), h.create)
	g.Get("/:id", h.guard.Organization("item.read", "item.manage"), h.get)
	g.Patch("/:id", h.guard.Organization("item.manage"), h.update)
	g.Delete("/:id", h.guard.Organization("item.manage"), h.delete)
}
