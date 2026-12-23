package order

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/raymondsugiarto/point-of-sale-api/internal/apperror"
	"github.com/raymondsugiarto/point-of-sale-api/internal/database"
	"github.com/raymondsugiarto/point-of-sale-api/internal/pagination"
)

// Caller is who is acting: the organization they work in, their user id, and whether they may see
// and record orders of every driver (order.manage_all) or only their own.
type Caller struct {
	OrganizationID string
	UserID         string
	CanAll         bool
}

// Service holds the order rules.
type Service struct {
	repo Repository
	now  func() time.Time // injectable clock for tests
}

// NewService builds the service with a UTC clock.
func NewService(repo Repository) *Service {
	return &Service{repo: repo, now: func() time.Time { return time.Now().UTC() }}
}

func fieldError(field, msg string) error {
	return apperror.Validation([]apperror.ErrorDetail{{Field: field, Message: msg}})
}

// List returns one page of orders, newest first. A driver only sees their own.
func (s *Service) List(ctx context.Context, c Caller, in ListOrdersInput) (pagination.ListOutput[OrderOutput], error) {
	in.Normalize()
	driver := in.DriverID
	if !c.CanAll {
		driver = c.UserID
	}
	rows, total, err := s.repo.List(ctx, ListParams{
		OrganizationID: c.OrganizationID, DriverID: driver, StockSessionID: in.StockSessionID, CustomerID: in.CustomerID,
		Offset: in.Offset(), Limit: in.PageSize,
	})
	if err != nil {
		return pagination.ListOutput[OrderOutput]{}, mapRepoErr(err)
	}
	items := make([]OrderOutput, 0, len(rows))
	for _, r := range rows {
		items = append(items, toOutput(r, false))
	}
	return pagination.NewList(items, in.Input, total), nil
}

// Get returns one order with its lines. An order of another driver is reported as not found to a driver.
func (s *Service) Get(ctx context.Context, c Caller, id string) (OrderOutput, error) {
	row, err := s.repo.Get(ctx, c.OrganizationID, id)
	if err != nil {
		return OrderOutput{}, mapRepoErr(err)
	}
	if !c.CanAll && row.DriverID != c.UserID {
		return OrderOutput{}, apperror.NotFound("order not found")
	}
	return toOutput(row, true), nil
}

// session finds the stock session a new order belongs to: the one named, or the caller's own open one.
func (s *Service) session(ctx context.Context, c Caller, id string) (SessionRef, error) {
	if id == "" {
		ref, err := s.repo.OpenSessionOf(ctx, c.OrganizationID, c.UserID)
		if errors.Is(err, ErrSessionNotFound) {
			return SessionRef{}, apperror.Conflict("start a shift before recording a sale")
		}
		return ref, mapRepoErr(err)
	}
	ref, err := s.repo.Session(ctx, c.OrganizationID, id)
	if err != nil {
		return SessionRef{}, mapRepoErr(err)
	}
	if !c.CanAll && ref.DriverID != c.UserID {
		return SessionRef{}, apperror.NotFound("stock session not found")
	}
	return ref, nil
}

// lines snapshots each sold item. Unknown or inactive items, a repeated item + variant, and a
// variant that does not fit the item are rejected.
func (s *Service) lines(ctx context.Context, organizationID string, in []OrderLineInput, now time.Time) ([]Item, error) {
	var ids []string
	seenItem := make(map[string]bool, len(in))
	seen := make(map[[2]string]bool, len(in))
	for _, l := range in {
		key := [2]string{l.ItemID, l.VariantID}
		if seen[key] {
			return nil, fieldError("items", "an item and variant appears twice; combine its quantities")
		}
		seen[key] = true
		if !seenItem[l.ItemID] {
			seenItem[l.ItemID] = true
			ids = append(ids, l.ItemID)
		}
	}
	found, err := s.repo.ItemRefs(ctx, organizationID, ids)
	if err != nil {
		return nil, mapRepoErr(err)
	}
	refs := make(map[string]ItemRef, len(found))
	for _, r := range found {
		refs[r.ID] = r
	}
	offered, err := s.repo.ItemVariants(ctx, organizationID, ids)
	if err != nil {
		return nil, mapRepoErr(err)
	}
	variants := make(map[string]map[string]VariantRef) // item id → variant id → variant
	for _, v := range offered {
		if variants[v.ItemID] == nil {
			variants[v.ItemID] = map[string]VariantRef{}
		}
		variants[v.ItemID][v.ID] = v
	}
	items := make([]Item, 0, len(in))
	for _, l := range in {
		ref, ok := refs[l.ItemID]
		if !ok || !ref.IsActive {
			return nil, fieldError("items", "every item must be an active item of this organization")
		}
		var variantName string
		price, commission := ref.Price, ref.Commission
		switch options := variants[ref.ID]; {
		case len(options) > 0 && l.VariantID == "":
			return nil, fieldError("items", "choose a variant for "+ref.Name)
		case len(options) > 0:
			v, ok := options[l.VariantID]
			if !ok {
				return nil, fieldError("items", "the variant is not offered for "+ref.Name)
			}
			variantName = v.Name
			price += v.ExtraPrice
			if v.Commission != nil {
				commission = *v.Commission
			}
		case l.VariantID != "":
			return nil, fieldError("items", ref.Name+" has no variants")
		}
		items = append(items, Item{
			ID: uuid.NewString(), OrganizationID: organizationID, ItemID: ref.ID, ItemName: ref.Name,
			VariantID: l.VariantID, VariantName: variantName, Qty: l.Qty, Points: ref.PointsEarned * l.Qty, Price: price, CostPrice: ref.CostPrice, Commission: commission,
			Subtotal: price * int64(l.Qty), CreatedAt: &now, UpdatedAt: &now,
		})
	}
	return items, nil
}

