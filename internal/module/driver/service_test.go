package driver

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/raymondsugiarto/point-of-sale-api/internal/apperror"
	"github.com/raymondsugiarto/point-of-sale-api/internal/password"
)

func cheapHasher() password.Hasher {
	return password.New(password.Params{MemoryKiB: 64, Iterations: 1, Parallelism: 1, SaltBytes: 16, HashBytes: 32})
}

// fakeRepo is an in-memory Repository holding one organization's drivers.
type fakeRepo struct {
	rows       map[string]Row
	phones     map[string]bool
	openByUser map[string]bool
	hashes     map[string]string
	got        ListParams
	err        error
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{rows: map[string]Row{}, phones: map[string]bool{}, openByUser: map[string]bool{}, hashes: map[string]string{}}
}

func (f *fakeRepo) List(_ context.Context, p ListParams) ([]Row, int64, error) {
	f.got = p
	out := make([]Row, 0, len(f.rows))
	for _, r := range f.rows {
		out = append(out, r)
	}
	return out, int64(len(out)), f.err
}

func (f *fakeRepo) FindByQRToken(_ context.Context, token string) (Located, error) {
	for _, r := range f.rows {
		if r.QRToken == token && r.IsActive {
			return Located{OrganizationID: "org", UserID: r.UserID, Name: r.FullName}, nil
		}
	}
	return Located{}, ErrNotFound
}

func (f *fakeRepo) Get(_ context.Context, _, id string) (Row, error) {
	r, ok := f.rows[id]
	if !ok {
		return Row{}, ErrNotFound
	}
	return r, nil
}

func (f *fakeRepo) Create(_ context.Context, d NewDriver, now time.Time) error {
	if f.phones[d.PhoneNumber] {
		return ErrPhoneTaken
	}
	f.phones[d.PhoneNumber] = true
	f.hashes[d.UserID] = d.PasswordHash
	f.rows[d.UserID] = Row{
		UserID: d.UserID, FullName: d.FullName, Email: d.Email, PhoneNumber: d.PhoneNumber, Status: "active",
		DisplayName: d.DisplayName, IsActive: true, QRToken: d.QRToken, QRRotatedAt: &now, CreatedAt: &now,
	}
	return nil
}

func (f *fakeRepo) Update(_ context.Context, _, id string, c Changes, _ time.Time) error {
	r, ok := f.rows[id]
	if !ok {
		return ErrNotFound
	}
	if c.FullName != nil {
		r.FullName = *c.FullName
	}
	if c.DisplayName != nil {
		r.DisplayName = *c.DisplayName
	}
	if c.IsActive != nil {
		r.IsActive = *c.IsActive
	}
	f.rows[id] = r
	return nil
}

func (f *fakeRepo) SetPassword(_ context.Context, _, id, hash string, _ time.Time) error {
	if _, ok := f.rows[id]; !ok {
		return ErrNotFound
	}
	f.hashes[id] = hash
	return nil
}

func (f *fakeRepo) RotateQR(_ context.Context, _, _, id, _, token string, now time.Time) error {
	r, ok := f.rows[id]
	if !ok {
		return ErrNotFound
	}
	r.QRToken, r.QRRotatedAt = token, &now
	f.rows[id] = r
	return nil
}

func (f *fakeRepo) Delete(_ context.Context, _, id string, _ time.Time) error {
	if _, ok := f.rows[id]; !ok {
		return ErrNotFound
	}
	if f.openByUser[id] {
		return ErrHasOpenSession
	}
	delete(f.rows, id)
	return nil
}

func newService(repo *fakeRepo) *Service {
	s := NewService(repo, cheapHasher())
	n := 0
	s.token = func() (string, error) { n++; return "token-" + string(rune('a'+n)), nil }
	return s
}

func wantCode(t *testing.T, err error, code string) {
	t.Helper()
	var ae *apperror.Error
	if !errors.As(err, &ae) || string(ae.Code) != code {
		t.Fatalf("error = %v, want code %s", err, code)
	}
}

func TestService_CreateNormalizesAndHashes(t *testing.T) {
	t.Parallel()
	repo := newFakeRepo()
	out, err := newService(repo).Create(context.Background(), "org", CreateDriverInput{
		FullName: "  Budi Santoso ", PhoneNumber: "0812-3456-7890", Email: "Budi@Example.com",
		Password: "rahasia123", DisplayName: " Kang Budi ",
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if out.FullName != "Budi Santoso" || out.PhoneNumber != "+6281234567890" || out.Email != "budi@example.com" ||
		out.DisplayName != "Kang Budi" || !out.IsActive || out.QRToken == "" {
		t.Fatalf("output = %+v", out)
	}
	if h := repo.hashes[out.ID]; h == "" || cheapHasher().Verify("rahasia123", h) != nil {
		t.Fatal("password was not stored as a verifiable hash")
	}
}

func TestService_CreateRules(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		in   CreateDriverInput
		code string
	}{
		{"bad phone", CreateDriverInput{FullName: "Budi", PhoneNumber: "123", Password: "rahasia123"}, "VALIDATION_ERROR"},
		{"bad email", CreateDriverInput{FullName: "Budi", PhoneNumber: "081234567890", Email: "nope", Password: "rahasia123"}, "VALIDATION_ERROR"},
		{"short password", CreateDriverInput{FullName: "Budi", PhoneNumber: "081234567890", Password: "short"}, "VALIDATION_ERROR"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := newService(newFakeRepo()).Create(context.Background(), "org", tt.in)
			wantCode(t, err, tt.code)
		})
	}

	repo := newFakeRepo()
	svc := newService(repo)
	in := CreateDriverInput{FullName: "Budi", PhoneNumber: "081234567890", Password: "rahasia123"}
	if _, err := svc.Create(context.Background(), "org", in); err != nil {
		t.Fatalf("first Create: %v", err)
	}
	_, err := svc.Create(context.Background(), "org", in)
	wantCode(t, err, "CONFLICT")
}

