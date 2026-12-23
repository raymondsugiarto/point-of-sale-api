// Package order is the single source of truth for sales. A driver keys in a walk-in sale during an
// open stock session (status COMPLETED at once, paid on the spot); what a session sold is derived
// from these lines (PRD 5.1). Customer orders and points are added in later phases.
//
//	order.go       entities, sources, statuses, payment methods
//	dto.go         payloads and response data
//	repository.go  storage interface + GORM implementation
//	service.go     rules (open own session, active items, totals, snapshots)
//	handler.go     HTTP
//	router.go      routes
package order

import (
	"time"

	"gorm.io/gorm"
)

// Sources (order.source) and statuses (order.status).
const (
	SourceDriver    = "DRIVER"
	SourceCashier   = "CASHIER" // a counter sale; belongs to no stock session
	SourceCustomer  = "CUSTOMER"
	StatusCompleted = "COMPLETED"
	StatusPending   = "PENDING"
)

// Payment methods (order_payment.method).
const (
	MethodCash = "CASH"
	MethodQRIS = "QRIS"
)

// Order mirrors the `order` table.
type Order struct {
	ID              string  `gorm:"column:id;primaryKey;type:varchar(36)"`
	OrganizationID  string  `gorm:"column:organization_id;type:varchar(36)"`
	Code            string  `gorm:"column:code;type:varchar(32)"`
	Source          string  `gorm:"column:source;type:varchar(16)"`
	Status          string  `gorm:"column:status;type:varchar(16)"`
	DriverID        string  `gorm:"column:driver_id;type:varchar(36)"`
	StockSessionID  string  `gorm:"column:stock_session_id;type:varchar(36)"`
	CustomerID      *string `gorm:"column:customer_id;type:varchar(36)"`
	TotalAmount     int64   `gorm:"column:total_amount;type:bigint"`
	TotalCost       int64   `gorm:"column:total_cost;type:bigint"`
	TotalCommission int64   `gorm:"column:total_commission;type:bigint"`
	// TotalPoints is what the order's lines earn the customer; credited when it is picked up.
	TotalPoints int64          `gorm:"column:total_points;type:bigint"`
	PickedUpAt  *time.Time     `gorm:"column:picked_up_at;type:timestamptz"`
	OrderedAt   *time.Time     `gorm:"column:ordered_at;type:timestamptz"`
	Notes       string         `gorm:"column:notes;type:text"`
	CreatedBy   string         `gorm:"column:created_by;type:varchar(36)"`
	CreatedAt   *time.Time     `gorm:"column:created_at;type:timestamptz"`
	UpdatedAt   *time.Time     `gorm:"column:updated_at;type:timestamptz"`
	DeletedAt   gorm.DeletedAt `gorm:"column:deleted_at;type:timestamptz;index"`
}

// TableName pins the table to the singular `order`.
func (Order) TableName() string { return "order" }

// Item mirrors the `order_item` table: one sold line with the item's values at the time of sale.
type Item struct {
	ID             string         `gorm:"column:id;primaryKey;type:varchar(36)"`
	OrganizationID string         `gorm:"column:organization_id;type:varchar(36)"`
	OrderID        string         `gorm:"column:order_id;type:varchar(36)"`
	ItemID         string         `gorm:"column:item_id;type:varchar(36)"`
	ItemName       string         `gorm:"column:item_name;type:varchar(255)"`
	VariantID      string         `gorm:"column:variant_id;type:varchar(36)"`
	VariantName    string         `gorm:"column:variant_name;type:varchar(255)"`
	Points         int            `gorm:"column:points;type:integer"`
	Qty            int            `gorm:"column:qty;type:integer"`
	Price          int64          `gorm:"column:price;type:bigint"`
	CostPrice      int64          `gorm:"column:cost_price;type:bigint"`
	Commission     int64          `gorm:"column:commission;type:bigint"`
	Subtotal       int64          `gorm:"column:subtotal;type:bigint"`
	CreatedAt      *time.Time     `gorm:"column:created_at;type:timestamptz"`
	UpdatedAt      *time.Time     `gorm:"column:updated_at;type:timestamptz"`
	DeletedAt      gorm.DeletedAt `gorm:"column:deleted_at;type:timestamptz;index"`
}

// TableName pins the table to the singular `order_item`.
func (Item) TableName() string { return "order_item" }

// Payment mirrors the `order_payment` table.
type Payment struct {
	ID             string         `gorm:"column:id;primaryKey;type:varchar(36)"`
	OrganizationID string         `gorm:"column:organization_id;type:varchar(36)"`
	OrderID        string         `gorm:"column:order_id;type:varchar(36)"`
	Method         string         `gorm:"column:method;type:varchar(16)"`
	Amount         int64          `gorm:"column:amount;type:bigint"`
	PaidAt         *time.Time     `gorm:"column:paid_at;type:timestamptz"`
	CreatedAt      *time.Time     `gorm:"column:created_at;type:timestamptz"`
	UpdatedAt      *time.Time     `gorm:"column:updated_at;type:timestamptz"`
	DeletedAt      gorm.DeletedAt `gorm:"column:deleted_at;type:timestamptz;index"`
}

// TableName pins the table to the singular `order_payment`.
func (Payment) TableName() string { return "order_payment" }

// Row is an order with its driver's name, how it was paid and its lines.
type Row struct {
	Order
	DriverName    string `gorm:"column:driver_name"`
	CustomerName  string `gorm:"column:customer_name"`
	CustomerPhone string `gorm:"column:customer_phone"`
	PaymentMethod string `gorm:"column:payment_method"`
	Items         []Item `gorm:"-"`
}

// ListParams is the repository-level query. Offset/limit are derived from page/page size.
type ListParams struct {
	OrganizationID string
	DriverID       string // "" = every driver
	StockSessionID string // "" = every session
	CustomerID     string // "" = every customer
	Offset, Limit  int
}

// ItemRef is the live catalogue entry an order line snapshots.
type ItemRef struct {
	ID         string `gorm:"column:id"`
	Name       string `gorm:"column:name"`
	Price      int64  `gorm:"column:price"`
	CostPrice  int64  `gorm:"column:cost_price"`
	Commission int64  `gorm:"column:commission"`
	// PointsEarned is the points one unit earns a registered customer.
	PointsEarned int  `gorm:"column:points_earned"`
	IsActive     bool `gorm:"column:is_active"`
}

// VariantRef is an active variant an item is sold in.
type VariantRef struct {
	ItemID string `gorm:"column:item_id"`
	ID     string `gorm:"column:id"`
	Name   string `gorm:"column:name"`
	// ExtraPrice is the rupiah the item charges on top of its price for this variant.
	ExtraPrice int64 `gorm:"column:extra_price"`
	// Commission is the variant's own commission per cup; nil = the item's.
	Commission *int64 `gorm:"column:commission"`
}

// SessionRef is the part of a stock session an order needs to know.
type SessionRef struct {
	ID          string    `gorm:"column:id"`
	DriverID    string    `gorm:"column:driver_id"`
	SessionDate time.Time `gorm:"column:session_date"`
	Status      string    `gorm:"column:status"`
}

// StatusOpen is the stock_session.status of a running shift.
const StatusOpen = "OPEN"
