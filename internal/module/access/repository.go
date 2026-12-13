package access

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// PermissionRow is a permission with how many roles grant it.
type PermissionRow struct {
	Permission
	RoleCount int64
}

// RoleRow is a role with names and usage counts for listing.
type RoleRow struct {
	Role
	OrganizationName string
	ParentName       string
	PermissionCount  int64
	UserCount        int64
}

// UserRow is a user with the roles they hold.
type UserRow struct {
	ID               string
	FullName         string
	Email            string
	UserType         string
	OrganizationID   string
	OrganizationName string
	// Roles is filled by attachRoles, not by the user query.
	Roles []RoleRef `gorm:"-"`
}

// RoleRef is a role's id and name.
type RoleRef struct {
	ID             string
	Name           string
	OrganizationID string
}

// PermissionFilter narrows the permission list.
type PermissionFilter struct {
	Search string // code
	Scope  string // ScopePlatform | ScopeOrganization | "" (all)
}

// RoleFilter narrows the role list.
type RoleFilter struct {
	Scope          string // "platform" | "organization" | ""
	OrganizationID string
	Search         string
}

// UserFilter narrows the user list.
type UserFilter struct {
	Search   string // name / email / organization
	UserType string // ADMIN | COMPANY | ""
}

// Repository is the only thing that calls GORM for access control.
type Repository interface {
	ListPermissions(ctx context.Context, f PermissionFilter) ([]PermissionRow, error)
	GetPermission(ctx context.Context, id string) (*Permission, error)
	PermissionCodeTaken(ctx context.Context, code string) (bool, error)
	CreatePermission(ctx context.Context, p *Permission) error
	SetPermissionStatus(ctx context.Context, id, status string, now time.Time) error
	PermissionsByIDs(ctx context.Context, ids []string) ([]Permission, error)

	ListRoles(ctx context.Context, f RoleFilter) ([]RoleRow, error)
	GetRole(ctx context.Context, id string) (*RoleRow, error)
	RolePermissionIDs(ctx context.Context, roleID string) ([]string, error)
	PlatformRoleNameTaken(ctx context.Context, name, excludeID string) (bool, error)
	PlatformParents(ctx context.Context) (map[string]string, error) // role id → parent id
	CreateRole(ctx context.Context, r *Role) error
	UpdateRole(ctx context.Context, id string, fields map[string]any) error
	DeleteRole(ctx context.Context, id string, now time.Time) error
	ReplaceRolePermissions(ctx context.Context, role *Role, permissionIDs []string, now time.Time) error

	ListUsers(ctx context.Context, f UserFilter, limit, offset int) ([]UserRow, int64, error)
	GetUser(ctx context.Context, id string) (*UserRow, error)
	RolesByIDs(ctx context.Context, ids []string) ([]Role, error)
	ReplaceUserRoles(ctx context.Context, user *UserRow, roleIDs []string, now time.Time) error

	// Effective returns the active roles a user holds and the active
	// permission codes in scope they grant (every code for ROOT).
	Effective(ctx context.Context, userID, scope string) (roles []string, codes []string, err error)
}

// ErrNotFound is returned for a missing role, permission or user.
var ErrNotFound = errors.New("access: not found")

type repository struct{ db *gorm.DB }

// NewRepository wires a Repository over the given *gorm.DB.
func NewRepository(db *gorm.DB) Repository { return &repository{db: db} }

// ---- permissions -----------------------------------------------------------

func (r *repository) ListPermissions(ctx context.Context, f PermissionFilter) ([]PermissionRow, error) {
	q := r.db.WithContext(ctx).Table(`"permission" AS p`).
		Select(`p.*, (SELECT count(*) FROM role_permission rp JOIN "role" ro ON ro.id = rp.role_id AND ro.deleted_at IS NULL
			WHERE rp.permission_id = p.id AND rp.deleted_at IS NULL) AS role_count`).
		Where("p.deleted_at IS NULL")
	if s := strings.TrimSpace(f.Search); s != "" {
		q = q.Where("LOWER(p.code) LIKE ?", "%"+strings.ToLower(s)+"%")
	}
	if f.Scope != "" {
		q = q.Where("p.scope = ?", f.Scope)
	}
	var rows []PermissionRow
	// Organization permissions first, then the Platform Console's.
	err := q.Order("CASE WHEN p.scope = 'platform' THEN 1 ELSE 0 END, p.code ASC").Scan(&rows).Error
	return rows, err
}

func (r *repository) GetPermission(ctx context.Context, id string) (*Permission, error) {
	var p Permission
	if err := r.db.WithContext(ctx).Where("id = ?", id).Take(&p).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &p, nil
}

