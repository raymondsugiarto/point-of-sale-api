// Package reward is the master list of rewards customers buy with points, and the redemptions
// they make: the /rewards and /redemptions endpoints of the Admin Console, plus the calls the
// customer area makes to list rewards and redeem one.
//
//	reward.go      entities (reward, reward_redemption, point_mutation)
//	dto.go         payloads and response data
//	repository.go  storage interface + GORM implementation of the master
//	redeem.go      the redemption transaction and the redemption lists
//	service.go     rules (name unique, item exists, enough points, stock left)
//	handler.go     HTTP
//	router.go      routes
package reward

import (
	"time"

	"gorm.io/gorm"
)

// Redemption statuses (reward_redemption.status) and point mutation types (point_mutation.type).
const (
	StatusRedeemed = "REDEEMED"
	TypeRedeem     = "REDEEM"
)

// NoStockLimit is stock = -1 in an update: the reward is unlimited again.
const NoStockLimit = -1

// Reward mirrors the `reward` table. Stock nil = unlimited.
type Reward struct {
	ID             string         `gorm:"column:id;primaryKey;type:varchar(36)"`
	OrganizationID string         `gorm:"column:organization_id;type:varchar(36)"`
	Name           string         `gorm:"column:name;type:varchar(255)"`
	Description    string         `gorm:"column:description;type:varchar(500)"`
	ItemID         string         `gorm:"column:item_id;type:varchar(36)"`
	ItemQty        int            `gorm:"column:item_qty;type:integer"`
	PointsCost     int64          `gorm:"column:points_cost;type:bigint"`
	Stock          *int           `gorm:"column:stock;type:integer"`
	IsActive       bool           `gorm:"column:is_active;type:boolean"`
	CreatedAt      *time.Time     `gorm:"column:created_at;type:timestamptz"`
	UpdatedAt      *time.Time     `gorm:"column:updated_at;type:timestamptz"`
	DeletedAt      gorm.DeletedAt `gorm:"column:deleted_at;type:timestamptz;index"`
}

// TableName pins the table to the singular `reward`.
func (Reward) TableName() string { return "reward" }

// Row is a reward with the name of its item.
type Row struct {
	Reward
	ItemName string `gorm:"column:item_name"`
}

// Redemption mirrors the `reward_redemption` table.
type Redemption struct {
	ID             string         `gorm:"column:id;primaryKey;type:varchar(36)"`
	OrganizationID string         `gorm:"column:organization_id;type:varchar(36)"`
	Code           string         `gorm:"column:code;type:varchar(32)"`
	CustomerID     string         `gorm:"column:customer_id;type:varchar(36)"`
	RewardID       string         `gorm:"column:reward_id;type:varchar(36)"`
	RewardName     string         `gorm:"column:reward_name;type:varchar(255)"`
	ItemID         string         `gorm:"column:item_id;type:varchar(36)"`
	ItemName       string         `gorm:"column:item_name;type:varchar(255)"`
	ItemQty        int            `gorm:"column:item_qty;type:integer"`
	PointsSpent    int64          `gorm:"column:points_spent;type:bigint"`
	Status         string         `gorm:"column:status;type:varchar(16)"`
	RedeemedAt     *time.Time     `gorm:"column:redeemed_at;type:timestamptz"`
	CreatedAt      *time.Time     `gorm:"column:created_at;type:timestamptz"`
	UpdatedAt      *time.Time     `gorm:"column:updated_at;type:timestamptz"`
	DeletedAt      gorm.DeletedAt `gorm:"column:deleted_at;type:timestamptz;index"`
}

// TableName pins the table to the singular `reward_redemption`.
func (Redemption) TableName() string { return "reward_redemption" }

// RedemptionRow is a redemption with the customer's name and phone, for the Admin Console.
type RedemptionRow struct {
	Redemption
	CustomerName  string `gorm:"column:customer_name"`
	CustomerPhone string `gorm:"column:customer_phone"`
	// BalanceAfter is only set by Redeem: the customer's points once the redemption applied.
	BalanceAfter *int64 `gorm:"-"`
}

// PointMutation mirrors the `point_mutation` table.
type PointMutation struct {
	ID             string         `gorm:"column:id;primaryKey;type:varchar(36)"`
	OrganizationID string         `gorm:"column:organization_id;type:varchar(36)"`
	CustomerID     string         `gorm:"column:customer_id;type:varchar(36)"`
	Type           string         `gorm:"column:type;type:varchar(16)"`
	Points         int64          `gorm:"column:points;type:bigint"`
	BalanceAfter   int64          `gorm:"column:balance_after;type:bigint"`
	RefType        string         `gorm:"column:ref_type;type:varchar(32)"`
	RefID          string         `gorm:"column:ref_id;type:varchar(36)"`
	Note           string         `gorm:"column:note;type:varchar(255)"`
	CreatedAt      *time.Time     `gorm:"column:created_at;type:timestamptz"`
	UpdatedAt      *time.Time     `gorm:"column:updated_at;type:timestamptz"`
	DeletedAt      gorm.DeletedAt `gorm:"column:deleted_at;type:timestamptz;index"`
}

// TableName pins the table to the singular `point_mutation`.
func (PointMutation) TableName() string { return "point_mutation" }

// ListParams is the repository-level query of rewards. Offset/limit come from page/page size.
type ListParams struct {
	OrganizationID string
	Search         string
	IsActive       *bool
	// Redeemable keeps only active rewards that are not out of stock (the customer's view).
	Redeemable bool
	Offset     int
	Limit      int
}

// RedemptionParams is the repository-level query of redemptions.
type RedemptionParams struct {
	OrganizationID string
	CustomerID     string // "" = every customer
	Offset, Limit  int
}
