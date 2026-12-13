// Package authn issues and verifies login tokens and guards routes by who is calling. It is a
// leaf package (it imports no module), so every module router can use it without import cycles.
//
// A token carries who the caller is (user, organization, user type) and which door they came
// through (actor). Console guards accept staff tokens only, so a customer session never opens a
// console route.
package authn

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/golang-jwt/jwt/v5"

	"github.com/raymondsugiarto/point-of-sale-api/internal/apperror"
)

// User types (user.user_type). A platform user has no organization; every organization user
// (Admin Organisasi, Driver, Customer) is COMPANY and is told apart by role and profile tables.
const (
	TypeAdmin   = "ADMIN"
	TypeCompany = "COMPANY"
)

// Actors (token claim "act").
const (
	ActorStaff    = "STAFF"
	ActorCustomer = "CUSTOMER"
)

// Keys under which the guards store the caller on the request.
const (
	LocalUserID         = "user_id"
	LocalOrganizationID = "organization_id"
	LocalUserType       = "user_type"
)

// Claims is the token payload.
type Claims struct {
	OrganizationID string `json:"org"`
	UserType       string `json:"utp"`
	Actor          string `json:"act"`
	jwt.RegisteredClaims
}

// Errors returned by Verify.
var (
	ErrExpired = errors.New("authn: token expired")
	ErrInvalid = errors.New("authn: invalid token")
)

// Issuer signs and verifies HS256 tokens.
type Issuer struct {
	secret []byte
	ttl    time.Duration
}

// NewIssuer builds an Issuer; ttl <= 0 falls back to 24h.
func NewIssuer(secret string, ttl time.Duration) *Issuer {
	if ttl <= 0 {
		ttl = 24 * time.Hour
	}
	return &Issuer{secret: []byte(secret), ttl: ttl}
}

// Issue mints a staff token.
func (i *Issuer) Issue(userID, organizationID, userType string) (string, time.Time, error) {
	return i.IssueActor(userID, organizationID, userType, ActorStaff)
}

// IssueActor mints a token for the given actor.
func (i *Issuer) IssueActor(userID, organizationID, userType, actor string) (string, time.Time, error) {
	now := time.Now().UTC()
	exp := now.Add(i.ttl)
	claims := Claims{
		OrganizationID: organizationID,
		UserType:       userType,
		Actor:          actor,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   userID,
			Issuer:    "point-of-sale-api",
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(exp),
		},
	}
	signed, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(i.secret)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("sign token: %w", err)
	}
	return signed, exp, nil
}

// Verify parses and validates a token.
func (i *Issuer) Verify(raw string) (*Claims, error) {
	c := &Claims{}
	_, err := jwt.ParseWithClaims(raw, c, func(t *jwt.Token) (any, error) {
		if t.Method.Alg() != jwt.SigningMethodHS256.Alg() {
			return nil, ErrInvalid
		}
		return i.secret, nil
	})
	if err != nil {
		if errors.Is(err, jwt.ErrTokenExpired) {
			return nil, ErrExpired
		}
		return nil, ErrInvalid
	}
	return c, nil
}

// Authenticate checks the request carries a staff token of the wanted user type (ADMIN for the
// Platform Console, COMPANY for the Admin Console; "" = either) and stores user id, organization id and user
// type on the request. It does not call Next; guards that add checks (access.Guard) build on it.
func Authenticate(c fiber.Ctx, issuer *Issuer, want string) error {
	raw := c.Get(fiber.HeaderAuthorization)
	scheme, token, ok := strings.Cut(raw, " ")
	if raw == "" || !ok || !strings.EqualFold(scheme, "Bearer") {
		return apperror.Unauthorized("missing or malformed Authorization header")
	}
	claims, err := issuer.Verify(token)
	if err != nil {
		return apperror.Unauthorized("invalid or expired token")
	}
	if claims.Actor != ActorStaff || (want != "" && claims.UserType != want) {
		return apperror.Forbidden("forbidden")
	}
	c.Locals(LocalUserID, claims.Subject)
	c.Locals(LocalOrganizationID, claims.OrganizationID)
	c.Locals(LocalUserType, claims.UserType)
	return nil
}

// Staff is the sign-in-only route guard: Authenticate, then the rest of the chain.
func Staff(issuer *Issuer, want string) fiber.Handler {
	return func(c fiber.Ctx) error {
		if err := Authenticate(c, issuer, want); err != nil {
			return err
		}
		return c.Next()
	}
}

// AuthenticateCustomer checks the request carries a customer session (actor CUSTOMER) and stores
// the customer's user id and organization id on the request. Staff tokens are refused here just as
// customer tokens are refused by Authenticate.
func AuthenticateCustomer(c fiber.Ctx, issuer *Issuer) error {
	raw := c.Get(fiber.HeaderAuthorization)
	scheme, token, ok := strings.Cut(raw, " ")
	if raw == "" || !ok || !strings.EqualFold(scheme, "Bearer") {
		return apperror.Unauthorized("missing or malformed Authorization header")
	}
	claims, err := issuer.Verify(token)
	if err != nil {
		return apperror.Unauthorized("invalid or expired token")
	}
	if claims.Actor != ActorCustomer {
		return apperror.Forbidden("forbidden")
	}
	c.Locals(LocalUserID, claims.Subject)
	c.Locals(LocalOrganizationID, claims.OrganizationID)
	c.Locals(LocalUserType, claims.UserType)
	return nil
}

// Customer is the route guard of the customer area: AuthenticateCustomer, then the rest of the chain.
func Customer(issuer *Issuer) fiber.Handler {
	return func(c fiber.Ctx) error {
		if err := AuthenticateCustomer(c, issuer); err != nil {
			return err
		}
		return c.Next()
	}
}

// UserID is the signed-in user's id ("" outside a guarded route).
func UserID(c fiber.Ctx) string { v, _ := c.Locals(LocalUserID).(string); return v }

// OrganizationID is the signed-in user's organization id ("" for a platform user).
func OrganizationID(c fiber.Ctx) string { v, _ := c.Locals(LocalOrganizationID).(string); return v }

// UserType is the signed-in user's type.
func UserType(c fiber.Ctx) string { v, _ := c.Locals(LocalUserType).(string); return v }
