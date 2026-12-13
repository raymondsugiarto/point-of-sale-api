package organization

import (
	"context"
	"errors"
	"testing"

	"github.com/raymondsugiarto/point-of-sale-api/internal/apperror"
)

// fakeRepo is an in-memory store with the same rules as the GORM repository.
type fakeRepo struct {
	Repository
	byID map[string]Organization
}

func newFakeRepo() *fakeRepo { return &fakeRepo{byID: map[string]Organization{}} }

func (r *fakeRepo) originTaken(origin, exceptID string) bool {
	for id, o := range r.byID {
		if id != exceptID && origin != "" && o.Origin == origin {
			return true
		}
	}
	return false
}

func (r *fakeRepo) Create(_ context.Context, o Organization) error {
	if r.originTaken(o.Origin, "") {
		return ErrOriginTaken
	}
	r.byID[o.ID] = o
	return nil
}

func (r *fakeRepo) Update(_ context.Context, o Organization) error {
	if _, ok := r.byID[o.ID]; !ok {
		return ErrNotFound
	}
	if r.originTaken(o.Origin, o.ID) {
		return ErrOriginTaken
	}
	r.byID[o.ID] = o
	return nil
}

func (r *fakeRepo) Get(_ context.Context, id string) (Organization, error) {
	o, ok := r.byID[id]
	if !ok {
		return Organization{}, ErrNotFound
	}
	return o, nil
}

func (r *fakeRepo) GetRow(ctx context.Context, id string) (Row, error) {
	o, err := r.Get(ctx, id)
	return Row{Organization: o}, err
}

func (r *fakeRepo) ByOrigin(_ context.Context, origin string) (Organization, error) {
	for _, o := range r.byID {
		if o.Origin == origin {
			return o, nil
		}
	}
	return Organization{}, ErrNotFound
}

func codeOf(err error) apperror.Code {
	var appErr *apperror.Error
	if errors.As(err, &appErr) {
		return appErr.Code
	}
	return ""
}

func ptr[T any](v T) *T { return &v }

func TestService_Create(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc := NewService(newFakeRepo())

	out, err := svc.Create(ctx, CreateOrganizationInput{Name: "  Kopi   Keliling ", Domain: "https://Kopi.Contoh.ID/"})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if out.Name != "Kopi Keliling" || out.Origin != "kopi.contoh.id" || out.Timezone != DefaultTimezone ||
		out.Status != StatusActive || len(out.Code) != len("ORG-")+8 {
		t.Fatalf("unexpected organization: %+v", out)
	}

	tests := []struct {
		name string
		in   CreateOrganizationInput
		want apperror.Code
	}{
		{"empty name", CreateOrganizationInput{Name: " ", Domain: "a.id"}, apperror.CodeValidation},
		{"bad domain", CreateOrganizationInput{Name: "A", Domain: "not a host"}, apperror.CodeValidation},
		{"bad timezone", CreateOrganizationInput{Name: "A", Domain: "a.id", Timezone: "Mars/Base"}, apperror.CodeValidation},
		{"domain taken", CreateOrganizationInput{Name: "B", Domain: "kopi.contoh.id"}, apperror.CodeConflict},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := svc.Create(ctx, tt.in); codeOf(err) != tt.want {
				t.Fatalf("code = %q (err %v), want %q", codeOf(err), err, tt.want)
			}
		})
	}
}

func TestService_Update(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc := NewService(newFakeRepo())
	a, _ := svc.Create(ctx, CreateOrganizationInput{Name: "A", Domain: "a.contoh.id"})
	b, _ := svc.Create(ctx, CreateOrganizationInput{Name: "B", Domain: "b.contoh.id"})

	got, err := svc.Update(ctx, a.ID, UpdateOrganizationInput{Name: ptr("A2"), Status: ptr(StatusInactive)})
	if err != nil || got.Name != "A2" || got.Status != StatusInactive || got.Origin != "a.contoh.id" {
		t.Fatalf("partial update: %+v, %v", got, err)
	}
	if got, err = svc.Update(ctx, a.ID, UpdateOrganizationInput{Origin: ptr("")}); err != nil || got.Origin != "" {
		t.Fatalf("clearing the domain: %+v, %v", got, err)
	}
	if _, err = svc.Update(ctx, a.ID, UpdateOrganizationInput{Origin: ptr("b.contoh.id")}); codeOf(err) != apperror.CodeConflict {
		t.Fatalf("taking another organization's domain: %v", err)
	}
	if _, err = svc.Update(ctx, b.ID, UpdateOrganizationInput{Timezone: ptr("nope")}); codeOf(err) != apperror.CodeValidation {
		t.Fatalf("bad timezone: %v", err)
	}
	if _, err = svc.Update(ctx, "missing", UpdateOrganizationInput{Name: ptr("X")}); codeOf(err) != apperror.CodeNotFound {
		t.Fatalf("missing organization: %v", err)
	}
}
