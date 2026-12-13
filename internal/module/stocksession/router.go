package stocksession

import "github.com/gofiber/fiber/v3"

// RegisterRoutes mounts the module under /api/v1. It implements app.Module. Admin Console routes
// (organization users). Reading needs stock_session.read, writing stock_session.manage; a driver
// only sees and changes their own sessions unless they hold stock_session.manage_all.
//
//	GET    /api/v1/stock-sessions            list (status, driver_id, date_from, date_to + pagination)
//	POST   /api/v1/stock-sessions            Start Shift: what the driver carries
//	GET    /api/v1/stock-sessions/:id        detail with the carried items
//	PATCH  /api/v1/stock-sessions/:id        change notes / carried quantities while OPEN
//	POST   /api/v1/stock-sessions/:id/close  Close Shift: what came back
func (h *Handler) RegisterRoutes(r fiber.Router) {
	g := r.Group("/stock-sessions")
	read := h.guard.Organization("stock_session.read", "stock_session.manage")
	write := h.guard.Organization("stock_session.manage")
	g.Get("/", read, h.list)
	g.Post("/", write, h.create)
	g.Get("/:id", read, h.get)
	g.Patch("/:id", write, h.update)
	g.Post("/:id/close", write, h.close)
}
