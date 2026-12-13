// Package itemcategory groups an organization's items (Kopi, Non-kopi, Makanan, …): the
// /item-categories endpoints of the Admin Console.
//
//	itemcategory.go  entity
//	dto.go           payloads and response data
//	repository.go    storage interface + GORM implementation
//	service.go       rules (name unique per organization, a category in use cannot be deleted)
//	handler.go       HTTP
//	router.go        routes
package itemcategory

import (
	"time"

	"gorm.io/gorm"
)

// ItemCategory mirrors the `item_category` table.
type ItemCategory struct {
	ID             string         `gorm:"column:id;primaryKey;type:varchar(36)"`
	OrganizationID string         `gorm:"column:organization_id;type:varchar(36)"`
	Name           string         `gorm:"column:name;type:varchar(255)"`
	CreatedAt      *time.Time     `gorm:"column:created_at;type:timestamptz"`
	UpdatedAt      *time.Time     `gorm:"column:updated_at;type:timestamptz"`
	DeletedAt      gorm.DeletedAt `gorm:"column:deleted_at;type:timestamptz;index"`
}

// TableName pins the table to the singular `item_category`.
func (ItemCategory) TableName() string { return "item_category" }

// ListParams is the repository-level query. Offset/limit are derived from page/page size.
type ListParams struct {
	OrganizationID string
	Search         string
	Offset         int
	Limit          int
}
