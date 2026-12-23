package order

import (
	"time"

	"github.com/raymondsugiarto/point-of-sale-api/internal/pagination"
)

// OrderLineInput is one sold line.
type OrderLineInput struct {
	ItemID string `json:"item_id" validate:"required,uuid"`
	// VariantID is required when the item has active variants and must be one of them; it must be
	// empty for an item without variants.
	VariantID string `json:"variant_id" validate:"omitempty,uuid"`
	Qty       int    `json:"qty"        validate:"gte=1,lte=10000"`
}

// CreateOrderInput is the body of POST /orders: a walk-in sale. A driver's sale goes to their own
// open stock session; stock_session_id is only needed by a user with order.manage_all.
type CreateOrderInput struct {
	StockSessionID string           `json:"stock_session_id" validate:"omitempty,uuid"`
	PaymentMethod  string           `json:"payment_method"   validate:"required,oneof=CASH QRIS"`
	Notes          string           `json:"notes"            validate:"omitempty,max=500"`
	Items          []OrderLineInput `json:"items"            validate:"required,min=1,max=100,dive"`
}

// CreateCashierOrderInput is the body of POST /orders/cashier: a counter sale that stands on its own
// (no stock session, not counted in any session's sold quantities or payroll).
type CreateCashierOrderInput struct {
	PaymentMethod string           `json:"payment_method" validate:"required,oneof=CASH QRIS"`
	Notes         string           `json:"notes"          validate:"omitempty,max=500"`
	Items         []OrderLineInput `json:"items"          validate:"required,min=1,max=100,dive"`
}

// PickupOrderInput is the body of POST /orders/:id/pickup: how the customer paid at pickup.
type PickupOrderInput struct {
	PaymentMethod string `json:"payment_method" validate:"required,oneof=CASH QRIS"`
}

// ListOrdersInput is the query of GET /orders:
// ?page=&page_size=&stock_session_id=&driver_id=&customer_id=
type ListOrdersInput struct {
	pagination.Input
	StockSessionID string `query:"stock_session_id" validate:"omitempty,uuid"`
	DriverID       string `query:"driver_id"        validate:"omitempty,uuid"`
	CustomerID     string `query:"customer_id"      validate:"omitempty,uuid"`
}

// OrderItemOutput is one sold line.
type OrderItemOutput struct {
	ItemID      string `json:"item_id"`
	ItemName    string `json:"item_name"`
	VariantID   string `json:"variant_id"`
	VariantName string `json:"variant_name"`
	Points      int    `json:"points"`
	Qty         int    `json:"qty"`
	Price       int64  `json:"price"`
	Subtotal    int64  `json:"subtotal"`
}

// OrderOutput is an order as returned in "data". Items are only filled on the detail and create
// responses; totals are always there.
type OrderOutput struct {
	ID             string  `json:"id"`
	Code           string  `json:"code"`
	Source         string  `json:"source"`
	Status         string  `json:"status"`
	DriverID       string  `json:"driver_id"`
	DriverName     string  `json:"driver_name"`
	StockSessionID string  `json:"stock_session_id"`
	CustomerID     *string `json:"customer_id"`
	CustomerName   string  `json:"customer_name"`
	CustomerPhone  string  `json:"customer_phone"`
	PaymentMethod  string  `json:"payment_method"`
	TotalAmount    int64   `json:"total_amount"`
	// TotalPoints is what the order earns the customer, credited at pickup.
	TotalPoints int64             `json:"total_points"`
	PickedUpAt  *time.Time        `json:"picked_up_at"`
	TotalQty    int               `json:"total_qty"`
	OrderedAt   *time.Time        `json:"ordered_at"`
	Notes       string            `json:"notes"`
	Items       []OrderItemOutput `json:"items"`
}

func toOutput(r Row, withItems bool) OrderOutput {
	out := OrderOutput{
		ID: r.ID, Code: r.Code, Source: r.Source, Status: r.Status, DriverID: r.DriverID,
		DriverName: r.DriverName, StockSessionID: r.StockSessionID, CustomerID: r.CustomerID,
		CustomerName: r.CustomerName, CustomerPhone: r.CustomerPhone,
		PaymentMethod: r.PaymentMethod, TotalAmount: r.TotalAmount, TotalPoints: r.TotalPoints, PickedUpAt: r.PickedUpAt, OrderedAt: r.OrderedAt, Notes: r.Notes,
		Items: []OrderItemOutput{},
	}
	for _, it := range r.Items {
		out.TotalQty += it.Qty
		if withItems {
			out.Items = append(out.Items, OrderItemOutput{
				ItemID: it.ItemID, ItemName: it.ItemName, VariantID: it.VariantID, VariantName: it.VariantName, Points: it.Points,
				Qty: it.Qty, Price: it.Price, Subtotal: it.Subtotal,
			})
		}
	}
	return out
}
