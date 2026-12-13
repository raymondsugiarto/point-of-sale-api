package auth

import (
	"context"

	"github.com/gofiber/fiber/v3"

	"github.com/raymondsugiarto/point-of-sale-api/internal/apperror"
	"github.com/raymondsugiarto/point-of-sale-api/internal/authn"
	"github.com/raymondsugiarto/point-of-sale-api/internal/module/organization"
	"github.com/raymondsugiarto/point-of-sale-api/internal/response"
)

// DomainLookup maps the domain a request comes from to an organization id ("" when the domain
// belongs to none). *organization.Resolver satisfies it.
type DomainLookup interface {
	OrganizationIDForHost(ctx context.Context, host string) (string, error)
}

// Handler serves the /auth endpoints. Routes are registered in router.go.
type Handler struct {
	svc    *Service
	issuer *authn.Issuer
	domain DomainLookup
}

// NewHandler builds the handler.
func NewHandler(svc *Service, issuer *authn.Issuer, domain DomainLookup) *Handler {
	return &Handler{svc: svc, issuer: issuer, domain: domain}
}

// login signs in an organization user; on an organization's own domain only that organization's
// users get through.
func (h *Handler) login(c fiber.Ctx) error {
	var in LoginInput
	if err := c.Bind().Body(&in); err != nil {
		return err
	}
	orgID, err := h.domain.OrganizationIDForHost(c.Context(), organization.RequestHost(c))
	if err != nil {
		return apperror.Internal(err)
	}
	out, err := h.svc.Login(c.Context(), in, authn.TypeCompany, orgID)
	if err != nil {
		return err
	}
	return response.OK(c, out)
}

// platformLogin signs in a platform user; the Platform Console is not bound to a domain.
func (h *Handler) platformLogin(c fiber.Ctx) error {
	var in LoginInput
	if err := c.Bind().Body(&in); err != nil {
		return err
	}
	out, err := h.svc.Login(c.Context(), in, authn.TypeAdmin, "")
	if err != nil {
		return err
	}
	return response.OK(c, out)
}

// me serves the profile of either console's user.
func (h *Handler) me(c fiber.Ctx) error {
	if err := authn.Authenticate(c, h.issuer, ""); err != nil {
		return err
	}
	out, err := h.svc.Me(c.Context(), authn.UserID(c), authn.UserType(c))
	if err != nil {
		return err
	}
	return response.OK(c, out)
}

func (h *Handler) changePassword(c fiber.Ctx) error {
	if err := authn.Authenticate(c, h.issuer, ""); err != nil {
		return err
	}
	var in ChangePasswordInput
	if err := c.Bind().Body(&in); err != nil {
		return err
	}
	if err := h.svc.ChangePassword(c.Context(), authn.UserID(c), in); err != nil {
		return err
	}
	return response.Message(c, "password changed")
}
