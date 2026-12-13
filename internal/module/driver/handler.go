package driver

import (
	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"

	"github.com/raymondsugiarto/point-of-sale-api/internal/apperror"
	"github.com/raymondsugiarto/point-of-sale-api/internal/authn"
	"github.com/raymondsugiarto/point-of-sale-api/internal/module/access"
	"github.com/raymondsugiarto/point-of-sale-api/internal/response"
)

// Handler serves the /drivers endpoints. Routes are registered in router.go.
type Handler struct {
	svc   *Service
	guard *access.Guard
}

// NewHandler builds the handler.
func NewHandler(svc *Service, guard *access.Guard) *Handler {
	return &Handler{svc: svc, guard: guard}
}

func pathID(c fiber.Ctx) (string, error) {
	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil {
		return "", apperror.BadRequest("id must be a valid UUID")
	}
	return id, nil
}

func (h *Handler) list(c fiber.Ctx) error {
	var in ListDriversInput
	if err := c.Bind().Query(&in); err != nil {
		return err
	}
	out, err := h.svc.List(c.Context(), authn.OrganizationID(c), in)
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
	out, err := h.svc.Get(c.Context(), authn.OrganizationID(c), id)
	if err != nil {
		return err
	}
	return response.OK(c, out)
}

func (h *Handler) create(c fiber.Ctx) error {
	var in CreateDriverInput
	if err := c.Bind().Body(&in); err != nil {
		return err
	}
	out, err := h.svc.Create(c.Context(), authn.OrganizationID(c), in)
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
	var in UpdateDriverInput
	if err := c.Bind().Body(&in); err != nil {
		return err
	}
	out, err := h.svc.Update(c.Context(), authn.OrganizationID(c), id, in)
	if err != nil {
		return err
	}
	return response.OK(c, out)
}

func (h *Handler) setPassword(c fiber.Ctx) error {
	id, err := pathID(c)
	if err != nil {
		return err
	}
	var in SetDriverPasswordInput
	if err := c.Bind().Body(&in); err != nil {
		return err
	}
	if err := h.svc.SetPassword(c.Context(), authn.OrganizationID(c), id, in); err != nil {
		return err
	}
	return response.Message(c, "password updated")
}

func (h *Handler) rotateQR(c fiber.Ctx) error {
	id, err := pathID(c)
	if err != nil {
		return err
	}
	out, err := h.svc.RotateQR(c.Context(), authn.OrganizationID(c), authn.UserID(c), id)
	if err != nil {
		return err
	}
	return response.OK(c, out)
}

func (h *Handler) delete(c fiber.Ctx) error {
	id, err := pathID(c)
	if err != nil {
		return err
	}
	if err := h.svc.Delete(c.Context(), authn.OrganizationID(c), id); err != nil {
		return err
	}
	return response.Message(c, "driver deleted")
}
