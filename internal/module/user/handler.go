package user

import (
	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"

	"github.com/raymondsugiarto/point-of-sale-api/internal/apperror"
	"github.com/raymondsugiarto/point-of-sale-api/internal/module/access"
	"github.com/raymondsugiarto/point-of-sale-api/internal/response"
)

// Handler serves the staff endpoints nested under /organizations/:organization_id/users.
type Handler struct {
	svc   *Service
	guard *access.Guard
}

// NewHandler builds the handler.
func NewHandler(svc *Service, guard *access.Guard) *Handler {
	return &Handler{svc: svc, guard: guard}
}

func pathUUID(c fiber.Ctx, name string) (string, error) {
	v := c.Params(name)
	if _, err := uuid.Parse(v); err != nil {
		return "", apperror.BadRequest(name + " must be a valid UUID")
	}
	return v, nil
}

func (h *Handler) list(c fiber.Ctx) error {
	orgID, err := pathUUID(c, "organization_id")
	if err != nil {
		return err
	}
	out, err := h.svc.ListStaff(c.Context(), orgID)
	if err != nil {
		return err
	}
	return response.OK(c, out)
}

func (h *Handler) create(c fiber.Ctx) error {
	orgID, err := pathUUID(c, "organization_id")
	if err != nil {
		return err
	}
	var in CreateStaffInput
	if err := c.Bind().Body(&in); err != nil {
		return err
	}
	out, err := h.svc.CreateStaff(c.Context(), orgID, in)
	if err != nil {
		return err
	}
	return response.Created(c, out)
}

func (h *Handler) update(c fiber.Ctx) error {
	orgID, err := pathUUID(c, "organization_id")
	if err != nil {
		return err
	}
	id, err := pathUUID(c, "id")
	if err != nil {
		return err
	}
	var in UpdateStaffInput
	if err := c.Bind().Body(&in); err != nil {
		return err
	}
	if err := h.svc.SetPassword(c.Context(), orgID, id, in); err != nil {
		return err
	}
	return response.Message(c, "password updated")
}

func (h *Handler) delete(c fiber.Ctx) error {
	orgID, err := pathUUID(c, "organization_id")
	if err != nil {
		return err
	}
	id, err := pathUUID(c, "id")
	if err != nil {
		return err
	}
	if err := h.svc.DeleteStaff(c.Context(), orgID, id); err != nil {
		return err
	}
	return response.Message(c, "user deleted")
}
