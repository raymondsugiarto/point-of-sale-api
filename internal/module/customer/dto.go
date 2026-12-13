package customer

import (
	"time"

	"github.com/raymondsugiarto/point-of-sale-api/internal/module/order"
	"github.com/raymondsugiarto/point-of-sale-api/internal/pagination"
)

// Naming convention:
//   - <Action><Entity>Input  = payload the handler receives (body, query, path)
//   - <Entity>Output         = what the handler returns inside "data"

// SignUpCustomerInput is the body of POST /customer/sign-up.
type SignUpCustomerInput struct {
	FullName    string `json:"full_name"    validate:"required,max=255"`
	PhoneNumber string `json:"phone_number" validate:"required,max=32"`
}

// CustomerOutput is the signed-up customer.
type CustomerOutput struct {
	ID            string `json:"id"`
	FullName      string `json:"full_name"`
	PhoneNumber   string `json:"phone_number"` // E.164, e.g. +6281234567890
	PointsBalance int64  `json:"points_balance"`
}

// ListCustomersInput is the query of GET /customers: ?page=&page_size=&search=
type ListCustomersInput struct {
	pagination.Input
	Search string `query:"search" validate:"omitempty,max=100"`
}

// CustomerDetailOutput is a customer as the Admin Console sees them: who, their points and what
// they bought. The orders themselves are GET /orders?customer_id=.
type CustomerDetailOutput struct {
	ID            string     `json:"id"`
	FullName      string     `json:"full_name"`
	PhoneNumber   string     `json:"phone_number"`
	PointsBalance int64      `json:"points_balance"`
	OrdersCount   int        `json:"orders_count"`
	TotalSpent    int64      `json:"total_spent"`
	LastOrderAt   *time.Time `json:"last_order_at"`
	CreatedAt     *time.Time `json:"created_at"`
}

func toDetailOutput(r Row) CustomerDetailOutput {
	return CustomerDetailOutput{
		ID: r.CustomerID, FullName: r.FullName, PhoneNumber: r.PhoneNumber, PointsBalance: r.PointsBalance,
		OrdersCount: r.OrdersCount, TotalSpent: r.TotalSpent, LastOrderAt: r.LastOrderAt, CreatedAt: r.CreatedAt,
	}
}

// SignInCustomerInput is the body of POST /customer/sign-in. The phone number is the only
// credential for now (no code is sent).
type SignInCustomerInput struct {
	PhoneNumber string `json:"phone_number" validate:"required,max=32"`
}

// DriverInfoOutput is what the QR a customer scanned points to.
type DriverInfoOutput struct {
	DriverName       string `json:"driver_name"`
	OrganizationName string `json:"organization_name"`
}

// VariantOutput is a flavour an item can be ordered in.
type VariantOutput struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// ExtraPrice is the rupiah added to the item's price for this flavour.
	ExtraPrice int64 `json:"extra_price"`
}

// CatalogueItemOutput is an item a customer can order. Cost and commission are never exposed.
type CatalogueItemOutput struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	CategoryName string `json:"category_name"`
	Price        int64  `json:"price"`
	// PointsEarned is what one unit earns the customer once the order is picked up.
	PointsEarned int             `json:"points_earned"`
	Variants     []VariantOutput `json:"variants"`
}

// PlaceOrderInput is the body of POST /customer/orders. The QR token says which driver serves it;
// the order is paid at pickup.
type PlaceOrderInput struct {
	QRToken string                 `json:"qr_token" validate:"required,max=64"`
	Notes   string                 `json:"notes"    validate:"omitempty,max=500"`
	Items   []order.OrderLineInput `json:"items"    validate:"required,min=1,max=100,dive"`
}

// SignUpCustomerOutput is the "data" of a successful sign-up: the customer and their session.
type SignUpCustomerOutput struct {
	Token     string         `json:"token"`
	ExpiresAt time.Time      `json:"expires_at"`
	Customer  CustomerOutput `json:"customer"`
}
