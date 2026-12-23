// Package item is the organization's catalogue: what it sells, at what price, cost and driver
// commission (the /items endpoints of the Admin Console).
//
//	item.go        entity
//	dto.go         payloads and response data
//	repository.go  storage interface + GORM implementation
//	service.go     rules (code unique, category and parent exist, variants exist; legacy child items one level deep)
//	handler.go     HTTP
//	router.go      routes
package item

import (
	"time"

	"gorm.io/gorm"
)

// Item mirrors the `item` table. Money is whole rupiah per unit.
type Item struct {
	ID             string `gorm:"column:id;primaryKey;type:varchar(36)"`
	OrganizationID string `gorm:"column:organization_id;type:varchar(36)"`
	CategoryID     string `gorm:"column:category_id;type:varchar(36)"`
	ParentID       string `gorm:"column:parent_id;type:varchar(36)"`
	Code           string `gorm:"column:code;type:varchar(100)"`
	Name           string `gorm:"column:name;type:varchar(255)"`
	Price          int64  `gorm:"column:price;type:bigint"`
	CostPrice      int64  `gorm:"column:cost_price;type:bigint"`
	Commission     int64  `gorm:"column:commission;type:bigint"`
	// PointsEarned is the points one unit earns a registered customer when it is sold; 0 = none.
	PointsEarned int  `gorm:"column:points_earned;type:integer"`
	IsActive     bool `gorm:"column:is_active;type:boolean"`
	// SortOrder is the item's position in the organization's catalogue (1 = first).
	SortOrder int            `gorm:"column:sort_order;type:integer"`
	CreatedAt *time.Time     `gorm:"column:created_at;type:timestamptz"`
	UpdatedAt *time.Time     `gorm:"column:updated_at;type:timestamptz"`
	DeletedAt gorm.DeletedAt `gorm:"column:deleted_at;type:timestamptz;index"`
}

// TableName pins the table to the singular `item`.
func (Item) TableName() string { return "item" }

// ItemVariant mirrors the `item_variant` table: the item is sold in the variant.
type ItemVariant struct {
	ID             string `gorm:"column:id;primaryKey;type:varchar(36)"`
	OrganizationID string `gorm:"column:organization_id;type:varchar(36)"`
	ItemID         string `gorm:"column:item_id;type:varchar(36)"`
	VariantID      string `gorm:"column:variant_id;type:varchar(36)"`
	// ExtraPrice is whole rupiah added to the item's price per unit sold in this variant.
	ExtraPrice int64 `gorm:"column:extra_price;type:bigint"`
	// Commission is the driver's rupiah per cup sold in this variant; nil = use the item's.
	Commission *int64         `gorm:"column:commission;type:bigint"`
	CreatedAt  *time.Time     `gorm:"column:created_at;type:timestamptz"`
	UpdatedAt  *time.Time     `gorm:"column:updated_at;type:timestamptz"`
	DeletedAt  gorm.DeletedAt `gorm:"column:deleted_at;type:timestamptz;index"`
}

// TableName pins the table to the singular `item_variant`.
func (ItemVariant) TableName() string { return "item_variant" }

// VariantRef is a variant an item is sold in (the variant master's id and name).
type VariantRef struct {
	ID       string `gorm:"column:id"`
	Name     string `gorm:"column:name"`
	IsActive bool   `gorm:"column:is_active"`
	// ExtraPrice is the surcharge this item charges for the variant.
	ExtraPrice int64 `gorm:"column:extra_price"`
	// Commission is the variant's own commission per cup; nil = the item's.
	Commission *int64 `gorm:"column:commission"`
}

// Row is an item with its category's name and its variants, for lists and details.
type Row struct {
	Item
	CategoryName string       `gorm:"column:category_name"`
	Variants     []VariantRef `gorm:"-"`
}

// ListParams is the repository-level query. Offset/limit are derived from page/page size.
type ListParams struct {
	OrganizationID string
	Search         string // name or code, case-insensitive
	CategoryID     string
	IsActive       *bool
	Offset         int
	Limit          int
}
