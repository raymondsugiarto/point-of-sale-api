package reward

import (
	"time"

	"github.com/raymondsugiarto/point-of-sale-api/internal/pagination"
)

// CreateRewardInput is the body of POST /rewards. The reward is an optional free item
// (item_id + item_qty) that costs points_cost points; stock omitted = unlimited.
type CreateRewardInput struct {
	Name        string `json:"name"        validate:"required,max=255"`
	Description string `json:"description" validate:"omitempty,max=500"`
	ItemID      string `json:"item_id"     validate:"omitempty,uuid"`
	ItemQty     int    `json:"item_qty"    validate:"gte=0,lte=1000"`
	PointsCost  int64  `json:"points_cost" validate:"gte=1,lte=100000000"`
	Stock       *int   `json:"stock"       validate:"omitempty,gte=0,lte=1000000"`
	IsActive    *bool  `json:"is_active"`
}

// UpdateRewardInput is the body of PATCH /rewards/:id (pointer = "not sent"). An empty item_id
// removes the item; stock -1 makes the reward unlimited again.
type UpdateRewardInput struct {
	Name        *string `json:"name"        validate:"omitempty,max=255"`
	Description *string `json:"description" validate:"omitempty,max=500"`
	ItemID      *string `json:"item_id"     validate:"omitempty,uuid"`
	ItemQty     *int    `json:"item_qty"    validate:"omitempty,gte=0,lte=1000"`
	PointsCost  *int64  `json:"points_cost" validate:"omitempty,gte=1,lte=100000000"`
	Stock       *int    `json:"stock"       validate:"omitempty,gte=-1,lte=1000000"`
	IsActive    *bool   `json:"is_active"`
}

// ListRewardsInput is the query of GET /rewards: ?page=&page_size=&search=&is_active=
type ListRewardsInput struct {
	pagination.Input
	Search   string `query:"search"    validate:"omitempty,max=100"`
	IsActive *bool  `query:"is_active"`
}

// ListRedemptionsInput is the query of GET /redemptions: ?page=&page_size=
type ListRedemptionsInput struct {
	pagination.Input
}

// RewardOutput is a reward as the Admin Console sees it.
type RewardOutput struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	ItemID      string `json:"item_id"`
	ItemName    string `json:"item_name"`
	ItemQty     int    `json:"item_qty"`
	PointsCost  int64  `json:"points_cost"`
	// Stock is the units left; null = unlimited.
	Stock     *int       `json:"stock"`
	IsActive  bool       `json:"is_active"`
	CreatedAt *time.Time `json:"created_at"`
	UpdatedAt *time.Time `json:"updated_at"`
}

// CustomerRewardOutput is a reward as a customer sees it: what it is, what it costs and whether it
// can still be redeemed. The stock count itself is not shown.
type CustomerRewardOutput struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	ItemName    string `json:"item_name"`
	ItemQty     int    `json:"item_qty"`
	PointsCost  int64  `json:"points_cost"`
}

// RedemptionOutput is one redemption. BalanceAfter is only filled in the response of a redeem call.
type RedemptionOutput struct {
	ID            string     `json:"id"`
	Code          string     `json:"code"`
	RewardID      string     `json:"reward_id"`
	RewardName    string     `json:"reward_name"`
	ItemName      string     `json:"item_name"`
	ItemQty       int        `json:"item_qty"`
	PointsSpent   int64      `json:"points_spent"`
	Status        string     `json:"status"`
	RedeemedAt    *time.Time `json:"redeemed_at"`
	CustomerID    string     `json:"customer_id"`
	CustomerName  string     `json:"customer_name"`
	CustomerPhone string     `json:"customer_phone"`
	BalanceAfter  *int64     `json:"balance_after"`
}

func toRewardOutput(r Row) RewardOutput {
	return RewardOutput{
		ID: r.ID, Name: r.Name, Description: r.Description, ItemID: r.ItemID, ItemName: r.ItemName,
		ItemQty: r.ItemQty, PointsCost: r.PointsCost, Stock: r.Stock, IsActive: r.IsActive,
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
}

func toCustomerOutput(r Row) CustomerRewardOutput {
	return CustomerRewardOutput{
		ID: r.ID, Name: r.Name, Description: r.Description, ItemName: r.ItemName,
		ItemQty: r.ItemQty, PointsCost: r.PointsCost,
	}
}

func toRedemptionOutput(r RedemptionRow) RedemptionOutput {
	out := RedemptionOutput{
		ID: r.ID, Code: r.Code, RewardID: r.RewardID, RewardName: r.RewardName, ItemName: r.ItemName,
		ItemQty: r.ItemQty, PointsSpent: r.PointsSpent, Status: r.Status, RedeemedAt: r.RedeemedAt,
		CustomerID: r.CustomerID, CustomerName: r.CustomerName, CustomerPhone: r.CustomerPhone,
		BalanceAfter: r.BalanceAfter,
	}
	return out
}