func (r *repository) PermissionCodeTaken(ctx context.Context, code string) (bool, error) {
	var n int64
	err := r.db.WithContext(ctx).Model(&Permission{}).Where("LOWER(code) = ?", strings.ToLower(code)).Count(&n).Error
	return n > 0, err
}

func (r *repository) CreatePermission(ctx context.Context, p *Permission) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var n int64
		// FOR UPDATE: two writers adding the same code queue behind each other (no UNIQUE in the database).
		var held []string
		if err := tx.Model(&Permission{}).Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("scope = ? AND LOWER(code) = ?", p.Scope, strings.ToLower(p.Code)).Pluck("id", &held).Error; err != nil {
			return err
		}
		n = int64(len(held))
		if n > 0 {
			return ErrCodeTaken
		}
		if err := tx.Create(p).Error; err != nil {
			return err
		}
		// ROOT always grants every permission.
		root, err := rootRoleID(tx)
		if err != nil {
			return err
		}
		return tx.Create(&RolePermission{
			ID: uuid.NewString(), RoleID: root, PermissionID: p.ID,
			CreatedAt: p.CreatedAt, UpdatedAt: p.CreatedAt,
		}).Error
	})
}

func (r *repository) SetPermissionStatus(ctx context.Context, id, status string, now time.Time) error {
	res := r.db.WithContext(ctx).Model(&Permission{}).Where("id = ?", id).
		Updates(map[string]any{"status": status, "updated_at": now})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *repository) PermissionsByIDs(ctx context.Context, ids []string) ([]Permission, error) {
	var ps []Permission
	if len(ids) == 0 {
		return ps, nil
	}
	err := r.db.WithContext(ctx).Where("id IN ?", ids).Find(&ps).Error
	return ps, err
}

// ---- roles -------------------------------------------------------------------

func (r *repository) roleQuery(ctx context.Context) *gorm.DB {
	return r.db.WithContext(ctx).Table(`"role" AS ro`).
		Joins("LEFT JOIN organization AS o ON o.id = ro.organization_id").
		Joins(`LEFT JOIN "role" AS pa ON pa.id = ro.role_id_parent AND pa.deleted_at IS NULL`).
		Select(`ro.*, o.name AS organization_name, pa.role AS parent_name,
			(SELECT count(*) FROM role_permission rp JOIN "permission" p ON p.id = rp.permission_id AND p.deleted_at IS NULL
				WHERE rp.role_id = ro.id AND rp.deleted_at IS NULL) AS permission_count,
			(SELECT count(*) FROM user_role ur JOIN "user" u ON u.id = ur.user_id AND u.deleted_at IS NULL
				WHERE ur.role_id = ro.id AND ur.deleted_at IS NULL) AS user_count`).
		Where("ro.deleted_at IS NULL")
}

type roleScan struct {
	Role             `gorm:"embedded"`
	OrganizationName *string
	ParentName       *string
	PermissionCount  int64
	UserCount        int64
}

func toRoleRow(s roleScan) RoleRow {
	row := RoleRow{Role: s.Role, PermissionCount: s.PermissionCount, UserCount: s.UserCount}
	if s.OrganizationName != nil {
		row.OrganizationName = *s.OrganizationName
	}
	if s.ParentName != nil {
		row.ParentName = *s.ParentName
	}
	return row
}

func (r *repository) ListRoles(ctx context.Context, f RoleFilter) ([]RoleRow, error) {
	q := r.roleQuery(ctx)
	switch f.Scope {
	case "platform":
		q = q.Where("ro.organization_id IS NULL")
	case "organization":
		q = q.Where("ro.organization_id IS NOT NULL")
	}
	if id := strings.TrimSpace(f.OrganizationID); id != "" {
		q = q.Where("ro.organization_id = ?", id)
	}
	if s := strings.TrimSpace(f.Search); s != "" {
		like := "%" + strings.ToLower(s) + "%"
		q = q.Where("(LOWER(ro.role) LIKE ? OR LOWER(o.name) LIKE ?)", like, like)
	}
	var scans []roleScan
	if err := q.Order("ro.organization_id NULLS FIRST, CASE WHEN ro.role IN ('ROOT','ADMIN') THEN 0 ELSE 1 END, o.name, ro.role").
		Scan(&scans).Error; err != nil {
		return nil, err
	}
	out := make([]RoleRow, 0, len(scans))
	for _, s := range scans {
		out = append(out, toRoleRow(s))
	}
	return out, nil
}

func (r *repository) GetRole(ctx context.Context, id string) (*RoleRow, error) {
	var scans []roleScan
	if err := r.roleQuery(ctx).Where("ro.id = ?", id).Limit(1).Scan(&scans).Error; err != nil {
		return nil, err
	}
	if len(scans) == 0 {
		return nil, ErrNotFound
	}
	row := toRoleRow(scans[0])
	return &row, nil
}

