package stocksession

import (
	"time"

	"github.com/raymondsugiarto/point-of-sale-api/internal/pagination"
)

// CarriedItemInput is one line of what the driver carries.
type CarriedItemInput struct {
	ItemID string `json:"item_id" validate:"required,uuid"`
	OutQty int    `json:"out_qty" validate:"gte=1,lte=100000"`
}

// CreateStockSessionInput is the body of POST /stock-sessions (Start Shift). A driver always starts
// their own session; only a user with stock_session.manage_all may name another driver.
type CreateStockSessionInput struct {
	DriverID    string             `json:"driver_id"    validate:"omitempty,uuid"`
	SessionDate string             `json:"session_date" validate:"omitempty,datetime=2006-01-02"`
	Notes       string             `json:"notes"        validate:"omitempty,max=1000"`
	Items       []CarriedItemInput `json:"items"        validate:"required,min=1,max=200,dive"`
}

// UpdateStockSessionInput is the body of PATCH /stock-sessions/:id: while the session is open,
// change the notes and/or replace the carried quantities (an item with out_qty 0 is dropped).
type UpdateStockSessionInput struct {
	Notes *string            `json:"notes" validate:"omitempty,max=1000"`
	Items []CarriedItemInput `json:"items" validate:"omitempty,max=200,dive"`
}

// ReturnedItemInput is one line of what the driver brings back.
type ReturnedItemInput struct {
	ItemID    string `json:"item_id"    validate:"required,uuid"`
	ReturnQty int    `json:"return_qty" validate:"gte=0,lte=100000"`
}

// CloseStockSessionInput is the body of POST /stock-sessions/:id/close (Close Shift). Items not
// listed come back as 0. return_qty cannot exceed what was carried.
type CloseStockSessionInput struct {
	Notes *string `json:"notes" validate:"omitempty,max=1000"`
	// ReportedAmount is the sales money the driver holds (whole rupiah), compared with the orders.
	ReportedAmount *int64              `json:"reported_amount" validate:"omitempty,gte=0,lte=100000000000"`
	Items          []ReturnedItemInput `json:"items" validate:"omitempty,max=200,dive"`
}

// ListStockSessionsInput is the query of GET /stock-sessions:
// ?page=&page_size=&status=&driver_id=&date_from=&date_to=
type ListStockSessionsInput struct {
	pagination.Input
	Status   string `query:"status"    validate:"omitempty,oneof=OPEN CLOSED"`
	DriverID string `query:"driver_id" validate:"omitempty,uuid"`
	DateFrom string `query:"date_from" validate:"omitempty,datetime=2006-01-02"`
	DateTo   string `query:"date_to"   validate:"omitempty,datetime=2006-01-02"`
}

// SoldVariantOutput is the part of an item's sold quantity that went out in one variant.
type SoldVariantOutput struct {
	VariantID   string `json:"variant_id"`
	VariantName string `json:"variant_name"`
	Qty         int    `json:"qty"`
}

// StockSessionItemOutput is one carried item.
type StockSessionItemOutput struct {
	ItemID    string `json:"item_id"`
	ItemName  string `json:"item_name"`
	OutQty    int    `json:"out_qty"`
	ReturnQty int    `json:"return_qty"`
	// SoldQty is derived from the session's orders. VarianceQty = carried - sold - returned; it is
	// only meaningful once the session is closed (before that, returned is still 0).
	SoldQty     int   `json:"sold_qty"`
	VarianceQty int   `json:"variance_qty"`
	Price       int64 `json:"price"`
	CostPrice   int64 `json:"cost_price"`
	Commission  int64 `json:"commission"`
	// SoldVariants splits SoldQty by variant (a line without variant has variant_id "").
	SoldVariants []SoldVariantOutput `json:"sold_variants"`
}

// StockSessionOutput is a session as returned in "data". Items are only filled on the detail,
// create, update and close responses; totals are always there.
type StockSessionOutput struct {
	ID             string     `json:"id"`
	DriverID       string     `json:"driver_id"`
	DriverName     string     `json:"driver_name"`
	SessionDate    string     `json:"session_date"` // YYYY-MM-DD
	Status         string     `json:"status"`
	OpenedAt       *time.Time `json:"opened_at"`
	ClosedAt       *time.Time `json:"closed_at"`
	Notes          string     `json:"notes"`
	TotalOutQty    int        `json:"total_out_qty"`
	TotalReturnQty int        `json:"total_return_qty"`
	TotalSoldQty   int        `json:"total_sold_qty"`
	TotalVariance  int        `json:"total_variance_qty"`
	// TotalSalesAmount is what the session's orders add up to (whole rupiah).
	TotalSalesAmount int64 `json:"total_sales_amount"`
	// ReportedAmount is what the driver reported at closing; AmountVariance = reported - sales
	// (negative = short). Both are null until the session is closed with an amount.
	ReportedAmount *int64                   `json:"reported_amount"`
	AmountVariance *int64                   `json:"amount_variance"`
	Items          []StockSessionItemOutput `json:"items"`
}

func toOutput(r Row, withItems bool) StockSessionOutput {
	out := StockSessionOutput{
		ID: r.ID, DriverID: r.DriverID, DriverName: r.DriverName, SessionDate: r.SessionDate.Format("2006-01-02"),
		Status: r.Status, OpenedAt: r.OpenedAt, ClosedAt: r.ClosedAt, Notes: r.Notes,
		Items: []StockSessionItemOutput{}, TotalSalesAmount: r.SalesAmount, ReportedAmount: r.ReportedAmount,
	}
	if r.ReportedAmount != nil {
		v := *r.ReportedAmount - r.SalesAmount
		out.AmountVariance = &v
	}
	for _, it := range r.Items {
		out.TotalOutQty += it.OutQty
		out.TotalReturnQty += it.ReturnQty
		out.TotalSoldQty += it.SoldQty
		out.TotalVariance += it.OutQty - it.SoldQty - it.ReturnQty
		if withItems {
			sold := make([]SoldVariantOutput, 0, len(it.SoldVariants))
			for _, v := range it.SoldVariants {
				sold = append(sold, SoldVariantOutput{VariantID: v.VariantID, VariantName: v.VariantName, Qty: v.Qty})
			}
			out.Items = append(out.Items, StockSessionItemOutput{SoldVariants: sold,
				ItemID: it.ItemID, ItemName: it.ItemName, OutQty: it.OutQty, ReturnQty: it.ReturnQty,
				SoldQty: it.SoldQty, VarianceQty: it.OutQty - it.SoldQty - it.ReturnQty, Price: it.Price, CostPrice: it.CostPrice, Commission: it.Commission,
			})
		}
	}
	return out
}
