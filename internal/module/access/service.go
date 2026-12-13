package access

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/raymondsugiarto/point-of-sale-api/internal/apperror"
)

// Sentinel errors. The repository returns some of them; mapErr is the one place where they become
// client-facing apperror values.
var (
	ErrCodeTaken      = errors.New("access: permission code already exists in this scope")
	ErrRoleNameTaken  = errors.New("access: role name already exists")
	ErrSystemRole     = errors.New("access: built-in role cannot be changed this way")
	ErrRoleInUse      = errors.New("access: role still has users or child roles")
	ErrSelfRootRemove = errors.New("access: you cannot remove ROOT from yourself")
)

// invalid is a rule violation the caller can fix (422).
func invalid(msg string) error {
	return apperror.Validation([]apperror.ErrorDetail{{Message: msg}})
}

// mapErr turns repository and rule errors into client-facing errors; anything unknown is a 500.
func mapErr(err error) error {
	var appErr *apperror.Error
	switch {
	case err == nil:
		return nil
	case errors.As(err, &appErr):
		return err
	case errors.Is(err, ErrNotFound):
		return apperror.NotFound("not found")
	case errors.Is(err, ErrCodeTaken):
		return apperror.Conflict("permission code already exists in this scope")
	case errors.Is(err, ErrRoleNameTaken):
		return apperror.Conflict("role name already exists")
	case errors.Is(err, ErrRoleInUse):
		return apperror.Conflict("role still has users or child roles")
	case errors.Is(err, ErrSystemRole):
		return apperror.BadRequest("built-in roles (ROOT, ADMIN, DRIVER) cannot be changed this way")
	case errors.Is(err, ErrSelfRootRemove):
		return apperror.BadRequest("you cannot remove ROOT from yourself")
	default:
		return apperror.Internal(err)
	}
}

// MaxRoleName is the role column width.
const MaxRoleName = 36

// Service owns the access-control rules.
type Service struct {
	repo Repository
	now  func() time.Time
}

// NewService wires the access service.
func NewService(repo Repository) *Service { return &Service{repo: repo, now: time.Now} }

// ---- permissions -----------------------------------------------------------

// ListPermissions returns the catalogue, sorted by code.
func (s *Service) ListPermissions(ctx context.Context, f PermissionFilter) ([]PermissionRow, error) {
	return s.repo.ListPermissions(ctx, f)
}

// CreatePermission adds a code ("module.action") in a scope to the master
// catalogue. ROOT grants it automatically; other roles get it via
// SetRolePermissions.
func (s *Service) CreatePermission(ctx context.Context, code, scope string) (*Permission, error) {
	code = strings.ToLower(strings.TrimSpace(code))
	scope = strings.ToLower(strings.TrimSpace(scope))
	if !ValidScope(scope) {
		return nil, invalid("scope must be platform or organization")
	}
	if code == "" {
		return nil, invalid("code is required")
	}
	if len(code) > 255 || !ValidCode(code) {
		return nil, invalid("code must look like module.action (lowercase letters, digits, underscores)")
	}
	module, action := SplitCode(code)
	now := s.now().UTC()
	p := &Permission{
		ID: uuid.NewString(), Code: code, Module: module, Action: action, Scope: scope,
		Status: StatusActive, CreatedAt: &now, UpdatedAt: &now,
	}
	if err := s.repo.CreatePermission(ctx, p); err != nil {
		return nil, mapErr(err)
	}
	return p, nil
}

// SetPermissionStatus activates or deactivates a permission. Codes are
// immutable so future enforcement can rely on them.
func (s *Service) SetPermissionStatus(ctx context.Context, id, status string) (*Permission, error) {
	if status != StatusActive && status != StatusInactive {
		return nil, invalid("status must be active or inactive")
	}
	if err := s.repo.SetPermissionStatus(ctx, id, status, s.now().UTC()); err != nil {
		return nil, mapErr(err)
	}
	return s.repo.GetPermission(ctx, id)
}

// ---- roles -------------------------------------------------------------------

// ListRoles returns roles with their organization, parent and counts.
func (s *Service) ListRoles(ctx context.Context, f RoleFilter) ([]RoleRow, error) {
	return s.repo.ListRoles(ctx, f)
}

// RoleDetail is a role and the permissions it grants.
type RoleDetail struct {
	RoleRow
	PermissionIDs []string
}

// GetRole returns one role with its permission ids.
func (s *Service) GetRole(ctx context.Context, id string) (*RoleDetail, error) {
	row, err := s.repo.GetRole(ctx, id)
	if err != nil {
		return nil, mapErr(err)
	}
	ids, err := s.repo.RolePermissionIDs(ctx, id)
	if err != nil {
		return nil, mapErr(err)
	}
	return &RoleDetail{RoleRow: *row, PermissionIDs: ids}, nil
}

