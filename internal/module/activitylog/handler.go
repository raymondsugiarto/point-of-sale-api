package activitylog

import (
	"github.com/gofiber/fiber/v3"

	"github.com/raymondsugiarto/point-of-sale-api/internal/authn"
	"github.com/raymondsugiarto/point-of-sale-api/internal/module/access"
	"github.com/raymondsugiarto/point-of-sale-api/internal/response"
)

// Handler serves GET /activity-logs for the Admin Console. Routes are registered in router.go.
type Handler struct {
	svc   *Service
	guard *access.Guard
}

// NewHandler builds the handler.
func NewHandler(svc *Service, guard *access.Guard) *Handler {
	return &Handler{svc: svc, guard: guard}
}

// list serves the log page, and its ?view=users (the users that appear in it).
func (h *Handler) list(c fiber.Ctx) error {
	var in ListActivityLogsInput
	if err := c.Bind().Query(&in); err != nil {
		return err
	}
	if in.View == ViewUsers {
		out, err := h.svc.Users(c.Context(), authn.OrganizationID(c))
		if err != nil {
			return err
		}
		return response.OK(c, out)
	}
	out, err := h.svc.List(c.Context(), authn.OrganizationID(c), in)
	if err != nil {
		return err
	}
	return response.OK(c, out)
}
