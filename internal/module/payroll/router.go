package payroll

import "github.com/gofiber/fiber/v3"

// RegisterRoutes mounts the module under /api/v1. It implements app.Module. Admin Console routes
// (ADMIN only): reading needs payroll.read, writing payroll.manage.
//
//	GET    /api/v1/salary-components        list the pay rules
//	POST   /api/v1/salary-components        add a rule (meal, attendance, target, overtime)
//	PATCH  /api/v1/salary-components/:id    change its target / amount
//	DELETE /api/v1/salary-components/:id    delete (soft)
//
//	GET    /api/v1/payroll-settings         daily target and overtime start/block (defaults until saved)
//	PUT    /api/v1/payroll-settings         save them
//
//	GET    /api/v1/payrolls                 list saved runs (driver_id + pagination)
//	GET    /api/v1/payrolls?view=preview    what a run would pay (driver_id, date_from, date_to)
//	POST   /api/v1/payrolls                 save a run for the driver's unpaid closed sessions
//	GET    /api/v1/payrolls/:id             detail with the sessions it paid
//	PATCH  /api/v1/payrolls/:id             record the amount paid so far / notes
func (h *Handler) RegisterRoutes(r fiber.Router) {
	read := h.guard.Organization("payroll.read", "payroll.manage")
	write := h.guard.Organization("payroll.manage")

	sc := r.Group("/salary-components")
	sc.Get("/", read, h.listComponents)
	sc.Post("/", write, h.createComponent)
	sc.Patch("/:id", write, h.updateComponent)
	sc.Delete("/:id", write, h.deleteComponent)

	ps := r.Group("/payroll-settings")
	ps.Get("/", read, h.getSetting)
	ps.Put("/", write, h.saveSetting)

	g := r.Group("/payrolls")
	g.Get("/", read, h.list)
	g.Post("/", write, h.create)
	g.Get("/:id", read, h.get)
	g.Patch("/:id", write, h.update)
}
