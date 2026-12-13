package access

import (
	"context"
	"slices"

	"github.com/gofiber/fiber/v3"

	"github.com/raymondsugiarto/point-of-sale-api/internal/apperror"
	"github.com/raymondsugiarto/point-of-sale-api/internal/authn"
)

// EffectiveLoader resolves a user's active role names and the permission codes they hold in one
// scope (*Service satisfies it).
type EffectiveLoader interface {
	Effective(ctx context.Context, userID, scope string) ([]string, []string, error)
}

// Guard builds the route guards: sign-in (staff token of the right console) plus permission.
type Guard struct {
	src    EffectiveLoader
	issuer *authn.Issuer
}

// NewGuard wires the guards. issuer verifies tokens; src loads the caller's permissions.
func NewGuard(src EffectiveLoader, issuer *authn.Issuer) *Guard {
	return &Guard{src: src, issuer: issuer}
}

// Platform guards a Platform Console route: the caller must be signed in as a platform (ADMIN)
// user holding at least one of codes in the platform scope, otherwise 401/403. ROOT holds every
// active code; inactive roles and permissions grant nothing.
func (g *Guard) Platform(codes ...string) fiber.Handler {
	return g.guard(authn.TypeAdmin, ScopePlatform, codes)
}

// Organization guards an Admin Console route: the caller must be signed in as an organization
// (COMPANY) user holding at least one of codes in the organization scope.
func (g *Guard) Organization(codes ...string) fiber.Handler {
	return g.guard(authn.TypeCompany, ScopeOrganization, codes)
}

// HoldsOrganization reports whether the signed-in organization user holds code. Handlers use it to
// widen what a route returns (an admin sees every driver's sessions, a driver only their own).
// Call it after a guard has authenticated the request.
func (g *Guard) HoldsOrganization(c fiber.Ctx, code string) (bool, error) {
	_, held, err := g.src.Effective(c.Context(), authn.UserID(c), ScopeOrganization)
	if err != nil {
		return false, apperror.Internal(err)
	}
	return slices.Contains(held, code), nil
}

func (g *Guard) guard(userType, scope string, codes []string) fiber.Handler {
	return func(c fiber.Ctx) error {
		if err := authn.Authenticate(c, g.issuer, userType); err != nil {
			return err
		}
		_, held, err := g.src.Effective(c.Context(), authn.UserID(c), scope)
		if err != nil {
			return apperror.Internal(err)
		}
		for _, code := range codes {
			if slices.Contains(held, code) {
				return c.Next()
			}
		}
		return apperror.Forbidden("forbidden")
	}
}
