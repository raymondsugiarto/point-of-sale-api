package authn_test

import (
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v3"

	"github.com/raymondsugiarto/point-of-sale-api/internal/apperror"
	"github.com/raymondsugiarto/point-of-sale-api/internal/authn"
)

func TestStaffGuard(t *testing.T) {
	t.Parallel()
	issuer := authn.NewIssuer("test-secret", 0)
	mint := func(userType, actor string) string {
		raw, _, err := issuer.IssueActor("u1", "o1", userType, actor)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}

	app := fiber.New(fiber.Config{ErrorHandler: func(c fiber.Ctx, err error) error {
		status := fiber.StatusInternalServerError
		if e, ok := err.(*apperror.Error); ok {
			status = e.Status
		}
		return c.SendStatus(status)
	}})
	ok := func(c fiber.Ctx) error { return c.SendString(authn.UserType(c)) }
	app.Get("/company", authn.Staff(issuer, authn.TypeCompany), ok)
	app.Get("/platform", authn.Staff(issuer, authn.TypeAdmin), ok)

	tests := []struct {
		name, path, token string
		want              int
	}{
		{"company staff on company console", "/company", mint(authn.TypeCompany, authn.ActorStaff), 200},
		{"platform staff on platform console", "/platform", mint(authn.TypeAdmin, authn.ActorStaff), 200},
		{"platform staff on company console", "/company", mint(authn.TypeAdmin, authn.ActorStaff), 403},
		{"company staff on platform console", "/platform", mint(authn.TypeCompany, authn.ActorStaff), 403},
		{"customer session on company console", "/company", mint(authn.TypeCompany, authn.ActorCustomer), 403},
		{"customer session on platform console", "/platform", mint(authn.TypeCompany, authn.ActorCustomer), 403},
		{"no token", "/platform", "", 401},
		{"garbage token", "/platform", "nope", 401},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			req := httptest.NewRequestWithContext(t.Context(), "GET", tt.path, nil)
			if tt.token != "" {
				req.Header.Set("Authorization", "Bearer "+tt.token)
			}
			resp, err := app.Test(req)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = resp.Body.Close() }()
			if resp.StatusCode != tt.want {
				t.Fatalf("status = %d, want %d", resp.StatusCode, tt.want)
			}
		})
	}
}

func TestCustomerGuard(t *testing.T) {
	t.Parallel()
	issuer := authn.NewIssuer("test-secret", 0)
	mint := func(actor string) string {
		raw, _, err := issuer.IssueActor("u1", "o1", authn.TypeCompany, actor)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	app := fiber.New(fiber.Config{ErrorHandler: func(c fiber.Ctx, err error) error {
		status := fiber.StatusInternalServerError
		if e, ok := err.(*apperror.Error); ok {
			status = e.Status
		}
		return c.SendStatus(status)
	}})
	app.Get("/me", authn.Customer(issuer), func(c fiber.Ctx) error {
		return c.SendString(authn.UserID(c) + "@" + authn.OrganizationID(c))
	})

	tests := []struct {
		name, token string
		want        int
	}{
		{"customer session", mint(authn.ActorCustomer), 200},
		{"staff token on the customer area", mint(authn.ActorStaff), 403},
		{"no token", "", 401},
		{"garbage token", "nope", 401},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			req := httptest.NewRequestWithContext(t.Context(), "GET", "/me", nil)
			if tt.token != "" {
				req.Header.Set("Authorization", "Bearer "+tt.token)
			}
			resp, err := app.Test(req)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = resp.Body.Close() }()
			if resp.StatusCode != tt.want {
				t.Fatalf("status = %d, want %d", resp.StatusCode, tt.want)
			}
		})
	}
}
