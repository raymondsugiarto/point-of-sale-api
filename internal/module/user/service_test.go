package user

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/raymondsugiarto/point-of-sale-api/internal/apperror"
	"github.com/raymondsugiarto/point-of-sale-api/internal/password"
)

// fakeRepo keeps staff in memory and enforces the same rules as the GORM repository.
type fakeRepo struct {
	Repository
	orgs   map[string]bool
	staff  map[string][]StaffRow // organization id → staff
	logins map[string]bool       // organization id + username
	hashes map[string]string     // user id → password hash
}

func newFakeRepo(orgs ...string) *fakeRepo {
	r := &fakeRepo{orgs: map[string]bool{}, staff: map[string][]StaffRow{}, logins: map[string]bool{}, hashes: map[string]string{}}
	for _, o := range orgs {
		r.orgs[o] = true
	}
	return r
}

func (r *fakeRepo) CreateStaff(_ context.Context, s NewStaff, _ time.Time) error {
	if !r.orgs[s.OrganizationID] {
		return ErrOrganizationNotFound
	}
	if r.logins[s.OrganizationID+s.Email] {
		return ErrEmailTaken
	}
	if r.logins[s.OrganizationID+PhoneUsername(s.PhoneNumber)] {
		return ErrPhoneTaken
	}
	r.logins[s.OrganizationID+s.Email] = true
	r.logins[s.OrganizationID+PhoneUsername(s.PhoneNumber)] = true
	r.hashes[s.UserID] = s.PasswordHash
	r.staff[s.OrganizationID] = append(r.staff[s.OrganizationID], StaffRow{
		ID: s.UserID, FullName: s.FullName, Email: s.Email, PhoneNumber: s.PhoneNumber,
		Status: StatusActive, Roles: []string{"ADMIN"},
	})
	return nil
}

func (r *fakeRepo) ListStaff(_ context.Context, orgID string) ([]StaffRow, error) {
	if !r.orgs[orgID] {
		return nil, ErrOrganizationNotFound
	}
	return r.staff[orgID], nil
}

func (r *fakeRepo) DeleteStaff(_ context.Context, orgID, userID string, _ time.Time) error {
	rows := r.staff[orgID]
	at := -1
	for i, s := range rows {
		if s.ID == userID {
			at = i
		}
	}
	if at < 0 {
		return ErrNotFound
	}
	if len(rows) <= 1 {
		return ErrLastStaff
	}
	r.staff[orgID] = append(rows[:at], rows[at+1:]...)
	return nil
}

func (r *fakeRepo) SetStaffPassword(_ context.Context, orgID, userID, hash string, _ time.Time) error {
	for _, s := range r.staff[orgID] {
		if s.ID == userID {
			r.hashes[userID] = hash
			return nil
		}
	}
	return ErrNotFound
}

func cheapHasher() password.Hasher {
	return password.New(password.Params{MemoryKiB: 64, Iterations: 1, Parallelism: 1, SaltBytes: 16, HashBytes: 32})
}

func validInput(email, phone string) CreateStaffInput {
	return CreateStaffInput{FullName: "  Budi   Santoso ", Email: email, PhoneNumber: phone, Password: "rahasia123"}
}

func codeOf(err error) apperror.Code {
	var appErr *apperror.Error
	if errors.As(err, &appErr) {
		return appErr.Code
	}
	return ""
}

func TestService_CreateStaff(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := newFakeRepo("org-1", "org-2")
	svc := NewService(repo, cheapHasher())

	out, err := svc.CreateStaff(ctx, "org-1", validInput(" Budi@Example.COM ", "0812-3456-7890"))
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if out.Email != "budi@example.com" || out.PhoneNumber != "+6281234567890" || out.FullName != "Budi Santoso" {
		t.Fatalf("not normalized: %+v", out)
	}
	if h := repo.hashes[out.ID]; h == "" || cheapHasher().Verify("rahasia123", h) != nil {
		t.Fatal("password was not stored as a verifiable hash")
	}

	tests := []struct {
		name string
		org  string
		in   CreateStaffInput
		want apperror.Code
	}{
		{"email taken in the same organization", "org-1", validInput("BUDI@example.com", "081211112222"), apperror.CodeConflict},
		{"phone taken in the same organization", "org-1", validInput("lain@example.com", "+6281234567890"), apperror.CodeConflict},
		{"same login in another organization is fine", "org-2", validInput("budi@example.com", "081234567890"), ""},
		{"bad email", "org-1", validInput("nope", "081211112222"), apperror.CodeValidation},
		{"bad phone", "org-1", validInput("a@b.co", "12"), apperror.CodeValidation},
		{"short password", "org-1", CreateStaffInput{FullName: "A", Email: "a@b.co", PhoneNumber: "081211112222", Password: "x"}, apperror.CodeValidation},
		{"unknown organization", "org-x", validInput("baru@example.com", "081211113333"), apperror.CodeNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := svc.CreateStaff(ctx, tt.org, tt.in)
			if got := codeOf(err); got != tt.want {
				t.Fatalf("code = %q (err %v), want %q", got, err, tt.want)
			}
		})
	}
}

func TestService_DeleteAndPassword(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc := NewService(newFakeRepo("org-1"), cheapHasher())

	first, err := svc.CreateStaff(ctx, "org-1", validInput("a@example.com", "081211110001"))
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteStaff(ctx, "org-1", first.ID); codeOf(err) != apperror.CodeConflict {
		t.Fatalf("deleting the only staff user: %v, want conflict", err)
	}
	second, err := svc.CreateStaff(ctx, "org-1", validInput("b@example.com", "081211110002"))
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.SetPassword(ctx, "org-1", second.ID, UpdateStaffInput{Password: "short"}); codeOf(err) != apperror.CodeValidation {
		t.Fatalf("short password: %v", err)
	}
	if err := svc.SetPassword(ctx, "org-1", second.ID, UpdateStaffInput{Password: "password-baru"}); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetPassword(ctx, "org-1", "nobody", UpdateStaffInput{Password: "password-baru"}); codeOf(err) != apperror.CodeNotFound {
		t.Fatalf("unknown user: %v", err)
	}
	if err := svc.DeleteStaff(ctx, "org-1", first.ID); err != nil {
		t.Fatalf("delete with another staff user left: %v", err)
	}
}
