package organization

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/gofiber/fiber/v3"
)

// cacheTTL bounds how long a domain lookup (hit or miss) is reused; sign-in asks on every request.
const cacheTTL = 30 * time.Second

type cached struct {
	org *Organization // nil = no organization on this domain
	at  time.Time
}

// Resolver maps the domain a request comes from to an organization (every organization has its own
// domain). The match is tenant routing, not a security boundary: a forged Origin header only narrows
// sign-in to one organization, and credentials are still checked.
type Resolver struct {
	repo Repository
	now  func() time.Time

	mu    sync.Mutex
	cache map[string]cached
}

// NewResolver builds a Resolver over the repository.
func NewResolver(repo Repository) *Resolver {
	return &Resolver{repo: repo, now: time.Now, cache: map[string]cached{}}
}

// Resolve returns the active organization whose domain is host, or nil when none matches.
func (r *Resolver) Resolve(ctx context.Context, host string) (*Organization, error) {
	if host == "" {
		return nil, nil
	}
	now := r.now()
	r.mu.Lock()
	if c, ok := r.cache[host]; ok && now.Sub(c.at) < cacheTTL {
		r.mu.Unlock()
		return c.org, nil
	}
	r.mu.Unlock()

	org, err := r.repo.ByOrigin(ctx, host)
	var found *Organization
	switch {
	case err == nil:
		found = &org
	case errors.Is(err, ErrNotFound):
	default:
		return nil, err
	}
	r.mu.Lock()
	r.cache[host] = cached{org: found, at: now}
	r.mu.Unlock()
	return found, nil
}

// OrganizationIDForHost is Resolve reduced to the id ("" when no match); the auth module uses it
// to bind sign-in to the domain's organization.
func (r *Resolver) OrganizationIDForHost(ctx context.Context, host string) (string, error) {
	org, err := r.Resolve(ctx, host)
	if err != nil || org == nil {
		return "", err
	}
	return org.ID, nil
}

// RequestHost is the domain the browser is on: the Origin header when the UI calls the API
// cross-origin, else X-Forwarded-Host / Host when the UI proxies the API on its own domain.
func RequestHost(c fiber.Ctx) string {
	for _, raw := range []string{
		c.Get(fiber.HeaderOrigin),
		firstValue(c.Get(fiber.HeaderXForwardedHost)),
		c.Hostname(),
	} {
		if h, ok := NormalizeOrigin(raw); ok {
			return h
		}
	}
	return ""
}

func firstValue(v string) string {
	if i := strings.IndexByte(v, ','); i >= 0 {
		return v[:i]
	}
	return v
}
