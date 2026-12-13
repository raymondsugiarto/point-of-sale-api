package stocksession

import (
	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"

	"github.com/raymondsugiarto/point-of-sale-api/internal/apperror"
	"github.com/raymondsugiarto/point-of-sale-api/internal/authn"
	"github.com/raymondsugiarto/point-of-sale-api/internal/module/access"
	"github.com/raymondsugiarto/point-of-sale-api/internal/response"
)

// manageAll is the permission that lifts "own sessions only".
const manageAll = "stock_session.manage_all"

// Handler serves the /stock-sessions endpoints. Routes are registered in router.go.
type Handler struct {
	svc   *Service
	guard *access.Guard
}

// NewHandler builds the handler.
func NewHandler(svc *Service, guard *access.Guard) *Handler {
	return &Handler{svc: svc, guard: guard}
}

// caller reads who is acting; the route guard has already authenticated the request.
func (h *Handler) caller(c fiber.Ctx) (Caller, error) {
	all, err := h.guard.HoldsOrganization(c, manageAll)
	if err != nil {
		return Caller{}, err
	}
	return Caller{OrganizationID: authn.OrganizationID(c), UserID: authn.UserID(c), CanAll: all}, nil
}

func pathID(c fiber.Ctx) (string, error) {
	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil {
		return "", apperror.BadRequest("id must be a valid UUID")
	}
	return id, nil
}

func (h *Handler) list(c fiber.Ctx) error {
	var in ListStockSessionsInput
	if err := c.Bind().Query(&in); err != nil {
		return err
	}
	caller, err := h.caller(c)
	if err != nil {
		return err
	}
	out, err := h.svc.List(c.Context(), caller, in)
	if err != nil {
		return err
	}
	return response.OK(c, out)
}

func (h *Handler) get(c fiber.Ctx) error {
	id, err := pathID(c)
	if err != nil {
		return err
	}
	caller, err := h.caller(c)
	if err != nil {
		return err
	}
	out, err := h.svc.Get(c.Context(), caller, id)
	if err != nil {
		return err
	}
	return response.OK(c, out)
}

func (h *Handler) create(c fiber.Ctx) error {
	var in CreateStockSessionInput
	if err := c.Bind().Body(&in); err != nil {
		return err
	}
	caller, err := h.caller(c)
	if err != nil {
		return err
	}
	out, err := h.svc.Start(c.Context(), caller, in)
	if err != nil {
		return err
	}
	return response.Created(c, out)
}

func (h *Handler) update(c fiber.Ctx) error {
	id, err := pathID(c)
	if err != nil {
		return err
	}
	var in UpdateStockSessionInput
	if err := c.Bind().Body(&in); err != nil {
		return err
	}
	caller, err := h.caller(c)
	if err != nil {
		return err
	}
	out, err := h.svc.Update(c.Context(), caller, id, in)
	if err != nil {
		return err
	}
	return response.OK(c, out)
}

func (h *Handler) close(c fiber.Ctx) error {
	id, err := pathID(c)
	if err != nil {
		return err
	}
	var in CloseStockSessionInput
	if err := c.Bind().Body(&in); err != nil {
		return err
	}
	caller, err := h.caller(c)
	if err != nil {
		return err
	}
	out, err := h.svc.Close(c.Context(), caller, id, in)
	if err != nil {
		return err
	}
	return response.OK(c, out)
}
