package variant

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/raymondsugiarto/point-of-sale-api/internal/apperror"
)

// fakeRepo is an in-memory store with the same rules as the GORM repository.
type fakeRepo struct {
	variants map[string]Variant
	inUse    map[string]bool
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{variants: map[string]Variant{}, inUse: map[string]bool{}}
}

func (r *fakeRepo) taken(name, except string) bool {
	for _, v := range r.variants {
		if v.ID != except && strings.EqualFold(v.Name, name) {
			return true
		}
	}
	return false
}

func (r *fakeRepo) List(context.Context, ListParams) ([]Variant, int64, error) {
	out := make([]Variant, 0, len(r.variants))
	for _, v := range r.variants {
		out = append(out, v)
	}
	return out, int64(len(out)), nil
}

func (r *fakeRepo) Get(_ context.Context, _, id string) (Variant, error) {
	v, ok := r.variants[id]
	if !ok {
		return Variant{}, ErrNotFound
	}
	return v, nil
}

func (r *fakeRepo) Create(_ context.Context, v Variant) error {
	if r.taken(v.Name, "") {
		return ErrNameTaken
	}
	r.variants[v.ID] = v
	return nil
}

func (r *fakeRepo) Update(_ context.Context, v Variant) error {
	if r.taken(v.Name, v.ID) {
		return ErrNameTaken
	}
	r.variants[v.ID] = v
	return nil
}

func (r *fakeRepo) Delete(_ context.Context, _, id string, _ time.Time) error {
	if _, ok := r.variants[id]; !ok {
		return ErrNotFound
	}
	if r.inUse[id] {
		return ErrInUse
	}
	delete(r.variants, id)
	return nil
}

func codeOf(err error) apperror.Code {
	var appErr *apperror.Error
	if errors.As(err, &appErr) {
		return appErr.Code
	}
	return ""
}

func TestService_CreateUpdateDelete(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := newFakeRepo()
	svc := NewService(repo)

	straw, err := svc.Create(ctx, "org-1", CreateVariantInput{Name: "  Straw   berry "})
	if err != nil || straw.Name != "Straw berry" || !straw.IsActive {
		t.Fatalf("create: %+v, %v", straw, err)
	}
	if _, err := svc.Create(ctx, "org-1", CreateVariantInput{Name: " "}); codeOf(err) != apperror.CodeValidation {
		t.Fatalf("empty name: %v", err)
	}
	if _, err := svc.Create(ctx, "org-1", CreateVariantInput{Name: "straw berry"}); codeOf(err) != apperror.CodeConflict {
		t.Fatalf("duplicate name: %v", err)
	}

	caramel, err := svc.Create(ctx, "org-1", CreateVariantInput{Name: "Caramel"})
	if err != nil {
		t.Fatal(err)
	}
	off, taken := false, "STRAW BERRY"
	if out, err := svc.Update(ctx, "org-1", caramel.ID, UpdateVariantInput{IsActive: &off}); err != nil || out.IsActive {
		t.Fatalf("deactivate: %+v, %v", out, err)
	}
	if _, err := svc.Update(ctx, "org-1", caramel.ID, UpdateVariantInput{Name: &taken}); codeOf(err) != apperror.CodeConflict {
		t.Fatalf("rename onto an existing name: %v", err)
	}
	if _, err := svc.Update(ctx, "org-1", "missing", UpdateVariantInput{Name: &taken}); codeOf(err) != apperror.CodeNotFound {
		t.Fatalf("missing variant: %v", err)
	}

	repo.inUse[straw.ID] = true
	if err := svc.Delete(ctx, "org-1", straw.ID); codeOf(err) != apperror.CodeConflict {
		t.Fatalf("delete in use: %v", err)
	}
	repo.inUse[straw.ID] = false
	if err := svc.Delete(ctx, "org-1", straw.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
}