func normalizeRoleName(name string) (string, error) {
	name = strings.ToUpper(strings.Join(strings.Fields(name), "_"))
	if name == "" {
		return "", invalid("name is required")
	}
	if len(name) > MaxRoleName {
		return "", invalid("name must be at most 36 characters")
	}
	for _, r := range name {
		if !(r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-') {
			return "", invalid("name may only use letters, digits, - and _")
		}
	}
	return name, nil
}

// checkParent ensures parentID is a live platform role and that making it
// the parent of roleID ("" for a new role) does not create a cycle.
func (s *Service) checkParent(ctx context.Context, roleID, parentID string) error {
	parents, err := s.repo.PlatformParents(ctx)
	if err != nil {
		return mapErr(err)
	}
	if _, ok := parents[parentID]; !ok {
		return invalid("parent must be a platform role")
	}
	for cur, hops := parentID, 0; cur != "" && hops <= len(parents); cur, hops = parents[cur], hops+1 {
		if cur == roleID && roleID != "" {
			return invalid("parent would create a cycle")
		}
	}
	return nil
}

func (s *Service) rootID(ctx context.Context) (string, error) {
	rows, err := s.repo.ListRoles(ctx, RoleFilter{Scope: "platform"})
	if err != nil {
		return "", mapErr(err)
	}
	for _, r := range rows {
		if r.Name == RoleRoot {
			return r.ID, nil
		}
	}
	return "", mapErr(ErrRootMissing)
}

// CreateRole adds a platform role under parentID (ROOT when
// empty). Organizations cannot create roles yet.
func (s *Service) CreateRole(ctx context.Context, name, parentID string) (*RoleDetail, error) {
	name, err := normalizeRoleName(name)
	if err != nil {
		return nil, mapErr(err)
	}
	if name == RoleRoot || name == RoleAdmin || name == RoleDriver {
		return nil, invalid("ROOT and ADMIN are reserved")
	}
	if taken, err := s.repo.PlatformRoleNameTaken(ctx, name, ""); err != nil {
		return nil, mapErr(err)
	} else if taken {
		return nil, mapErr(ErrRoleNameTaken)
	}
	if strings.TrimSpace(parentID) == "" {
		if parentID, err = s.rootID(ctx); err != nil {
			return nil, mapErr(err)
		}
	}
	if err := s.checkParent(ctx, "", parentID); err != nil {
		return nil, mapErr(err)
	}
	now := s.now().UTC()
	ro := &Role{
		ID: uuid.NewString(), Name: name, ParentID: &parentID, Status: StatusActive,
		CreatedAt: &now, UpdatedAt: &now,
	}
	if err := s.repo.CreateRole(ctx, ro); err != nil {
		return nil, mapErr(err)
	}
	return s.GetRole(ctx, ro.ID)
}

// UpdateRole renames, re-parents or (de)activates a custom platform role.
// Built-in roles (ROOT, org ADMIN) cannot be changed.
func (s *Service) UpdateRole(ctx context.Context, id string, in UpdateRoleInput) (*RoleDetail, error) {
	row, err := s.repo.GetRole(ctx, id)
	if err != nil {
		return nil, mapErr(err)
	}
	if row.IsSystem() || !row.IsPlatform() {
		return nil, mapErr(ErrSystemRole)
	}
	fields := map[string]any{"updated_at": s.now().UTC()}
	if in.Name != nil {
		name, err := normalizeRoleName(*in.Name)
		if err != nil {
			return nil, mapErr(err)
		}
		if name == RoleRoot || name == RoleAdmin || name == RoleDriver {
			return nil, invalid("ROOT and ADMIN are reserved")
		}
		if taken, err := s.repo.PlatformRoleNameTaken(ctx, name, id); err != nil {
			return nil, mapErr(err)
		} else if taken {
			return nil, mapErr(ErrRoleNameTaken)
		}
		fields["role"] = name
	}
	if in.ParentID != nil {
		if *in.ParentID == id {
			return nil, invalid("a role cannot be its own parent")
		}
		if err := s.checkParent(ctx, id, *in.ParentID); err != nil {
			return nil, mapErr(err)
		}
		fields["role_id_parent"] = *in.ParentID
	}
	if in.Status != nil {
		if *in.Status != StatusActive && *in.Status != StatusInactive {
			return nil, invalid("status must be active or inactive")
		}
		fields["status"] = *in.Status
	}
	if err := s.repo.UpdateRole(ctx, id, fields); err != nil {
		return nil, mapErr(err)
	}
	return s.GetRole(ctx, id)
}

