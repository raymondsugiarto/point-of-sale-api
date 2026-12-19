// Package sentryx wires Sentry error reporting. It is a no-op when no DSN is configured, so local
// development and tests never send events.
package sentryx

import (
	"fmt"
	"time"

	"github.com/getsentry/sentry-go"
	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/requestid"

	"github.com/raymondsugiarto/point-of-sale-api/config"
)

const hubKey = "sentry.hub"

// Init starts the Sentry client and returns a flush function to defer on shutdown.
// With an empty DSN it does nothing and the returned flush is a no-op.
func Init(cfg config.Sentry, env string) (func(), error) {
	if cfg.DSN == "" {
		return func() {}, nil
	}
	err := sentry.Init(sentry.ClientOptions{
		Dsn:              cfg.DSN,
		Environment:      env,
		Release:          cfg.Release,
		TracesSampleRate: cfg.TracesSampleRate,
	})
	if err != nil {
		return nil, fmt.Errorf("sentry init: %w", err)
	}
	return func() { sentry.Flush(2 * time.Second) }, nil
}

// Middleware gives every request its own Sentry hub tagged with the request ID, so concurrent
// requests never share scope. Place it after requestid.
func Middleware() fiber.Handler {
	return func(c fiber.Ctx) error {
		if sentry.CurrentHub().Client() == nil {
			return c.Next()
		}
		hub := sentry.CurrentHub().Clone()
		hub.Scope().SetTag("request_id", requestid.FromContext(c))
		hub.Scope().SetTag("method", c.Method())
		hub.Scope().SetTag("route", c.Path())
		c.Locals(hubKey, hub)
		return c.Next()
	}
}

// CaptureException reports err (a server-side failure) using the request's hub.
func CaptureException(c fiber.Ctx, err error) {
	if hub, ok := c.Locals(hubKey).(*sentry.Hub); ok && hub != nil {
		hub.CaptureException(err)
	}
}
