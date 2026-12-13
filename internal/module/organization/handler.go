package organization

import (
	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"

	"github.com/raymondsugiarto/point-of-sale-api/internal/apperror"
	"github.com/raymondsugiarto/point-of-sale-api/internal/module/access"
	"github.com/raymondsugiarto/point-of-sale-api/internal/response"
)

// Handler serves the /organizations endpoints and the public /branding. Routes are in router.go.
type Handler struct {
	svc      *Service
	resolver *Resolver
	guard    *access.Guard
}

// NewHandler builds the handler.
func NewHandler(svc *Service, resolver *Resolver, guard *access.Guard) *Handler {
	return &Handler{svc: svc, resolver: resolver, guard: guard}
}

func pathID(c fiber.Ctx) (string, error) {
	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil {
		return "", apperror.BadRequest("id must be a valid UUID")
	}
	return id, nil
}

// list serves GET /organizations, and its ?view=summary.
func (h *Handler) list(c fiber.Ctx) error {
	var in ListOrganizationsInput
	if err := c.Bind().Query(&in); err != nil {
		return err
	}
	if in.View == ViewSummary {
		out, err := h.svc.Summary(c.Context())
		if err != nil {
			return err
		}
		return response.OK(c, out)
	}
	out, err := h.svc.List(c.Context(), in)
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
	out, err := h.svc.Get(c.Context(), id)
	if err != nil {
		return err
	}
	return response.OK(c, out)
}

func (h *Handler) create(c fiber.Ctx) error {
	var in CreateOrganizationInput
	if err := c.Bind().Body(&in); err != nil {
		return err
	}
	out, err := h.svc.Create(c.Context(), in)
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
	var in UpdateOrganizationInput
	if err := c.Bind().Body(&in); err != nil {
		return err
	}
	out, err := h.svc.Update(c.Context(), id, in)
	if err != nil {
		return err
	}
	return response.OK(c, out)
}

// branding serves GET /branding: the organization of the domain the browser is on (public).
func (h *Handler) branding(c fiber.Ctx) error {
	org, err := h.resolver.Resolve(c.Context(), RequestHost(c))
	if err != nil {
		return apperror.Internal(err)
	}
	// Varies by origin; a short private cache keeps reloads cheap.
	c.Set(fiber.HeaderVary, "Origin")
	c.Set(fiber.HeaderCacheControl, "private, max-age=60")
	if org == nil {
		return response.OK(c, BrandingOutput{})
	}
	return response.OK(c, BrandingOutput{Organization: &BrandingOrganization{
		ID: org.ID, Code: org.Code, Name: org.Name, Origin: org.Origin, Timezone: org.Timezone,
	}})
}
