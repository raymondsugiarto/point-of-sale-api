// Package stocksession is a driver's working day: Start Shift records what the driver carries
// (stock_session_item.out_qty), Close Shift records what comes back (return_qty). Sales are not
// stored here — they are derived from orders (PRD 5.1).
//
//	stocksession.go  entities, statuses
//	dto.go           payloads and response data
//	repository.go    storage interface + GORM implementation
//	service.go       rules (own sessions for drivers, one open session per driver, quantities)
//	handler.go       HTTP
//	router.go        routes
package stocksession

import (
	"time"

	"gorm.io/gorm"
)

// Statuses (stock_session.status).
const (
	StatusOpen   = "OPEN"
	StatusClosed = "CLOSED"
)

// StockSession mirrors the `stock_session` table.
type StockSession struct {
	ID             string         `gorm:"column:id;primaryKey;type:varchar(36)"`
	OrganizationID string         `gorm:"column:organization_id;type:varchar(36)"`
	DriverID       string         `gorm:"column:driver_id;type:varchar(36)"`
	SessionDate    time.Time      `gorm:"column:session_date;type:date"`
	Status         string         `gorm:"column:status;type:varchar(16)"`
	OpenedAt       *time.Time     `gorm:"column:opened_at;type:timestamptz"`
	ClosedAt       *time.Time     `gorm:"column:closed_at;type:timestamptz"`
	ReportedAmount *int64         `gorm:"column:reported_amount;type:bigint"`
	Notes          string         `gorm:"column:notes;type:text"`
	CreatedBy      string         `gorm:"column:created_by;type:varchar(36)"`
	CreatedAt      *time.Time     `gorm:"column:created_at;type:timestamptz"`
	UpdatedAt      *time.Time     `gorm:"column:updated_at;type:timestamptz"`
	DeletedAt      gorm.DeletedAt `gorm:"column:deleted_at;type:timestamptz;index"`
}

// TableName pins the table to the singular `stock_session`.
func (StockSession) TableName() string { return "stock_session" }

// Item mirrors the `stock_session_item` table: what the driver carried of one item.
type Item struct {
	ID             string         `gorm:"column:id;primaryKey;type:varchar(36)"`
	OrganizationID string         `gorm:"column:organization_id;type:varchar(36)"`
	StockSessionID string         `gorm:"column:stock_session_id;type:varchar(36)"`
	ItemID         string         `gorm:"column:item_id;type:varchar(36)"`
	ItemName       string         `gorm:"column:item_name;type:varchar(255)"`
	OutQty         int            `gorm:"column:out_qty;type:integer"`
	ReturnQty      int            `gorm:"column:return_qty;type:integer"`
	SoldQty        int            `gorm:"-"` // derived from order_item, never stored
	SoldVariants   []SoldVariant  `gorm:"-"` // the same quantity split by variant sold, derived
	Price          int64          `gorm:"column:price;type:bigint"`
	CostPrice      int64          `gorm:"column:cost_price;type:bigint"`
	Commission     int64          `gorm:"column:commission;type:bigint"`
	CreatedAt      *time.Time     `gorm:"column:created_at;type:timestamptz"`
	UpdatedAt      *time.Time     `gorm:"column:updated_at;type:timestamptz"`
	DeletedAt      gorm.DeletedAt `gorm:"column:deleted_at;type:timestamptz;index"`
}

// SoldVariant is how many units of an item were sold in one variant (VariantID "" = no variant).
type SoldVariant struct {
	VariantID   string
	VariantName string
	Qty         int
}

// TableName pins the table to the singular `stock_session_item`.
func (Item) TableName() string { return "stock_session_item" }

// Row is a session with its driver's name and the carried items.
type Row struct {
	StockSession
	DriverName string `gorm:"column:driver_name"`
	Items      []Item `gorm:"-"`
	// SalesAmount is the money the session's COMPLETED orders add up to, derived, never stored.
	SalesAmount int64 `gorm:"-"`
}

// ListParams is the repository-level query. Offset/limit are derived from page/page size.
type ListParams struct {
	OrganizationID string
	DriverID       string // "" = every driver
	Status         string
	From, To       *time.Time // session_date, inclusive
	Offset, Limit  int
}

// ItemRef is the live catalogue entry a session snapshots when it starts.
type ItemRef struct {
	ID         string `gorm:"column:id"`
	Name       string `gorm:"column:name"`
	Price      int64  `gorm:"column:price"`
	CostPrice  int64  `gorm:"column:cost_price"`
	Commission int64  `gorm:"column:commission"`
	IsActive   bool   `gorm:"column:is_active"`
}