// Create records a walk-in sale for an open stock session. It is COMPLETED and paid at once; stock is
// never checked (the morning session already covers what the driver carried).
func (s *Service) Create(ctx context.Context, c Caller, in CreateOrderInput) (OrderOutput, error) {
	sess, err := s.session(ctx, c, in.StockSessionID)
	if err != nil {
		return OrderOutput{}, err
	}
	if sess.Status != StatusOpen {
		return OrderOutput{}, apperror.Conflict("the stock session is already closed")
	}
	now := s.now()
	items, err := s.lines(ctx, c.OrganizationID, in.Items, now)
	if err != nil {
		return OrderOutput{}, err
	}
	o := Order{
		ID: uuid.NewString(), OrganizationID: c.OrganizationID, Source: SourceDriver, Status: StatusCompleted,
		DriverID: sess.DriverID, StockSessionID: sess.ID, OrderedAt: &now, Notes: strings.TrimSpace(in.Notes),
		CreatedBy: c.UserID, CreatedAt: &now, UpdatedAt: &now,
	}
	for _, it := range items {
		o.TotalAmount += it.Subtotal
		o.TotalCost += it.CostPrice * int64(it.Qty)
		o.TotalCommission += it.Commission * int64(it.Qty)
		o.TotalPoints += int64(it.Points)
	}
	pay := Payment{
		ID: uuid.NewString(), OrganizationID: c.OrganizationID, Method: in.PaymentMethod,
		Amount: o.TotalAmount, PaidAt: &now, CreatedAt: &now, UpdatedAt: &now,
	}
	prefix := "ORD-" + sess.SessionDate.Format("20060102") + "-"
	created, err := s.repo.Create(ctx, o, items, pay, prefix)
	if err != nil {
		return OrderOutput{}, mapRepoErr(err)
	}
	return s.Get(ctx, c, created.ID)
}

// CreateCashier records a counter sale that stands on its own: COMPLETED and paid at once, no stock
// session, so it never shows in a session's sold quantities or in payroll. The caller is recorded
// as the seller.
func (s *Service) CreateCashier(ctx context.Context, c Caller, in CreateCashierOrderInput) (OrderOutput, error) {
	now := s.now()
	items, err := s.lines(ctx, c.OrganizationID, in.Items, now)
	if err != nil {
		return OrderOutput{}, err
	}
	o := Order{
		ID: uuid.NewString(), OrganizationID: c.OrganizationID, Source: SourceCashier, Status: StatusCompleted,
		DriverID: c.UserID, OrderedAt: &now, Notes: strings.TrimSpace(in.Notes),
		CreatedBy: c.UserID, CreatedAt: &now, UpdatedAt: &now,
	}
	for _, it := range items {
		o.TotalAmount += it.Subtotal
		o.TotalCost += it.CostPrice * int64(it.Qty)
		o.TotalCommission += it.Commission * int64(it.Qty)
	}
	pay := Payment{
		ID: uuid.NewString(), OrganizationID: c.OrganizationID, Method: in.PaymentMethod,
		Amount: o.TotalAmount, PaidAt: &now, CreatedAt: &now, UpdatedAt: &now,
	}
	created, err := s.repo.Create(ctx, o, items, pay, "ORD-"+now.Format("20060102")+"-")
	if err != nil {
		return OrderOutput{}, mapRepoErr(err)
	}
	return s.Get(ctx, c, created.ID)
}

// mapRepoErr is the one place where storage errors become client-facing errors.
func mapRepoErr(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ErrNotFound):
		return apperror.NotFound("order not found")
	case errors.Is(err, ErrSessionNotFound):
		return apperror.NotFound("stock session not found")
	case errors.Is(err, ErrNotPending):
		return apperror.Conflict("this order is not waiting for pickup")
	case errors.Is(err, ErrNoOpenSession):
		return apperror.Conflict("start a shift before handing over orders")
	case errors.Is(err, ErrSessionClosed):
		return apperror.Conflict("the stock session is already closed")
	case errors.Is(err, database.ErrOrganizationNotFound):
		return apperror.NotFound("organization not found")
	default:
		return apperror.Internal(err)
	}
}
