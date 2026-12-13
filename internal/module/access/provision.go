package access

import (
	"errors"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// ErrRootMissing is returned when the ROOT role has not been seeded
// (`make seed-access` not run).
var ErrRootMissing = errors.New("access: ROOT role not found (run `make seed-access`)")

func rootRoleID(tx *gorm.DB) (string, error) {
	var id string
	if err := tx.Raw(`SELECT id FROM "role" WHERE role = ? AND organization_id IS NULL AND deleted_at IS NULL LIMIT 1`,
		RoleRoot).Scan(&id).Error; err != nil {
		return "", err
	}
	if id == "" {
		return "", ErrRootMissing
	}
	return id, nil
}

// permissionIDs returns the ids of the active permissions with the given
// scope. A nil codes slice means every active permission of the scope.
func permissionIDs(tx *gorm.DB, scope string, codes []string) ([]string, error) {
	q := tx.Model(&Permission{}).Where("status = ? AND scope = ?", StatusActive, scope)
	if codes != nil {
		q = q.Where("code IN ?", codes)
	}
	var ids []string
	err := q.Pluck("id", &ids).Error
	return ids, err
}

// grant gives roleID the permissions it does not hold yet (idempotent).
func grant(tx *gorm.DB, organizationID *string, roleID string, permIDs []string, now time.Time) error {
	if len(permIDs) == 0 {
		return nil
	}
	var held []string
	if err := tx.Model(&RolePermission{}).Where("role_id = ?", roleID).Pluck("permission_id", &held).Error; err != nil {
		return err
	}
	has := make(map[string]bool, len(held))
	for _, id := range held {
		has[id] = true
	}
	rows := make([]RolePermission, 0, len(permIDs))
	for _, pid := range permIDs {
		if has[pid] {
			continue
		}
		rows = append(rows, RolePermission{
			ID: uuid.NewString(), OrganizationID: organizationID, RoleID: roleID, PermissionID: pid,
			CreatedAt: &now, UpdatedAt: &now,
		})
	}
	if len(rows) == 0 {
		return nil
	}
	return tx.Create(&rows).Error
}

// ProvisionOrganizationRoles creates the organization's built-in roles:
// ADMIN (parent ROOT, every organization permission) and DRIVER (parent
// ADMIN, DriverPermissionCodes). Call it inside the transaction that
// creates the organization. It returns the ADMIN role id.
func ProvisionOrganizationRoles(tx *gorm.DB, organizationID string, now time.Time) (string, error) {
	root, err := rootRoleID(tx)
	if err != nil {
		return "", err
	}
	org := organizationID
	admin := &Role{
		ID: uuid.NewString(), OrganizationID: &org, Name: RoleAdmin, ParentID: &root,
		Status: StatusActive, CreatedAt: &now, UpdatedAt: &now,
	}
	driver := &Role{
		ID: uuid.NewString(), OrganizationID: &org, Name: RoleDriver, ParentID: &admin.ID,
		Status: StatusActive, CreatedAt: &now, UpdatedAt: &now,
	}
	if err := tx.Create([]*Role{admin, driver}).Error; err != nil {
		return "", err
	}
	adminPerms, err := permissionIDs(tx, ScopeOrganization, nil)
	if err != nil {
		return "", err
	}
	if err := grant(tx, &org, admin.ID, adminPerms, now); err != nil {
		return "", err
	}
	driverPerms, err := permissionIDs(tx, ScopeOrganization, DriverPermissionCodes)
	if err != nil {
		return "", err
	}
	if err := grant(tx, &org, driver.ID, driverPerms, now); err != nil {
		return "", err
	}
	return admin.ID, nil
}

// AssignRoot gives a platform employee the ROOT role (idempotent).
func AssignRoot(tx *gorm.DB, userID string, now time.Time) error {
	root, err := rootRoleID(tx)
	if err != nil {
		return err
	}
	var n int64
	if err := tx.Model(&UserRole{}).Where("user_id = ? AND role_id = ?", userID, root).Count(&n).Error; err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	return tx.Create(&UserRole{
		ID: uuid.NewString(), UserID: userID, RoleID: root, CreatedAt: &now, UpdatedAt: &now,
	}).Error
}

// ErrRoleMissing is returned when the organization has no active role with
// the requested name.
var ErrRoleMissing = errors.New("access: organization role not found")

// AssignOrganizationRole gives userID the organization's built-in role
// named roleName (idempotent).
func AssignOrganizationRole(tx *gorm.DB, organizationID, userID, roleName string, now time.Time) error {
	var roleID string
	if err := tx.Raw(`SELECT id FROM "role"
		WHERE organization_id = ? AND role = ? AND status = ? AND deleted_at IS NULL LIMIT 1`,
		organizationID, roleName, StatusActive).Scan(&roleID).Error; err != nil {
		return err
	}
	if roleID == "" {
		return ErrRoleMissing
	}
	var n int64
	if err := tx.Model(&UserRole{}).Where("user_id = ? AND role_id = ?", userID, roleID).Count(&n).Error; err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	org := organizationID
	return tx.Create(&UserRole{
		ID: uuid.NewString(), OrganizationID: &org, UserID: userID, RoleID: roleID,
		CreatedAt: &now, UpdatedAt: &now,
	}).Error
}
