package signup

import (
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/limiter"

	"github.com/raymondsugiarto/point-of-sale-api/internal/apperror"
	"github.com/raymondsugiarto/point-of-sale-api/internal/response"
)

// Sign-up creates an organization, so it is limited per client IP.
const (
	rateMax    = 5
	rateWindow = time.Hour
)

// Handler serves POST /auth/sign-up. Routes are registered in router.go.
type Handler struct{ svc *Service }

// NewHandler builds the handler.
func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) signUp(c fiber.Ctx) error {
	var in Input
	if err := c.Bind().Body(&in); err != nil {
		return err
	}
	out, err := h.svc.SignUp(c.Context(), in)
	if err != nil {
		return err
	}
	return response.Created(c, out)
}

// rateLimit answers 429 in the standard error envelope.
func rateLimit() fiber.Handler {
	return limiter.New(limiter.Config{
		Max: rateMax, Expiration: rateWindow,
		LimitReached: func(fiber.Ctx) error {
			return apperror.FromStatus(fiber.StatusTooManyRequests, "too many sign-up attempts, try again later")
		},
	})
}
