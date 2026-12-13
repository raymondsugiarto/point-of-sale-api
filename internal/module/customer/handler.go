package customer

import (
	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"

	"github.com/raymondsugiarto/point-of-sale-api/internal/apperror"
	"github.com/raymondsugiarto/point-of-sale-api/internal/authn"
	"github.com/raymondsugiarto/point-of-sale-api/internal/module/access"
	"github.com/raymondsugiarto/point-of-sale-api/internal/module/order"
	"github.com/raymondsugiarto/point-of-sale-api/internal/module/organization"
	"github.com/raymondsugiarto/point-of-sale-api/internal/module/reward"
	"github.com/raymondsugiarto/point-of-sale-api/internal/response"
)

// Handler serves the /customer endpoints. Routes are registered in router.go.
type Handler struct {
	svc    *Service
	issuer *authn.Issuer
	guard  *access.Guard
}

// NewHandler builds the handler; issuer guards the routes that need a customer session and guard
// the Admin Console routes.
func NewHandler(svc *Service, issuer *authn.Issuer, guard *access.Guard) *Handler {
	return &Handler{svc: svc, issuer: issuer, guard: guard}
}

// signUp registers a customer of the organization of the domain the request comes from.
func (h *Handler) signUp(c fiber.Ctx) error {
	var in SignUpCustomerInput
	if err := c.Bind().Body(&in); err != nil {
		return err
	}
	out, err := h.svc.SignUp(c.Context(), organization.RequestHost(c), in)
	if err != nil {
		return err
	}
	return response.Created(c, out)
}

// signIn opens the session of an existing customer by phone number.
func (h *Handler) signIn(c fiber.Ctx) error {
	var in SignInCustomerInput
	if err := c.Bind().Body(&in); err != nil {
		return err
	}
	out, err := h.svc.SignIn(c.Context(), organization.RequestHost(c), in)
	if err != nil {
		return err
	}
	return response.OK(c, out)
}

// driverInfo tells whose QR a token is.
func (h *Handler) driverInfo(c fiber.Ctx) error {
	out, err := h.svc.DriverInfo(c.Context(), organization.RequestHost(c), c.Params("token"))
	if err != nil {
		return err
	}
	return response.OK(c, out)
}

func (h *Handler) me(c fiber.Ctx) error {
	out, err := h.svc.Me(c.Context(), authn.OrganizationID(c), authn.UserID(c))
	if err != nil {
		return err
	}
	return response.OK(c, out)
}

func (h *Handler) items(c fiber.Ctx) error {
	out, err := h.svc.Items(c.Context(), authn.OrganizationID(c))
	if err != nil {
		return err
	}
	return response.OK(c, out)
}

func (h *Handler) placeOrder(c fiber.Ctx) error {
	var in PlaceOrderInput
	if err := c.Bind().Body(&in); err != nil {
		return err
	}
	out, err := h.svc.PlaceOrder(c.Context(), authn.OrganizationID(c), authn.UserID(c), in)
	if err != nil {
		return err
	}
	return response.Created(c, out)
}

func (h *Handler) orders(c fiber.Ctx) error {
	var in order.ListOrdersInput
	if err := c.Bind().Query(&in); err != nil {
		return err
	}
	out, err := h.svc.Orders(c.Context(), authn.OrganizationID(c), authn.UserID(c), in)
	if err != nil {
		return err
	}
	return response.OK(c, out)
}

// adminList lists the organization's customers for the Admin Console.
func (h *Handler) adminList(c fiber.Ctx) error {
	var in ListCustomersInput
	if err := c.Bind().Query(&in); err != nil {
		return err
	}
	out, err := h.svc.List(c.Context(), authn.OrganizationID(c), in)
	if err != nil {
		return err
	}
	return response.OK(c, out)
}

func (h *Handler) adminGet(c fiber.Ctx) error {
	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil {
		return apperror.BadRequest("id must be a valid UUID")
	}
	out, err := h.svc.Get(c.Context(), authn.OrganizationID(c), id)
	if err != nil {
		return err
	}
	return response.OK(c, out)
}

func (h *Handler) rewards(c fiber.Ctx) error {
	out, err := h.svc.Rewards(c.Context(), authn.OrganizationID(c))
	if err != nil {
		return err
	}
	return response.OK(c, out)
}

func (h *Handler) redeem(c fiber.Ctx) error {
	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil {
		return apperror.BadRequest("id must be a valid UUID")
	}
	out, err := h.svc.Redeem(c.Context(), authn.OrganizationID(c), authn.UserID(c), id)
	if err != nil {
		return err
	}
	return response.Created(c, out)
}

func (h *Handler) redemptions(c fiber.Ctx) error {
	var in reward.ListRedemptionsInput
	if err := c.Bind().Query(&in); err != nil {
		return err
	}
	out, err := h.svc.Redemptions(c.Context(), authn.OrganizationID(c), authn.UserID(c), in)
	if err != nil {
		return err
	}
	return response.OK(c, out)
}
