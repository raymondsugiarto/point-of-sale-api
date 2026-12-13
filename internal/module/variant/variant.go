// Package variant is the organization's master list of flavours (strawberry, caramel, …) an item
// can be sold in: the /variants endpoints of the Admin Console. Which items offer which variants is
// the item module's business (item_variant).
//
//	variant.go     entity
//	dto.go         payloads and response data
//	repository.go  storage interface + GORM implementation
//	service.go     rules (name unique per organization, a variant in use cannot be deleted)
//	handler.go     HTTP
//	router.go      routes
package variant

import (
	"time"

	"gorm.io/gorm"
)

// Variant mirrors the `variant` table.
type Variant struct {
	ID             string         `gorm:"column:id;primaryKey;type:varchar(36)"`
	OrganizationID string         `gorm:"column:organization_id;type:varchar(36)"`
	Name           string         `gorm:"column:name;type:varchar(255)"`
	IsActive       bool           `gorm:"column:is_active;type:boolean"`
	CreatedAt      *time.Time     `gorm:"column:created_at;type:timestamptz"`
	UpdatedAt      *time.Time     `gorm:"column:updated_at;type:timestamptz"`
	DeletedAt      gorm.DeletedAt `gorm:"column:deleted_at;type:timestamptz;index"`
}

// TableName pins the table to the singular `variant`.
func (Variant) TableName() string { return "variant" }

// ListParams is the repository-level query. Offset/limit are derived from page/page size.
type ListParams struct {
	OrganizationID string
	Search         string
	IsActive       *bool
	Offset         int
	Limit          int
}
