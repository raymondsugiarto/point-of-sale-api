package organization

import (
	"context"
	"testing"
	"time"
)

func TestNormalizeOrigin(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"https://Kopi.Contoh.ID/":    "kopi.contoh.id",
		"kopi.contoh.id:443":         "kopi.contoh.id:443",
		"https://kopi.contoh.id:443": "kopi.contoh.id",
		"http://localhost:3000":      "localhost:3000",
		"  kopi.contoh.id.  ":        "kopi.contoh.id",
	} {
		if got, ok := NormalizeOrigin(in); !ok || got != want {
			t.Errorf("NormalizeOrigin(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
	for _, in := range []string{"", "null", "http://", "a b.com", "user@kopi.id", "http://u:p@kopi.id"} {
		if got, ok := NormalizeOrigin(in); ok {
			t.Errorf("NormalizeOrigin(%q) = %q, want invalid", in, got)
		}
	}
}

type countingRepo struct {
	Repository
	orgs  map[string]Organization
	calls int
}

func (r *countingRepo) ByOrigin(_ context.Context, origin string) (Organization, error) {
	r.calls++
	if o, ok := r.orgs[origin]; ok {
		return o, nil
	}
	return Organization{}, ErrNotFound
}

// A domain resolves to its organization, an unknown one to nil, and each answer is cached.
func TestResolver_Caches(t *testing.T) {
	t.Parallel()
	repo := &countingRepo{orgs: map[string]Organization{"kopi.contoh.id": {ID: "o1", Name: "Kopi"}}}
	r := NewResolver(repo)
	now := time.Now()
	r.now = func() time.Time { return now }
	ctx := context.Background()

	if id, _ := r.OrganizationIDForHost(ctx, "kopi.contoh.id"); id != "o1" {
		t.Fatalf("id = %q, want o1", id)
	}
	if id, _ := r.OrganizationIDForHost(ctx, "other.example"); id != "" {
		t.Fatalf("unknown domain resolved to %q", id)
	}
	_, _ = r.OrganizationIDForHost(ctx, "kopi.contoh.id")
	_, _ = r.OrganizationIDForHost(ctx, "other.example")
	if repo.calls != 2 {
		t.Fatalf("repository calls = %d, want 2 (cached)", repo.calls)
	}
	now = now.Add(cacheTTL + time.Second)
	_, _ = r.OrganizationIDForHost(ctx, "kopi.contoh.id")
	if repo.calls != 3 {
		t.Fatalf("repository calls = %d after expiry, want 3", repo.calls)
	}
}