func (r *repository) RolePermissionIDs(ctx context.Context, roleID string) ([]string, error) {
	var ids []string
	err := r.db.WithContext(ctx).Model(&RolePermission{}).Where("role_id = ?", roleID).Pluck("permission_id", &ids).Error
	return ids, err
}

func (r *repository) PlatformRoleNameTaken(ctx context.Context, name, excludeID string) (bool, error) {
	var n int64
	q := r.db.WithContext(ctx).Model(&Role{}).Where("organization_id IS NULL AND UPPER(role) = ?", strings.ToUpper(name))
	if excludeID != "" {
		q = q.Where("id <> ?", excludeID)
	}
	err := q.Count(&n).Error
	return n > 0, err
}

func (r *repository) PlatformParents(ctx context.Context) (map[string]string, error) {
	var roles []Role
	if err := r.db.WithContext(ctx).Where("organization_id IS NULL").Find(&roles).Error; err != nil {
		return nil, err
	}
	out := make(map[string]string, len(roles))
	for _, ro := range roles {
		p := ""
		if ro.ParentID != nil {
			p = *ro.ParentID
		}
		out[ro.ID] = p
	}
	return out, nil
}

func (r *repository) CreateRole(ctx context.Context, ro *Role) error {
	return r.db.WithContext(ctx).Create(ro).Error
}

func (r *repository) UpdateRole(ctx context.Context, id string, fields map[string]any) error {
	res := r.db.WithContext(ctx).Model(&Role{}).Where("id = ?", id).Updates(fields)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *repository) DeleteRole(ctx context.Context, id string, now time.Time) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&RolePermission{}).Where("role_id = ?", id).Updates(map[string]any{"deleted_at": now, "updated_at": now}).Error; err != nil {
			return err
		}
		return tx.Model(&Role{}).Where("id = ?", id).Updates(map[string]any{"deleted_at": now, "updated_at": now}).Error
	})
}

func (r *repository) ReplaceRolePermissions(ctx context.Context, role *Role, permissionIDs []string, now time.Time) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var current []string
		if err := tx.Model(&RolePermission{}).Where("role_id = ?", role.ID).Pluck("permission_id", &current).Error; err != nil {
			return err
		}
		want := make(map[string]bool, len(permissionIDs))
		for _, id := range permissionIDs {
			want[id] = true
		}
		have := make(map[string]bool, len(current))
		var remove []string
		for _, id := range current {
			have[id] = true
			if !want[id] {
				remove = append(remove, id)
			}
		}
		if len(remove) > 0 {
			if err := tx.Model(&RolePermission{}).Where("role_id = ? AND permission_id IN ?", role.ID, remove).
				Updates(map[string]any{"deleted_at": now, "updated_at": now}).Error; err != nil {
				return err
			}
		}
		var add []RolePermission
		for _, id := range permissionIDs {
			if !have[id] {
				add = append(add, RolePermission{
					ID: uuid.NewString(), OrganizationID: role.OrganizationID, RoleID: role.ID,
					PermissionID: id, CreatedAt: &now, UpdatedAt: &now,
				})
			}
		}
		if len(add) > 0 {
			return tx.Create(&add).Error
		}
		return nil
	})
}

// ---- users -------------------------------------------------------------------

func (r *repository) userQuery(ctx context.Context) *gorm.DB {
	return r.db.WithContext(ctx).Table(`"user" AS u`).
		Joins("LEFT JOIN organization AS o ON o.id = u.organization_id").
		Select(`u.id, u.full_name, u.email, COALESCE(NULLIF(u.user_type, ''), 'COMPANY') AS user_type,
			COALESCE(u.organization_id, '') AS organization_id, COALESCE(o.name, '') AS organization_name`).
		Where("u.deleted_at IS NULL")
}

func (r *repository) attachRoles(ctx context.Context, users []UserRow) error {
	if len(users) == 0 {
		return nil
	}
	ids := make([]string, 0, len(users))
	idx := make(map[string]int, len(users))
	for i, u := range users {
		ids = append(ids, u.ID)
		idx[u.ID] = i
	}
	var rows []struct {
		UserID         string
		RoleID         string
		Role           string
		OrganizationID *string
	}
	if err := r.db.WithContext(ctx).Raw(`SELECT ur.user_id, ro.id AS role_id, ro.role, ro.organization_id
		FROM user_role ur JOIN "role" ro ON ro.id = ur.role_id AND ro.deleted_at IS NULL
		WHERE ur.deleted_at IS NULL AND ur.user_id IN ? ORDER BY ro.role`, ids).Scan(&rows).Error; err != nil {
		return err
	}
	for _, x := range rows {
		org := ""
		if x.OrganizationID != nil {
			org = *x.OrganizationID
		}
		i := idx[x.UserID]
		users[i].Roles = append(users[i].Roles, RoleRef{ID: x.RoleID, Name: x.Role, OrganizationID: org})
	}
	return nil
}

