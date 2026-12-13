package customer

import (
	"github.com/gofiber/fiber/v3"

	"github.com/raymondsugiarto/point-of-sale-api/internal/authn"
)

// RegisterRoutes mounts the module under /api/v1. It implements app.Module. The organization of
// the public routes comes from the domain the request is made on.
//
//	POST /api/v1/customer/sign-up        public: name + phone number; creates the customer, returns the session
//	POST /api/v1/customer/sign-in        public: phone number only (no code yet); returns the session
//	GET  /api/v1/customer/drivers/:token public: whose QR this is (driver + organization name)
//
//	Customer session (actor CUSTOMER) required:
//	GET  /api/v1/customer/me             name, phone, points
//	GET  /api/v1/customer/items          what can be ordered (active items, active variants, price)
//	POST /api/v1/customer/orders         order for the driver of a QR token; paid at pickup
//	GET  /api/v1/customer/orders         own orders, newest first
//	GET  /api/v1/customer/rewards        rewards still redeemable, cheapest first
//	POST /api/v1/customer/rewards/:id/redeem   spend points on a reward; returns the redemption code
//	GET  /api/v1/customer/redemptions    own redemptions, newest first
//
//	Admin Console (customer.read):
//	GET  /api/v1/customers               registered customers with points and order totals (search, pagination)
//	GET  /api/v1/customers/:id           one customer; their transactions are GET /orders?customer_id=
func (h *Handler) RegisterRoutes(r fiber.Router) {
	staff := r.Group("/customers")
	staff.Get("/", h.guard.Organization("customer.read"), h.adminList)
	staff.Get("/:id", h.guard.Organization("customer.read"), h.adminGet)

	g := r.Group("/customer")
	g.Post("/sign-up", h.signUp)
	g.Post("/sign-in", h.signIn)
	g.Get("/drivers/:token", h.driverInfo)

	own := authn.Customer(h.issuer)
	g.Get("/me", own, h.me)
	g.Get("/items", own, h.items)
	g.Post("/orders", own, h.placeOrder)
	g.Get("/orders", own, h.orders)
	g.Get("/rewards", own, h.rewards)
	g.Post("/rewards/:id/redeem", own, h.redeem)
	g.Get("/redemptions", own, h.redemptions)
}
