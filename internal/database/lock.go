package database

import (
	"errors"
	"fmt"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ErrOrganizationNotFound is returned by LockOrganization when the organization is missing or deleted.
var ErrOrganizationNotFound = errors.New("organization not found")

// LockOrganization locks the organization's row (SELECT … FOR UPDATE) inside tx. It proves the
// organization exists and serializes every write of that organization that takes the lock, which is
// how uniqueness is enforced without UNIQUE constraints (database-standards §3, §5).
func LockOrganization(tx *gorm.DB, organizationID string) error {
	var org struct{ ID string }
	err := tx.Table("organization").Select("id").Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ? AND deleted_at IS NULL", organizationID).Take(&org).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrOrganizationNotFound
	}
	if err != nil {
		return fmt.Errorf("lock organization: %w", err)
	}
	return nil
}
