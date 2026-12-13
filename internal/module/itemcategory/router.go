package itemcategory

import "github.com/gofiber/fiber/v3"

// RegisterRoutes mounts the module under /api/v1. It implements app.Module. Admin Console routes
// (organization users); reading needs item.read, writing item.manage.
//
//	GET    /api/v1/item-categories        list (search + pagination)
//	POST   /api/v1/item-categories        create
//	GET    /api/v1/item-categories/:id    detail
//	PATCH  /api/v1/item-categories/:id    partial update
//	DELETE /api/v1/item-categories/:id    delete (soft); 409 while items use it
func (h *Handler) RegisterRoutes(r fiber.Router) {
	g := r.Group("/item-categories")
	g.Get("/", h.guard.Organization("item.read", "item.manage"), h.list)
	g.Post("/", h.guard.Organization("item.manage"), h.create)
	g.Get("/:id", h.guard.Organization("item.read", "item.manage"), h.get)
	g.Patch("/:id", h.guard.Organization("item.manage"), h.update)
	g.Delete("/:id", h.guard.Organization("item.manage"), h.delete)
}
