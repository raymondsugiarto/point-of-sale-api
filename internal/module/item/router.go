package item

import "github.com/gofiber/fiber/v3"

// RegisterRoutes mounts the module under /api/v1. It implements app.Module. Admin Console routes
// (organization users); reading needs item.read, writing item.manage.
//
//	GET    /api/v1/items          list (search, category_id, is_active + pagination)
//	POST   /api/v1/items          create
//	PUT    /api/v1/items/order    manual order of the catalogue
//	GET    /api/v1/items/:id      detail
//	PATCH  /api/v1/items/:id      partial update (logged)
//	DELETE /api/v1/items/:id      delete (soft); 409 while variants exist
func (h *Handler) RegisterRoutes(r fiber.Router) {
	g := r.Group("/items")
	g.Get("/", h.guard.Organization("item.read", "item.manage"), h.list)
	g.Post("/", h.guard.Organization("item.manage"), h.create)
	g.Put("/order", h.guard.Organization("item.manage"), h.reorder)
	g.Get("/:id", h.guard.Organization("item.read", "item.manage"), h.get)
	g.Patch("/:id", h.guard.Organization("item.manage"), h.update)
	g.Delete("/:id", h.guard.Organization("item.manage"), h.delete)
}
