package reward

import "github.com/gofiber/fiber/v3"

// RegisterRoutes mounts the module under /api/v1. It implements app.Module. Admin Console routes
// (organization users); reading needs reward.read, writing reward.manage. Customers list and
// redeem rewards through /customer/rewards (customer module), which calls this service.
//
//	GET    /api/v1/rewards         list (search, is_active + pagination), cheapest first
//	POST   /api/v1/rewards         create
//	GET    /api/v1/rewards/:id     detail
//	PATCH  /api/v1/rewards/:id     partial update
//	DELETE /api/v1/rewards/:id     delete (soft)
//	GET    /api/v1/redemptions     redemptions of all customers, newest first (redemption.read)
func (h *Handler) RegisterRoutes(r fiber.Router) {
	g := r.Group("/rewards")
	g.Get("/", h.guard.Organization("reward.read", "reward.manage"), h.list)
	g.Post("/", h.guard.Organization("reward.manage"), h.create)
	g.Get("/:id", h.guard.Organization("reward.read", "reward.manage"), h.get)
	g.Patch("/:id", h.guard.Organization("reward.manage"), h.update)
	g.Delete("/:id", h.guard.Organization("reward.manage"), h.delete)

	r.Get("/redemptions", h.guard.Organization("redemption.read"), h.listRedemptions)
}
