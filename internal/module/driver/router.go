package driver

import "github.com/gofiber/fiber/v3"

// RegisterRoutes mounts the module under /api/v1. It implements app.Module. Admin Console routes
// (ADMIN only). Reading is open to everyone who plans shifts or pays drivers; writing needs
// user.manage, the QR token driver_qr.manage.
//
//	GET    /api/v1/drivers               list (search, is_active, pagination)
//	POST   /api/v1/drivers               add a driver account
//	GET    /api/v1/drivers/:id           one driver (id = the user id)
//	PATCH  /api/v1/drivers/:id           name, display name, active flag
//	PUT    /api/v1/drivers/:id/password  set a new password
//	POST   /api/v1/drivers/:id/qr        regenerate the QR token
//	DELETE /api/v1/drivers/:id           remove (soft); 409 while a stock session is open
func (h *Handler) RegisterRoutes(r fiber.Router) {
	read := h.guard.Organization("user.read", "user.manage", "stock_session.manage_all", "payroll.read", "payroll.manage")
	manage := h.guard.Organization("user.manage")

	g := r.Group("/drivers")
	g.Get("/", read, h.list)
	g.Post("/", manage, h.create)
	g.Get("/:id", read, h.get)
	g.Patch("/:id", manage, h.update)
	g.Put("/:id/password", manage, h.setPassword)
	g.Post("/:id/qr", h.guard.Organization("driver_qr.manage"), h.rotateQR)
	g.Delete("/:id", manage, h.delete)
}
