// Package access is role-based access control: the master permission
// catalogue, roles (with a parent hierarchy), which permissions a role
// grants, and which roles a user holds (migration 000002).
//
//   - ROOT   — platform role (organization_id NULL) at the top of the tree,
//     held by platform employees; always grants every permission.
//   - ADMIN  — each organization's own root role (parent ROOT), held by the
//     Admin Organisasi; grants every organization permission.
//   - DRIVER — each organization's driver role (parent ADMIN); grants the
//     driver subset (catalogue.go).
//
// Only these built-in roles exist; organizations cannot create their own
// roles, and only the Platform Console manages roles. Every console endpoint is guarded by a permission
// code via Require (middleware.go); /me exposes the effective permissions so
// the UI can hide what the caller cannot use.
package access

import (
	"regexp"
	"strings"
	"time"

	"gorm.io/gorm"
)

// Built-in role names.
const (
	RoleRoot   = "ROOT"
	RoleAdmin  = "ADMIN"
	RoleDriver = "DRIVER"
)

// Statuses for roles and permissions.
const (
	StatusActive   = "active"
	StatusInactive = "inactive"
)

// Permission scopes (permission.scope). A code is unique per scope.
const (
	// ScopePlatform permissions guard the Platform Console; only platform
	// roles (ROOT and roles under it) can hold them.
	ScopePlatform = "platform"
	// ScopeOrganization permissions guard the Admin Console.
	ScopeOrganization = "organization"
)

// ValidScope reports whether s is a known permission scope.
func ValidScope(s string) bool { return s == ScopePlatform || s == ScopeOrganization }

var codePattern = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)+$`)

// ValidCode reports whether code is "module.action" in lower snake case
// (at least two dot-separated segments).
func ValidCode(code string) bool { return codePattern.MatchString(code) }

// SplitCode derives module (everything before the last dot) and action
// (the last segment) from a code.
func SplitCode(code string) (module, action string) {
	i := strings.LastIndex(code, ".")
	if i < 0 {
		return code, ""
	}
	return code[:i], code[i+1:]
}

// Role mirrors `role`.
type Role struct {
	ID             string         `gorm:"column:id;primaryKey;type:varchar(36)"`
	OrganizationID *string        `gorm:"column:organization_id;type:varchar(36)"`
	Name           string         `gorm:"column:role;type:varchar(36)"`
	ParentID       *string        `gorm:"column:role_id_parent;type:varchar(36)"`
	Status         string         `gorm:"column:status;type:varchar(32)"`
	CreatedAt      *time.Time     `gorm:"column:created_at;type:timestamptz"`
	UpdatedAt      *time.Time     `gorm:"column:updated_at;type:timestamptz"`
	DeletedAt      gorm.DeletedAt `gorm:"column:deleted_at;type:timestamptz;index"`
}

// TableName pins the table name.
func (Role) TableName() string { return "role" }

// IsSystem reports whether the role is built in (ROOT, or an org ADMIN or DRIVER):
// it cannot be renamed, re-parented, deactivated or deleted.
func (r *Role) IsSystem() bool {
	if r.OrganizationID == nil {
		return r.Name == RoleRoot
	}
	return r.Name == RoleAdmin || r.Name == RoleDriver
}

// IsPlatform reports whether the role belongs to the Platform Console.
func (r *Role) IsPlatform() bool { return r.OrganizationID == nil }

// Permission mirrors `permission`.
type Permission struct {
	ID             string         `gorm:"column:id;primaryKey;type:varchar(36)"`
	OrganizationID *string        `gorm:"column:organization_id;type:varchar(36)"`
	Code           string         `gorm:"column:code;type:varchar(255)"`
	Module         string         `gorm:"column:module;type:varchar(255)"`
	Action         string         `gorm:"column:action;type:varchar(255)"`
	Scope          string         `gorm:"column:scope;type:varchar(32)"`
	Status         string         `gorm:"column:status;type:varchar(32)"`
	CreatedAt      *time.Time     `gorm:"column:created_at;type:timestamptz"`
	UpdatedAt      *time.Time     `gorm:"column:updated_at;type:timestamptz"`
	DeletedAt      gorm.DeletedAt `gorm:"column:deleted_at;type:timestamptz;index"`
}

// TableName pins the table name.
func (Permission) TableName() string { return "permission" }

// RolePermission mirrors `role_permission`.
type RolePermission struct {
	ID             string         `gorm:"column:id;primaryKey;type:varchar(36)"`
	OrganizationID *string        `gorm:"column:organization_id;type:varchar(36)"`
	RoleID         string         `gorm:"column:role_id;type:varchar(36)"`
	PermissionID   string         `gorm:"column:permission_id;type:varchar(36)"`
	CreatedAt      *time.Time     `gorm:"column:created_at;type:timestamptz"`
	UpdatedAt      *time.Time     `gorm:"column:updated_at;type:timestamptz"`
	DeletedAt      gorm.DeletedAt `gorm:"column:deleted_at;type:timestamptz;index"`
}

// TableName pins the table name.
func (RolePermission) TableName() string { return "role_permission" }

// UserRole mirrors `user_role`.
type UserRole struct {
	ID             string         `gorm:"column:id;primaryKey;type:varchar(36)"`
	OrganizationID *string        `gorm:"column:organization_id;type:varchar(36)"`
	UserID         string         `gorm:"column:user_id;type:varchar(36)"`
	RoleID         string         `gorm:"column:role_id;type:varchar(36)"`
	CreatedAt      *time.Time     `gorm:"column:created_at;type:timestamptz"`
	UpdatedAt      *time.Time     `gorm:"column:updated_at;type:timestamptz"`
	DeletedAt      gorm.DeletedAt `gorm:"column:deleted_at;type:timestamptz;index"`
}

// TableName pins the table name.
func (UserRole) TableName() string { return "user_role" }

func strPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
