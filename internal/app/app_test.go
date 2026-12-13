package app_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/raymondsugiarto/point-of-sale-api/config"
	"github.com/raymondsugiarto/point-of-sale-api/internal/app"
	"github.com/raymondsugiarto/point-of-sale-api/internal/apperror"
	"github.com/raymondsugiarto/point-of-sale-api/internal/pagination"
	"github.com/raymondsugiarto/point-of-sale-api/internal/response"
)

// probe is a throwaway module that exercises the shared plumbing: binding, validation, the
// envelope and the error handler.
type probe struct{}

type probeInput struct {
	Name string `json:"name" validate:"required,min=2"`
}

type probeListInput struct {
	pagination.Input
}

func (probe) RegisterRoutes(r fiber.Router) {
	g := r.Group("/probes")
	g.Get("/", func(c fiber.Ctx) error {
		var in probeListInput
		if err := c.Bind().Query(&in); err != nil {
			return err
		}
		in.Normalize()
		return response.OK(c, pagination.NewList([]string{"a"}, in.Input, 1))
	})
	g.Post("/", func(c fiber.Ctx) error {
		var in probeInput
		if err := c.Bind().Body(&in); err != nil {
			return err
		}
		return response.Created(c, in)
	})
	g.Get("/conflict", func(fiber.Ctx) error { return apperror.Conflict("already there") })
	g.Get("/boom", func(fiber.Ctx) error { return errors.New("secret internal detail") })
}

type downChecker struct{}

func (downChecker) Name() string                { return "database" }
func (downChecker) Check(context.Context) error { return errors.New("connection refused") }

func newTestServer(t *testing.T, checkers ...app.Checker) *app.App {
	t.Helper()
	// The tracked templates, so tests don't depend on per-machine config/resources.
	t.Setenv("CONFIG_DIR", "example")
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	return app.New(cfg, log, app.NewHealth(checkers...), probe{})
}

type envelope struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Errors  []struct {
		Field   string `json:"field"`
		Message string `json:"message"`
	} `json:"errors"`
	Data      json.RawMessage `json:"data"`
	Timestamp time.Time       `json:"timestamp"`
	requestID string
}

func do(t *testing.T, s *app.App, method, path, body string) (int, envelope) {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := s.Fiber().Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()

	var raw map[string]json.RawMessage
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		t.Fatalf("decode %s %s: %v", method, path, err)
	}
	// Every response carries the full envelope; errors is an array, never null.
	for _, key := range []string{"code", "message", "errors", "timestamp"} {
		if _, ok := raw[key]; !ok {
			t.Fatalf("%s %s: missing %q in %v", method, path, key, raw)
		}
	}
	if string(raw["errors"]) == "null" {
		t.Fatalf("%s %s: errors is null", method, path)
	}
	b, _ := json.Marshal(raw)
	var env envelope
	if err := json.Unmarshal(b, &env); err != nil {
		t.Fatal(err)
	}
	env.requestID = resp.Header.Get("X-Request-ID")
	return resp.StatusCode, env
}

func TestEnvelopeAndErrors(t *testing.T) {
	s := newTestServer(t)

	t.Run("create returns 201 with the SUCCESS envelope", func(t *testing.T) {
		status, env := do(t, s, http.MethodPost, "/api/v1/probes", `{"name":"Ada"}`)
		if status != http.StatusCreated || env.Code != "SUCCESS" || len(env.Errors) != 0 || env.Timestamp.IsZero() {
			t.Fatalf("status = %d, env = %+v", status, env)
		}
	})

	t.Run("list returns items and pagination", func(t *testing.T) {
		status, env := do(t, s, http.MethodGet, "/api/v1/probes?page=1&page_size=5", "")
		var out struct {
			Items      []json.RawMessage `json:"items"`
			Pagination struct {
				PageSize   int `json:"page_size"`
				TotalItems int `json:"total_items"`
			} `json:"pagination"`
		}
		if err := json.Unmarshal(env.Data, &out); err != nil {
			t.Fatal(err)
		}
		if status != http.StatusOK || len(out.Items) != 1 || out.Pagination.PageSize != 5 || out.Pagination.TotalItems != 1 {
			t.Fatalf("status = %d, data = %s", status, env.Data)
		}
	})

	t.Run("page_size over the limit returns 422", func(t *testing.T) {
		status, env := do(t, s, http.MethodGet, "/api/v1/probes?page_size=1000", "")
		if status != http.StatusUnprocessableEntity || env.Errors[0].Field != "page_size" {
			t.Fatalf("status = %d, env = %+v", status, env)
		}
	})

	t.Run("validation errors return 422 with field names and no data", func(t *testing.T) {
		status, env := do(t, s, http.MethodPost, "/api/v1/probes", `{"name":"A"}`)
		if status != http.StatusUnprocessableEntity || env.Code != "VALIDATION_ERROR" || env.Errors[0].Field != "name" {
			t.Fatalf("status = %d, env = %+v", status, env)
		}
		if len(env.Data) != 0 {
			t.Errorf("error response must omit data, got %s", env.Data)
		}
		if env.requestID == "" {
			t.Error("missing X-Request-ID header")
		}
	})

	t.Run("malformed JSON returns 400", func(t *testing.T) {
		if status, env := do(t, s, http.MethodPost, "/api/v1/probes", `{"name":`); status != http.StatusBadRequest || env.Code != "BAD_REQUEST" {
			t.Fatalf("status = %d, env = %+v", status, env)
		}
	})

	t.Run("apperror keeps its status", func(t *testing.T) {
		if status, env := do(t, s, http.MethodGet, "/api/v1/probes/conflict", ""); status != http.StatusConflict || env.Code != "CONFLICT" {
			t.Fatalf("status = %d, env = %+v", status, env)
		}
	})

	t.Run("unexpected errors are 500 and never leak details", func(t *testing.T) {
		status, env := do(t, s, http.MethodGet, "/api/v1/probes/boom", "")
		if status != http.StatusInternalServerError || env.Code != "INTERNAL_ERROR" || strings.Contains(env.Message, "secret") {
			t.Fatalf("status = %d, env = %+v", status, env)
		}
	})

	t.Run("unknown route returns the standard 404 envelope", func(t *testing.T) {
		if status, env := do(t, s, http.MethodGet, "/nope", ""); status != http.StatusNotFound || env.Code != "NOT_FOUND" {
			t.Fatalf("status = %d, env = %+v", status, env)
		}
	})
}

func TestHealth(t *testing.T) {
	t.Run("healthz is always up", func(t *testing.T) {
		if status, env := do(t, newTestServer(t, downChecker{}), http.MethodGet, "/healthz", ""); status != http.StatusOK || env.Code != "SUCCESS" {
			t.Fatalf("status = %d, env = %+v", status, env)
		}
	})
	t.Run("readyz is 503 when a dependency is down", func(t *testing.T) {
		if status, env := do(t, newTestServer(t, downChecker{}), http.MethodGet, "/readyz", ""); status != http.StatusServiceUnavailable || env.Code != "SERVICE_UNAVAILABLE" {
			t.Fatalf("status = %d, env = %+v", status, env)
		}
	})
	t.Run("readyz is 200 without failing dependencies", func(t *testing.T) {
		if status, _ := do(t, newTestServer(t), http.MethodGet, "/readyz", ""); status != http.StatusOK {
			t.Fatalf("status = %d", status)
		}
	})
}
