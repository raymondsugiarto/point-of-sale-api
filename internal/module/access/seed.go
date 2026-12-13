package access

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// SeedAccess brings the access tables in line with the catalogue in this
// package. It is idempotent and only ever adds:
//
//   - every catalogue permission that is missing;
//   - the ROOT role (organization_id NULL), holding every platform and
//     organization permission;
//   - for every organization, the permissions its ADMIN role and its
//     DRIVER role should hold but do not yet (so a code added to the
//     catalogue later reaches existing organizations).
//
// It never removes or deactivates anything. Run it through `make
// seed-access`; it is data, not schema, so it is not a migration
// (docs/database-standards.md §2.3).
func SeedAccess(tx *gorm.DB, now time.Time) error {
	for _, p := range Catalogue() {
		var n int64
		if err := tx.Model(&Permission{}).
			Where("code = ? AND scope = ?", p.Code, p.Scope).Count(&n).Error; err != nil {
			return err
		}
		if n > 0 {
			continue
		}
		module, action := SplitCode(p.Code)
		if err := tx.Create(&Permission{
			ID: uuid.NewString(), Code: p.Code, Module: module, Action: action, Scope: p.Scope,
			Status: StatusActive, CreatedAt: &now, UpdatedAt: &now,
		}).Error; err != nil {
			return err
		}
	}

	var rootID string
	if err := tx.Raw(`SELECT id FROM "role" WHERE role = ? AND organization_id IS NULL AND deleted_at IS NULL LIMIT 1`,
		RoleRoot).Scan(&rootID).Error; err != nil {
		return err
	}
	if rootID == "" {
		rootID = uuid.NewString()
		if err := tx.Create(&Role{
			ID: rootID, Name: RoleRoot, Status: StatusActive, CreatedAt: &now, UpdatedAt: &now,
		}).Error; err != nil {
			return err
		}
	}
	var all []string
	if err := tx.Model(&Permission{}).Where("status = ?", StatusActive).Pluck("id", &all).Error; err != nil {
		return err
	}
	if err := grant(tx, nil, rootID, all, now); err != nil {
		return err
	}

	orgPerms, err := permissionIDs(tx, ScopeOrganization, nil)
	if err != nil {
		return err
	}
	driverPerms, err := permissionIDs(tx, ScopeOrganization, DriverPermissionCodes)
	if err != nil {
		return err
	}
	var roles []Role
	if err := tx.Where("organization_id IS NOT NULL AND role IN ?", []string{RoleAdmin, RoleDriver}).
		Find(&roles).Error; err != nil {
		return err
	}
	for i := range roles {
		perms := orgPerms
		if roles[i].Name == RoleDriver {
			perms = driverPerms
		}
		if err := grant(tx, roles[i].OrganizationID, roles[i].ID, perms, now); err != nil {
			return err
		}
	}
	return nil
}