func TestService_UpdateRotateDelete(t *testing.T) {
	t.Parallel()
	repo := newFakeRepo()
	svc := newService(repo)
	ctx := context.Background()
	d, err := svc.Create(ctx, "org", CreateDriverInput{FullName: "Budi", PhoneNumber: "081234567890", Password: "rahasia123"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	off, name := false, "  Budi S "
	out, err := svc.Update(ctx, "org", d.ID, UpdateDriverInput{IsActive: &off, FullName: &name})
	if err != nil || out.IsActive || out.FullName != "Budi S" {
		t.Fatalf("Update = %+v, %v", out, err)
	}
	if _, err := svc.Update(ctx, "org", "missing", UpdateDriverInput{IsActive: &off}); err == nil {
		t.Fatal("expected NOT_FOUND for an unknown driver")
	}

	rotated, err := svc.RotateQR(ctx, "org", "actor", d.ID)
	if err != nil || rotated.QRToken == "" || rotated.QRToken == d.QRToken {
		t.Fatalf("RotateQR = %+v, %v (old %q)", rotated, err, d.QRToken)
	}

	if err := svc.SetPassword(ctx, "org", d.ID, SetDriverPasswordInput{Password: "short"}); err == nil {
		t.Fatal("expected a validation error for a short password")
	}
	if err := svc.SetPassword(ctx, "org", d.ID, SetDriverPasswordInput{Password: "passwordbaru"}); err != nil {
		t.Fatalf("SetPassword: %v", err)
	}
	if cheapHasher().Verify("passwordbaru", repo.hashes[d.ID]) != nil {
		t.Fatal("new password not stored")
	}

	repo.openByUser[d.ID] = true
	wantCode(t, svc.Delete(ctx, "org", d.ID), "CONFLICT")
	repo.openByUser[d.ID] = false
	if err := svc.Delete(ctx, "org", d.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	wantCode(t, svc.Delete(ctx, "org", d.ID), "NOT_FOUND")
}

func TestService_List(t *testing.T) {
	t.Parallel()
	repo := newFakeRepo()
	svc := newService(repo)
	if _, err := svc.Create(context.Background(), "org", CreateDriverInput{FullName: "Budi", PhoneNumber: "081234567890", Password: "rahasia123"}); err != nil {
		t.Fatalf("Create: %v", err)
	}
	active := true
	out, err := svc.List(context.Background(), "org1", ListDriversInput{Search: "bu", IsActive: &active})
	if err != nil || len(out.Items) != 1 {
		t.Fatalf("List = %+v, %v", out, err)
	}
	if repo.got.OrganizationID != "org1" || repo.got.Search != "bu" || repo.got.IsActive == nil || repo.got.Limit == 0 {
		t.Fatalf("params = %+v", repo.got)
	}
	repo.err = errors.New("db down")
	if _, err := svc.List(context.Background(), "org1", ListDriversInput{}); err == nil {
		t.Fatal("expected an error")
	}
}

func TestService_ByQRToken(t *testing.T) {
	t.Parallel()
	repo := newFakeRepo()
	svc := newService(repo)
	d, err := svc.Create(context.Background(), "org", CreateDriverInput{FullName: "Budi", PhoneNumber: "081234567890", Password: "rahasia123"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	got, err := svc.ByQRToken(context.Background(), d.QRToken)
	if err != nil || got.UserID != d.ID {
		t.Fatalf("ByQRToken = %+v, %v", got, err)
	}
	wantCode(t, func() error { _, err := svc.ByQRToken(context.Background(), "nope"); return err }(), "NOT_FOUND")
	wantCode(t, func() error { _, err := svc.ByQRToken(context.Background(), ""); return err }(), "NOT_FOUND")

	off := false
	if _, err := svc.Update(context.Background(), "org", d.ID, UpdateDriverInput{IsActive: &off}); err != nil {
		t.Fatal(err)
	}
	wantCode(t, func() error { _, err := svc.ByQRToken(context.Background(), d.QRToken); return err }(), "NOT_FOUND")
}