// DeleteRole removes a custom platform role that has no users and no
// child roles.
func (s *Service) DeleteRole(ctx context.Context, id string) error {
	row, err := s.repo.GetRole(ctx, id)
	if err != nil {
		return mapErr(err)
	}
	if row.IsSystem() || !row.IsPlatform() {
		return mapErr(ErrSystemRole)
	}
	if row.UserCount > 0 {
		return mapErr(ErrRoleInUse)
	}
	parents, err := s.repo.PlatformParents(ctx)
	if err != nil {
		return mapErr(err)
	}
	for _, p := range parents {
		if p == id {
			return mapErr(ErrRoleInUse)
		}
	}
	return s.repo.DeleteRole(ctx, id, s.now().UTC())
}

// SetRolePermissions replaces the permissions a role grants. ROOT always
// grants everything and cannot be edited; organization roles cannot hold
// platform permissions.
func (s *Service) SetRolePermissions(ctx context.Context, id string, permissionIDs []string) (*RoleDetail, error) {
	row, err := s.repo.GetRole(ctx, id)
	if err != nil {
		return nil, mapErr(err)
	}
	if row.IsPlatform() && row.Name == RoleRoot {
		return nil, mapErr(ErrSystemRole)
	}
	ids := dedupe(permissionIDs)
	perms, err := s.repo.PermissionsByIDs(ctx, ids)
	if err != nil {
		return nil, mapErr(err)
	}
	if len(perms) != len(ids) {
		return nil, invalid("unknown permission")
	}
	for _, p := range perms {
		if !row.IsPlatform() && p.Scope == ScopePlatform {
			return nil, invalid("organization roles cannot hold Platform Console permissions (" + p.Code + ")")
		}
	}
	if err := s.repo.ReplaceRolePermissions(ctx, &row.Role, ids, s.now().UTC()); err != nil {
		return nil, mapErr(err)
	}
	return s.GetRole(ctx, id)
}

// ---- users -------------------------------------------------------------------

// UserPage is one page of users.
type UserPage struct {
	Items  []UserRow
	Total  int64
	Limit  int
	Offset int
}

// ListUsers pages users with their roles.
func (s *Service) ListUsers(ctx context.Context, f UserFilter, limit, offset int) (*UserPage, error) {
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}
	items, total, err := s.repo.ListUsers(ctx, f, limit, offset)
	if err != nil {
		return nil, mapErr(err)
	}
	return &UserPage{Items: items, Total: total, Limit: limit, Offset: offset}, nil
}

// SetUserRoles replaces a user's roles. platform employees may only hold
// platform roles; company users only roles of their own organization. A
// user always keeps at least one role, and nobody can drop ROOT from
// themselves (to avoid locking the console out).
func (s *Service) SetUserRoles(ctx context.Context, actorID, userID string, roleIDs []string) (*UserRow, error) {
	u, err := s.repo.GetUser(ctx, userID)
	if err != nil {
		return nil, mapErr(err)
	}
	ids := dedupe(roleIDs)
	if len(ids) == 0 {
		return nil, invalid("a user needs at least one role")
	}
	roles, err := s.repo.RolesByIDs(ctx, ids)
	if err != nil {
		return nil, mapErr(err)
	}
	if len(roles) != len(ids) {
		return nil, invalid("unknown role")
	}
	keepsRoot := false
	for _, ro := range roles {
		switch {
		case u.UserType == "ADMIN" && !ro.IsPlatform():
			return nil, invalid("platform employees can only hold platform roles")
		case u.UserType != "ADMIN" && (ro.IsPlatform() || *ro.OrganizationID != u.OrganizationID):
			return nil, invalid("company users can only hold roles of their own organization")
		}
		if ro.IsPlatform() && ro.Name == RoleRoot {
			keepsRoot = true
		}
	}
	if actorID == userID && !keepsRoot {
		for _, r := range u.Roles {
			if r.Name == RoleRoot && r.OrganizationID == "" {
				return nil, mapErr(ErrSelfRootRemove)
			}
		}
	}
	if err := s.repo.ReplaceUserRoles(ctx, u, ids, s.now().UTC()); err != nil {
		return nil, mapErr(err)
	}
	return s.repo.GetUser(ctx, userID)
}

// Effective returns a user's active role names and permission codes.
func (s *Service) Effective(ctx context.Context, userID, scope string) ([]string, []string, error) {
	return s.repo.Effective(ctx, userID, scope)
}

func dedupe(in []string) []string {
	seen := make(map[string]bool, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}
