// Package auth is staff sign-in for the two consoles: the Admin Console (organization users, bound
// to the organization's own domain) and the Platform Console (platform users). It also serves the
// signed-in user's profile and password change. Customers have no password; their session comes
// from a driver's QR and is handled by the customer module.
//
//	dto.go      payloads and response data
//	service.go  sign-in rules, profile, password change
//	handler.go  HTTP
//	router.go   routes
package auth

import "context"

// RoleLookup resolves a user's effective roles and permission codes in a permission scope
// ("platform" or "organization"). *access.Service satisfies it.
type RoleLookup interface {
	Effective(ctx context.Context, userID, scope string) (roles []string, codes []string, err error)
}
