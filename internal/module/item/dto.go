package item

import (
	"time"

	"github.com/raymondsugiarto/point-of-sale-api/internal/pagination"
)

// CreateItemInput is the body of POST /items. Money is whole rupiah per unit.
type CreateItemInput struct {
	CategoryID string `json:"category_id" validate:"omitempty,uuid"`
	ParentID   string `json:"parent_id"   validate:"omitempty,uuid"`
	Code       string `json:"code"        validate:"omitempty,max=100"`
	Name       string `json:"name"        validate:"required,max=255"`
	Price      int64  `json:"price"       validate:"gte=0"`
	CostPrice  int64  `json:"cost_price"  validate:"gte=0"`
	Commission int64  `json:"commission"  validate:"gte=0"`
	// PointsEarned is the points one unit earns a registered customer; 0 or omitted = none.
	PointsEarned int   `json:"points_earned" validate:"gte=0,lte=1000000"`
	IsActive     *bool `json:"is_active"`
	// Variants are the flavours the item is sold in (master: /variants), each with its surcharge.
	// Stock is carried per item.
	Variants []ItemVariantInput `json:"variants" validate:"omitempty,max=50,dive"`
}

// ItemVariantInput picks one variant for an item and the rupiah it adds to the item's price.
type ItemVariantInput struct {
	VariantID  string `json:"variant_id"  validate:"required,uuid"`
	ExtraPrice int64  `json:"extra_price" validate:"gte=0"`
	// Commission is the driver's rupiah per cup for this variant; null or omitted = the item's commission.
	Commission *int64 `json:"commission" validate:"omitempty,gte=0"`
}

// UpdateItemInput uses pointers so "field omitted" and "field set to empty" are distinguishable
// (PATCH semantics). An empty category_id or parent_id clears it.
type UpdateItemInput struct {
	CategoryID   *string `json:"category_id" validate:"omitempty,uuid"`
	ParentID     *string `json:"parent_id"   validate:"omitempty,uuid"`
	Code         *string `json:"code"        validate:"omitempty,max=100"`
	Name         *string `json:"name"        validate:"omitempty,max=255"`
	Price        *int64  `json:"price"       validate:"omitempty,gte=0"`
	CostPrice    *int64  `json:"cost_price"  validate:"omitempty,gte=0"`
	Commission   *int64  `json:"commission"  validate:"omitempty,gte=0"`
	PointsEarned *int    `json:"points_earned" validate:"omitempty,gte=0,lte=1000000"`
	IsActive     *bool   `json:"is_active"`
	// Variants replaces the item's variants when sent ([] removes them all).
	Variants *[]ItemVariantInput `json:"variants" validate:"omitempty,max=50,dive"`
}

// ListItemsInput is the query of GET /items: ?page=&page_size=&search=&category_id=&is_active=
type ListItemsInput struct {
	pagination.Input
	Search     string `query:"search"      validate:"omitempty,max=100"`
	CategoryID string `query:"category_id" validate:"omitempty,uuid"`
	IsActive   *bool  `query:"is_active"`
}

// ReorderItemsInput is the body of PUT /items/order: item ids in the wanted order.
type ReorderItemsInput struct {
	ItemIDs []string `json:"item_ids" validate:"required,min=1,max=1000,dive,uuid"`
}

// ReorderItemsOutput is the full order after the change, every item of the organization.
type ReorderItemsOutput struct {
	ItemIDs []string `json:"item_ids"`
}

// ItemVariantOutput is a variant an item is sold in.
type ItemVariantOutput struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	IsActive bool   `json:"is_active"`
	// ExtraPrice is the rupiah added to the item's price per unit sold in this variant.
	ExtraPrice int64 `json:"extra_price"`
	// Commission is the variant's own commission per cup; null = the item's commission applies.
	Commission *int64 `json:"commission"`
}

// ItemOutput is an item as returned in "data".
type ItemOutput struct {
	ID           string `json:"id"`
	CategoryID   string `json:"category_id"`
	CategoryName string `json:"category_name"`
	ParentID     string `json:"parent_id"`
	Code         string `json:"code"`
	Name         string `json:"name"`
	Price        int64  `json:"price"`
	CostPrice    int64  `json:"cost_price"`
	Commission   int64  `json:"commission"`
	PointsEarned int    `json:"points_earned"`
	IsActive     bool   `json:"is_active"`
	// SortOrder is the position in the organization's manual order (1 = first).
	SortOrder int `json:"sort_order"`
	// Variants are the flavours the item is sold in; empty when it has none.
	Variants  []ItemVariantOutput `json:"variants"`
	CreatedAt *time.Time          `json:"created_at"`
	UpdatedAt *time.Time          `json:"updated_at"`
}

func toItemOutput(r Row) ItemOutput {
	variants := make([]ItemVariantOutput, 0, len(r.Variants))
	for _, v := range r.Variants {
		variants = append(variants, ItemVariantOutput(v))
	}
	return ItemOutput{Variants: variants,
		ID: r.ID, CategoryID: r.CategoryID, CategoryName: r.CategoryName, ParentID: r.ParentID,
		Code: r.Code, Name: r.Name, Price: r.Price, CostPrice: r.CostPrice, Commission: r.Commission, PointsEarned: r.PointsEarned,
		IsActive: r.IsActive, SortOrder: r.SortOrder, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
}

func toItemOutputs(rows []Row) []ItemOutput {
	out := make([]ItemOutput, 0, len(rows))
	for _, r := range rows {
		out = append(out, toItemOutput(r))
	}
	return out
}
