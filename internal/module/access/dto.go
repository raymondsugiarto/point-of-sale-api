package access

import (
	"time"

	"github.com/raymondsugiarto/point-of-sale-api/internal/pagination"
)

// Naming convention: <Action><Entity>Input = handler payload, <Entity>Output = response "data".

// ListPermissionsInput is the query of GET /permissions: ?search=&scope=
type ListPermissionsInput struct {
	Search string `query:"search" validate:"omitempty,max=100"`
	Scope  string `query:"scope"  validate:"omitempty,oneof=platform organization"`
}

// CreatePermissionInput is the body of POST /permissions.
type CreatePermissionInput struct {
	Code  string `json:"code"  validate:"required,max=255"`
	Scope string `json:"scope" validate:"required,oneof=platform organization"`
}

// UpdatePermissionInput is the body of PATCH /permissions/:id. Codes are immutable; only the status changes.
type UpdatePermissionInput struct {
	Status string `json:"status" validate:"required,oneof=active inactive"`
}

// ListRolesInput is the query of GET /roles: ?scope=&organization_id=&search=
type ListRolesInput struct {
	Scope          string `query:"scope"           validate:"omitempty,oneof=platform organization"`
	OrganizationID string `query:"organization_id" validate:"omitempty,uuid"`
	Search         string `query:"search"          validate:"omitempty,max=100"`
}

// CreateRoleInput is the body of POST /roles (platform roles only).
type CreateRoleInput struct {
	Name     string `json:"name"      validate:"required,max=36"`
	ParentID string `json:"parent_id" validate:"omitempty,uuid"`
}

// UpdateRoleInput is the body of PATCH /roles/:id. Pointers tell "not sent" from "sent empty".
type UpdateRoleInput struct {
	Name     *string `json:"name"      validate:"omitempty,max=36"`
	ParentID *string `json:"parent_id" validate:"omitempty,uuid"`
	Status   *string `json:"status"    validate:"omitempty,oneof=active inactive"`
}

// SetRolePermissionsInput is the body of PUT /roles/:id/permissions.
type SetRolePermissionsInput struct {
	PermissionIDs []string `json:"permission_ids" validate:"dive,uuid"`
}

// ListUsersInput is the query of GET /users: ?page=&page_size=&search=&user_type=
type ListUsersInput struct {
	pagination.Input
	Search   string `query:"search"    validate:"omitempty,max=100"`
	UserType string `query:"user_type" validate:"omitempty,oneof=ADMIN COMPANY"`
}

// SetUserRolesInput is the body of PUT /users/:id/roles.
type SetUserRolesInput struct {
	RoleIDs []string `json:"role_ids" validate:"dive,uuid"`
}

// PermissionOutput is one catalogue entry.
type PermissionOutput struct {
	ID        string     `json:"id"`
	Code      string     `json:"code"`
	Module    string     `json:"module"`
	Action    string     `json:"action"`
	Status    string     `json:"status"`
	Scope     string     `json:"scope"` // platform | organization
	RoleCount int64      `json:"role_count"`
	CreatedAt *time.Time `json:"created_at"`
}

func toPermissionOutput(p *Permission, roleCount int64) PermissionOutput {
	return PermissionOutput{
		ID: p.ID, Code: p.Code, Module: p.Module, Action: p.Action, Status: p.Status,
		Scope: p.Scope, RoleCount: roleCount, CreatedAt: p.CreatedAt,
	}
}

// RoleOutput is one role.
type RoleOutput struct {
	ID               string   `json:"id"`
	Name             string   `json:"name"`
	OrganizationID   string   `json:"organization_id"`
	OrganizationName string   `json:"organization_name"`
	ParentID         string   `json:"parent_id"`
	ParentName       string   `json:"parent_name"`
	Status           string   `json:"status"`
	Scope            string   `json:"scope"` // platform | organization
	System           bool     `json:"system"`
	PermissionCount  int64    `json:"permission_count"`
	UserCount        int64    `json:"user_count"`
	PermissionIDs    []string `json:"permission_ids,omitempty"`
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func toRoleOutput(r *RoleRow) RoleOutput {
	scope := "organization"
	if r.IsPlatform() {
		scope = "platform"
	}
	return RoleOutput{
		ID: r.ID, Name: r.Name, OrganizationID: deref(r.OrganizationID), OrganizationName: r.OrganizationName,
		ParentID: deref(r.ParentID), ParentName: r.ParentName, Status: r.Status, Scope: scope,
		System: r.IsSystem(), PermissionCount: r.PermissionCount, UserCount: r.UserCount,
	}
}

func toRoleDetailOutput(d *RoleDetail) RoleOutput {
	r := toRoleOutput(&d.RoleRow)
	r.PermissionIDs = d.PermissionIDs
	if r.PermissionIDs == nil {
		r.PermissionIDs = []string{}
	}
	return r
}

// RoleRefOutput is a role's id and name.
type RoleRefOutput struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// UserOutput is a user with roles.
type UserOutput struct {
	ID               string          `json:"id"`
	FullName         string          `json:"full_name"`
	Email            string          `json:"email"`
	UserType         string          `json:"user_type"`
	OrganizationID   string          `json:"organization_id"`
	OrganizationName string          `json:"organization_name"`
	Roles            []RoleRefOutput `json:"roles"`
}

func toUserOutput(u *UserRow) UserOutput {
	out := UserOutput{
		ID: u.ID, FullName: u.FullName, Email: u.Email, UserType: u.UserType,
		OrganizationID: u.OrganizationID, OrganizationName: u.OrganizationName,
		Roles: make([]RoleRefOutput, 0, len(u.Roles)),
	}
	for _, r := range u.Roles {
		out.Roles = append(out.Roles, RoleRefOutput{ID: r.ID, Name: r.Name})
	}
	return out
}
