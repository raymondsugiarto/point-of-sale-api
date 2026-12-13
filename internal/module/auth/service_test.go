package auth

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/raymondsugiarto/point-of-sale-api/internal/apperror"
	"github.com/raymondsugiarto/point-of-sale-api/internal/authn"
	"github.com/raymondsugiarto/point-of-sale-api/internal/module/user"
	"github.com/raymondsugiarto/point-of-sale-api/internal/password"
)

// fakeRepo holds users by login username, the way the GORM repository finds them.
type fakeRepo struct {
	user.Repository
	users   map[string]user.User // username → user
	hash    string
	touched string
	updated string
}

func (r *fakeRepo) FindByUsername(_ context.Context, username, orgID string) (user.User, user.Credential, error) {
	u, ok := r.users[username]
	if !ok || (orgID != "" && u.Org() != orgID) {
		return user.User{}, user.Credential{}, user.ErrNotFound
	}
	return u, user.Credential{ID: "c-" + u.ID, UserID: u.ID, PasswordHash: r.hash}, nil
}

func (r *fakeRepo) FindByID(_ context.Context, id string) (user.User, user.Credential, error) {
	for _, u := range r.users {
		if u.ID == id {
			return u, user.Credential{ID: "c-" + u.ID, UserID: u.ID, PasswordHash: r.hash}, nil
		}
	}
	return user.User{}, user.Credential{}, user.ErrNotFound
}

func (r *fakeRepo) TouchLogin(_ context.Context, id string, _ time.Time) error {
	r.touched = id
	return nil
}

func (r *fakeRepo) UpdatePassword(_ context.Context, _, hash string, _ time.Time) error {
	r.updated = hash
	return nil
}

func cheapHasher() password.Hasher {
	return password.New(password.Params{MemoryKiB: 64, Iterations: 1, Parallelism: 1, SaltBytes: 16, HashBytes: 32})
}

func ptr(s string) *string { return &s }

func codeOf(err error) apperror.Code {
	var appErr *apperror.Error
	if errors.As(err, &appErr) {
		return appErr.Code
	}
	return ""
}

func newService(t *testing.T) (*Service, *fakeRepo) {
	t.Helper()
	hasher := cheapHasher()
	hash, err := hasher.Hash("secret-123")
	if err != nil {
		t.Fatal(err)
	}
	repo := &fakeRepo{hash: hash, users: map[string]user.User{
		"owner@kopi.test": {ID: "u1", OrganizationID: ptr("kopi"), Status: user.StatusActive, UserType: user.TypeCompany},
		"081234567890":    {ID: "u1", OrganizationID: ptr("kopi"), Status: user.StatusActive, UserType: user.TypeCompany},
		"other@else.test": {ID: "u2", OrganizationID: ptr("else"), Status: user.StatusActive, UserType: user.TypeCompany},
		"staff@pos.test":  {ID: "u3", Status: user.StatusActive, UserType: user.TypeAdmin},
		"gone@kopi.test":  {ID: "u4", OrganizationID: ptr("kopi"), Status: user.StatusSuspended, UserType: user.TypeCompany},
	}}
	return NewService(repo, hasher, authn.NewIssuer("test-secret", time.Hour), nil), repo
}

func TestService_Login(t *testing.T) {
	t.Parallel()
	svc, repo := newService(t)
	ctx := context.Background()

	tests := []struct {
		name, username, pass, userType, org string
		wantOK                              bool
	}{
		{"email on the organization's domain", "owner@kopi.test", "secret-123", user.TypeCompany, "kopi", true},
		{"phone typed with spaces", "0812 3456 7890", "secret-123", user.TypeCompany, "kopi", true},
		{"no domain (local development)", "owner@kopi.test", "secret-123", user.TypeCompany, "", true},
		{"platform user on the platform console", "staff@pos.test", "secret-123", user.TypeAdmin, "", true},
		{"another organization's user on this domain", "other@else.test", "secret-123", user.TypeCompany, "kopi", false},
		{"organization user on the platform console", "owner@kopi.test", "secret-123", user.TypeAdmin, "", false},
		{"platform user on an organization console", "staff@pos.test", "secret-123", user.TypeCompany, "kopi", false},
		{"suspended user", "gone@kopi.test", "secret-123", user.TypeCompany, "kopi", false},
		{"wrong password", "owner@kopi.test", "nope-nope", user.TypeCompany, "kopi", false},
		{"unknown user", "nobody@kopi.test", "secret-123", user.TypeCompany, "kopi", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, err := svc.Login(ctx, LoginInput{Username: tt.username, Password: tt.pass}, tt.userType, tt.org)
			if tt.wantOK {
				if err != nil || out.Token == "" || out.User.UserType != tt.userType {
					t.Fatalf("login failed: %+v, %v", out, err)
				}
				return
			}
			if codeOf(err) != apperror.CodeUnauthorized {
				t.Fatalf("code = %q (err %v), want UNAUTHORIZED for every failure", codeOf(err), err)
			}
		})
	}
	if repo.touched != "u3" {
		t.Fatalf("last login stamped for %q, want the last successful user u3", repo.touched)
	}
}

func TestService_ChangePassword(t *testing.T) {
	t.Parallel()
	svc, repo := newService(t)
	ctx := context.Background()

	tests := []struct {
		name string
		id   string
		in   ChangePasswordInput
		want apperror.Code // empty = success
	}{
		{"ok", "u1", ChangePasswordInput{CurrentPassword: "secret-123", NewPassword: "password-baru"}, ""},
		{"wrong current", "u1", ChangePasswordInput{CurrentPassword: "nope-nope", NewPassword: "password-baru"}, apperror.CodeBadRequest},
		{"same as current", "u1", ChangePasswordInput{CurrentPassword: "secret-123", NewPassword: "secret-123"}, apperror.CodeBadRequest},
		{"too short", "u1", ChangePasswordInput{CurrentPassword: "secret-123", NewPassword: "short"}, apperror.CodeValidation},
		{"suspended user", "u4", ChangePasswordInput{CurrentPassword: "secret-123", NewPassword: "password-baru"}, apperror.CodeUnauthorized},
		{"unknown user", "nobody", ChangePasswordInput{CurrentPassword: "secret-123", NewPassword: "password-baru"}, apperror.CodeUnauthorized},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo.updated = ""
			err := svc.ChangePassword(ctx, tt.id, tt.in)
			if codeOf(err) != tt.want {
				t.Fatalf("code = %q (err %v), want %q", codeOf(err), err, tt.want)
			}
			if (tt.want == "") != (repo.updated != "") {
				t.Fatalf("password stored = %v, want %v", repo.updated != "", tt.want == "")
			}
		})
	}
}
