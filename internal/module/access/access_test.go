package access

import (
	"context"
	"errors"
	"github.com/raymondsugiarto/point-of-sale-api/internal/apperror"
	"testing"
	"time"
)

func TestCodes(t *testing.T) {
	for _, c := range []string{"invoice.create", "plan_request.review", "a1.b2.c3"} {
		if !ValidCode(c) {
			t.Errorf("%q rejected", c)
		}
	}
	for _, c := range []string{"", "invoice", "Invoice.create", "invoice.", ".create", "invoice create", "1nvoice.read"} {
		if ValidCode(c) {
			t.Errorf("%q accepted", c)
		}
	}
	if m, a := SplitCode("report.sales.export"); m != "report.sales" || a != "export" {
		t.Fatalf("split = %q %q", m, a)
	}
}

func TestNormalizeRoleName(t *testing.T) {
	if n, err := normalizeRoleName("  finance  ops "); err != nil || n != "FINANCE_OPS" {
		t.Fatalf("got %q %v", n, err)
	}
	for _, bad := range []string{"", "a/b", "this-role-name-is-way-too-long-for-the-column"} {
		if _, err := normalizeRoleName(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func sp(s string) *string { return &s }

// fake implements the slice of Repository the service rules need.
type fake struct {
	Repository
	roles    map[string]*Role
	perms    map[string]*Permission
	users    map[string]*UserRow
	replaced []string
}

func newFake() *fake {
	f := &fake{roles: map[string]*Role{}, perms: map[string]*Permission{}, users: map[string]*UserRow{}}
	f.roles["root"] = &Role{ID: "root", Name: RoleRoot, Status: StatusActive}
	f.roles["support"] = &Role{ID: "support", Name: "SUPPORT", ParentID: sp("root"), Status: StatusActive}
	f.roles["l2"] = &Role{ID: "l2", Name: "L2", ParentID: sp("support"), Status: StatusActive}
	f.roles["adm1"] = &Role{ID: "adm1", Name: RoleAdmin, OrganizationID: sp("org1"), ParentID: sp("root"), Status: StatusActive}
	f.roles["adm2"] = &Role{ID: "adm2", Name: RoleAdmin, OrganizationID: sp("org2"), ParentID: sp("root"), Status: StatusActive}
	f.perms["p-inv"] = &Permission{ID: "p-inv", Code: "invoice.create", Scope: ScopeOrganization}
	f.perms["p-plat"] = &Permission{ID: "p-plat", Code: "role.manage", Scope: ScopePlatform}
	f.users["boss"] = &UserRow{ID: "boss", UserType: "ADMIN", Roles: []RoleRef{{ID: "root", Name: RoleRoot}}}
	f.users["co1"] = &UserRow{ID: "co1", UserType: "COMPANY", OrganizationID: "org1"}
	return f
}

func (f *fake) GetRole(_ context.Context, id string) (*RoleRow, error) {
	r, ok := f.roles[id]
	if !ok {
		return nil, ErrNotFound
	}
	return &RoleRow{Role: *r}, nil
}
func (f *fake) RolePermissionIDs(context.Context, string) ([]string, error) { return nil, nil }
func (f *fake) PermissionsByIDs(_ context.Context, ids []string) ([]Permission, error) {
	var out []Permission
	for _, id := range ids {
		if p, ok := f.perms[id]; ok {
			out = append(out, *p)
		}
	}
	return out, nil
}
func (f *fake) ReplaceRolePermissions(_ context.Context, _ *Role, ids []string, _ time.Time) error {
	f.replaced = ids
	return nil
}
func (f *fake) PlatformParents(context.Context) (map[string]string, error) {
	out := map[string]string{}
	for id, r := range f.roles {
		if r.OrganizationID == nil {
			p := ""
			if r.ParentID != nil {
				p = *r.ParentID
			}
			out[id] = p
		}
	}
	return out, nil
}
func (f *fake) PlatformRoleNameTaken(context.Context, string, string) (bool, error) {
	return false, nil
}
func (f *fake) UpdateRole(context.Context, string, map[string]any) error { return nil }
func (f *fake) GetUser(_ context.Context, id string) (*UserRow, error) {
	u, ok := f.users[id]
	if !ok {
		return nil, ErrNotFound
	}
	return u, nil
}
func (f *fake) RolesByIDs(_ context.Context, ids []string) ([]Role, error) {
	var out []Role
	for _, id := range ids {
		if r, ok := f.roles[id]; ok {
			out = append(out, *r)
		}
	}
	return out, nil
}
func (f *fake) ReplaceUserRoles(_ context.Context, _ *UserRow, ids []string, _ time.Time) error {
	f.replaced = ids
	return nil
}

func TestRolePermissionRules(t *testing.T) {
	ctx := context.Background()
	f := newFake()
	s := NewService(f)

	if _, err := s.SetRolePermissions(ctx, "root", []string{"p-inv"}); !isCode(err, apperror.CodeBadRequest) {
		t.Fatalf("ROOT edit: %v", err)
	}
	if _, err := s.SetRolePermissions(ctx, "adm1", []string{"p-inv", "p-plat"}); !isCode(err, apperror.CodeValidation) {
		t.Fatalf("org role with platform permission: %v", err)
	}
	if _, err := s.SetRolePermissions(ctx, "adm1", []string{"p-inv", "p-inv"}); err != nil || len(f.replaced) != 1 {
		t.Fatalf("org role company permission: %v %v", err, f.replaced)
	}
	if _, err := s.SetRolePermissions(ctx, "support", []string{"p-plat", "missing"}); !isCode(err, apperror.CodeValidation) {
		t.Fatalf("unknown permission: %v", err)
	}
}

func TestRoleHierarchyRules(t *testing.T) {
	ctx := context.Background()
	s := NewService(newFake())
	if _, err := s.UpdateRole(ctx, "root", UpdateRoleInput{Name: sp("X")}); !isCode(err, apperror.CodeBadRequest) {
		t.Fatalf("rename ROOT: %v", err)
	}
	if _, err := s.UpdateRole(ctx, "adm1", UpdateRoleInput{Status: sp(StatusInactive)}); !isCode(err, apperror.CodeBadRequest) {
		t.Fatalf("deactivate org ADMIN: %v", err)
	}
	// support → l2 → support would be a cycle.
	if _, err := s.UpdateRole(ctx, "support", UpdateRoleInput{ParentID: sp("l2")}); !isCode(err, apperror.CodeValidation) {
		t.Fatalf("cycle: %v", err)
	}
	if _, err := s.UpdateRole(ctx, "l2", UpdateRoleInput{ParentID: sp("adm1")}); !isCode(err, apperror.CodeValidation) {
		t.Fatalf("org role as parent: %v", err)
	}
	if _, err := s.UpdateRole(ctx, "l2", UpdateRoleInput{ParentID: sp("root")}); err != nil {
		t.Fatalf("valid re-parent: %v", err)
	}
}

func TestUserRoleRules(t *testing.T) {
	ctx := context.Background()
	s := NewService(newFake())
	cases := []struct {
		name          string
		actor, target string
		roles         []string
		wantErr       bool
		wantSelfRoot  bool
	}{
		{"company gets own org ADMIN", "boss", "co1", []string{"adm1"}, false, false},
		{"company gets other org role", "boss", "co1", []string{"adm2"}, true, false},
		{"company gets platform role", "boss", "co1", []string{"support"}, true, false},
		{"employee gets org role", "boss", "boss", []string{"root", "adm1"}, true, false},
		{"no roles", "boss", "co1", nil, true, false},
		{"self drops ROOT", "boss", "boss", []string{"support"}, true, true},
		{"self keeps ROOT", "boss", "boss", []string{"root", "support"}, false, false},
	}
	for _, tc := range cases {
		_, err := s.SetUserRoles(ctx, tc.actor, tc.target, tc.roles)
		if (err != nil) != tc.wantErr {
			t.Errorf("%s: err = %v", tc.name, err)
		}
		if tc.wantSelfRoot && !isCode(err, apperror.CodeBadRequest) {
			t.Errorf("%s: want ErrSelfRootRemove, got %v", tc.name, err)
		}
	}
}

// isCode reports whether err is a client-facing apperror with the given code.
func isCode(err error, code apperror.Code) bool {
	var appErr *apperror.Error
	return errors.As(err, &appErr) && appErr.Code == code
}