func (r *repository) ListUsers(ctx context.Context, f UserFilter, limit, offset int) ([]UserRow, int64, error) {
	q := r.userQuery(ctx)
	if t := strings.TrimSpace(f.UserType); t != "" {
		q = q.Where("COALESCE(NULLIF(u.user_type, ''), 'COMPANY') = ?", t)
	}
	if s := strings.TrimSpace(f.Search); s != "" {
		like := "%" + strings.ToLower(s) + "%"
		q = q.Where("(LOWER(u.full_name) LIKE ? OR LOWER(u.email) LIKE ? OR LOWER(o.name) LIKE ?)", like, like, like)
	}
	var total int64
	if err := q.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var users []UserRow
	if err := q.Order("CASE WHEN u.user_type = 'ADMIN' THEN 0 ELSE 1 END, u.created_at DESC").
		Limit(limit).Offset(offset).Scan(&users).Error; err != nil {
		return nil, 0, err
	}
	if err := r.attachRoles(ctx, users); err != nil {
		return nil, 0, err
	}
	return users, total, nil
}

func (r *repository) GetUser(ctx context.Context, id string) (*UserRow, error) {
	var users []UserRow
	if err := r.userQuery(ctx).Where("u.id = ?", id).Limit(1).Scan(&users).Error; err != nil {
		return nil, err
	}
	if len(users) == 0 {
		return nil, ErrNotFound
	}
	if err := r.attachRoles(ctx, users); err != nil {
		return nil, err
	}
	return &users[0], nil
}

func (r *repository) RolesByIDs(ctx context.Context, ids []string) ([]Role, error) {
	var roles []Role
	if len(ids) == 0 {
		return roles, nil
	}
	err := r.db.WithContext(ctx).Where("id IN ?", ids).Find(&roles).Error
	return roles, err
}

func (r *repository) ReplaceUserRoles(ctx context.Context, u *UserRow, roleIDs []string, now time.Time) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var current []string
		if err := tx.Model(&UserRole{}).Where("user_id = ?", u.ID).Pluck("role_id", &current).Error; err != nil {
			return err
		}
		want := make(map[string]bool, len(roleIDs))
		for _, id := range roleIDs {
			want[id] = true
		}
		have := make(map[string]bool, len(current))
		var remove []string
		for _, id := range current {
			have[id] = true
			if !want[id] {
				remove = append(remove, id)
			}
		}
		if len(remove) > 0 {
			if err := tx.Model(&UserRole{}).Where("user_id = ? AND role_id IN ?", u.ID, remove).
				Updates(map[string]any{"deleted_at": now, "updated_at": now}).Error; err != nil {
				return err
			}
		}
		var add []UserRole
		for _, id := range roleIDs {
			if !have[id] {
				add = append(add, UserRole{
					ID: uuid.NewString(), OrganizationID: strPtr(u.OrganizationID), UserID: u.ID,
					RoleID: id, CreatedAt: &now, UpdatedAt: &now,
				})
			}
		}
		if len(add) > 0 {
			return tx.Create(&add).Error
		}
		return nil
	})
}

func (r *repository) Effective(ctx context.Context, userID, scope string) ([]string, []string, error) {
	var roles []struct {
		ID             string
		Role           string
		OrganizationID *string
	}
	if err := r.db.WithContext(ctx).Raw(`SELECT ro.id, ro.role, ro.organization_id FROM user_role ur
		JOIN "role" ro ON ro.id = ur.role_id AND ro.deleted_at IS NULL AND ro.status = ?
		WHERE ur.user_id = ? AND ur.deleted_at IS NULL ORDER BY ro.role`, StatusActive, userID).
		Scan(&roles).Error; err != nil {
		return nil, nil, err
	}
	names := make([]string, 0, len(roles))
	ids := make([]string, 0, len(roles))
	root := false
	for _, ro := range roles {
		names = append(names, ro.Role)
		ids = append(ids, ro.ID)
		if ro.Role == RoleRoot && ro.OrganizationID == nil {
			root = true
		}
	}
	var codes []string
	q := r.db.WithContext(ctx).Model(&Permission{}).Where("status = ? AND scope = ?", StatusActive, scope)
	if !root {
		if len(ids) == 0 {
			return names, []string{}, nil
		}
		q = q.Where(`id IN (SELECT permission_id FROM role_permission WHERE deleted_at IS NULL AND role_id IN ?)`, ids)
	}
	if err := q.Order("code").Distinct().Pluck("code", &codes).Error; err != nil {
		return nil, nil, err
	}
	return names, codes, nil
}
