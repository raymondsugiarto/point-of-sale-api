package order

import (
	"context"
	"strings"

	"github.com/google/uuid"

	"github.com/raymondsugiarto/point-of-sale-api/internal/pagination"
)

// CreateCustomerOrderInput is what a customer orders: lines (item + variant + qty) and a note. The
// driver comes from the QR the customer scanned; the order is paid at pickup, so there is no payment
// yet.
type CreateCustomerOrderInput struct {
	Notes string
	Items []OrderLineInput
}

// CreateForCustomer records a customer's order for a driver: source CUSTOMER, status PENDING, no
// stock session and no payment. Stock is not reserved and it is not counted as sold until it is
// picked up (PRD 5.1).
func (s *Service) CreateForCustomer(ctx context.Context, organizationID, customerID, driverID string, in CreateCustomerOrderInput) (OrderOutput, error) {
	now := s.now()
	items, err := s.lines(ctx, organizationID, in.Items, now)
	if err != nil {
		return OrderOutput{}, err
	}
	cid := customerID
	o := Order{
		ID: uuid.NewString(), OrganizationID: organizationID, Source: SourceCustomer, Status: StatusPending,
		DriverID: driverID, CustomerID: &cid, OrderedAt: &now, Notes: strings.TrimSpace(in.Notes),
		CreatedBy: customerID, CreatedAt: &now, UpdatedAt: &now,
	}
	for _, it := range items {
		o.TotalAmount += it.Subtotal
		o.TotalCost += it.CostPrice * int64(it.Qty)
		o.TotalCommission += it.Commission * int64(it.Qty)
		o.TotalPoints += int64(it.Points)
	}
	created, err := s.repo.CreatePending(ctx, o, items, "ORD-"+now.Format("20060102")+"-")
	if err != nil {
		return OrderOutput{}, mapRepoErr(err)
	}
	row, err := s.repo.Get(ctx, organizationID, created.ID)
	if err != nil {
		return OrderOutput{}, mapRepoErr(err)
	}
	return toOutput(row, true), nil
}

// ListForCustomer returns one page of the customer's own orders with their lines, newest first.
func (s *Service) ListForCustomer(ctx context.Context, organizationID, customerID string, in ListOrdersInput) (pagination.ListOutput[OrderOutput], error) {
	in.Normalize()
	rows, total, err := s.repo.List(ctx, ListParams{
		OrganizationID: organizationID, CustomerID: customerID, Offset: in.Offset(), Limit: in.PageSize,
	})
	if err != nil {
		return pagination.ListOutput[OrderOutput]{}, mapRepoErr(err)
	}
	items := make([]OrderOutput, 0, len(rows))
	for _, r := range rows {
		items = append(items, toOutput(r, true))
	}
	return pagination.NewList(items, in.Input, total), nil
}
