package order

import "github.com/gofiber/fiber/v3"

// RegisterRoutes mounts the module under /api/v1. It implements app.Module. Admin Console routes:
// reading needs order.read, recording a sale order.create; a driver only sees and records their own
// orders unless they hold order.manage_all.
//
//	GET  /api/v1/orders       list (stock_session_id, driver_id + pagination)
//	POST /api/v1/orders       record a walk-in sale in an open stock session
//	POST /api/v1/orders/cashier   record a counter sale on its own, no stock session (order.create)
//	GET  /api/v1/orders/:id   detail with the sold lines
//	POST /api/v1/orders/:id/pickup   hand a customer order over (order.pickup): paid, counted as sold, points credited
func (h *Handler) RegisterRoutes(r fiber.Router) {
	g := r.Group("/orders")
	g.Get("/", h.guard.Organization("order.read"), h.list)
	g.Post("/", h.guard.Organization("order.create"), h.create)
	g.Post("/cashier", h.guard.Organization("order.create"), h.createCashier) // before /:id
	g.Get("/:id", h.guard.Organization("order.read"), h.get)
	g.Post("/:id/pickup", h.guard.Organization("order.pickup"), h.pickup)
}
