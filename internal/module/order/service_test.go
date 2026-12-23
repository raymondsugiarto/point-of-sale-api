package order

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/raymondsugiarto/point-of-sale-api/internal/apperror"
)

// fakeRepo is an in-memory store with the same rules as the GORM repository.
type fakeRepo struct {
	Repository
	items    map[string]ItemRef
	variants []VariantRef
	sessions map[string]SessionRef
	orders   map[string]Row
}

func newFakeRepo() *fakeRepo {
	day := time.Date(2026, 11, 3, 0, 0, 0, 0, time.UTC)
	return &fakeRepo{
		items: map[string]ItemRef{
			"latte":  {ID: "latte", Name: "Es Latte", Price: 22000, CostPrice: 9000, Commission: 1500, IsActive: true},
			"mocha":  {ID: "mocha", Name: "Mocha", Price: 25000, CostPrice: 10000, IsActive: true},
			"matcha": {ID: "matcha", Name: "Matcha", Price: 25000, CostPrice: 10000, Commission: 1000, IsActive: true},
			"old":    {ID: "old", Name: "Menu lama", IsActive: false},
		},
		sessions: map[string]SessionRef{
			"s1":     {ID: "s1", DriverID: "driver-1", SessionDate: day, Status: StatusOpen},
			"s2":     {ID: "s2", DriverID: "driver-2", SessionDate: day, Status: StatusOpen},
			"closed": {ID: "closed", DriverID: "driver-3", SessionDate: day, Status: "CLOSED"},
		},
		variants: []VariantRef{
			{ItemID: "matcha", ID: "straw", Name: "Strawberry", ExtraPrice: 3000},
			{ItemID: "matcha", ID: "caramel", Name: "Caramel"},
		},
		orders: map[string]Row{},
	}
}

func (r *fakeRepo) ItemVariants(_ context.Context, _ string, itemIDs []string) ([]VariantRef, error) {
	var out []VariantRef
	for _, v := range r.variants {
		for _, id := range itemIDs {
			if v.ItemID == id {
				out = append(out, v)
			}
		}
	}
	return out, nil
}

func (r *fakeRepo) ItemRefs(_ context.Context, _ string, ids []string) ([]ItemRef, error) {
	var out []ItemRef
	for _, id := range ids {
		if ref, ok := r.items[id]; ok {
			out = append(out, ref)
		}
	}
	return out, nil
}

func (r *fakeRepo) Session(_ context.Context, _, id string) (SessionRef, error) {
	ref, ok := r.sessions[id]
	if !ok {
		return SessionRef{}, ErrSessionNotFound
	}
	return ref, nil
}

func (r *fakeRepo) OpenSessionOf(_ context.Context, _, driverID string) (SessionRef, error) {
	for _, ref := range r.sessions {
		if ref.DriverID == driverID && ref.Status == StatusOpen {
			return ref, nil
		}
	}
	return SessionRef{}, ErrSessionNotFound
}

func (r *fakeRepo) Pickup(_ context.Context, in PickupInput) (Order, error) {
	row, ok := r.orders[in.OrderID]
	if !ok {
		return Order{}, ErrNotFound
	}
	if row.Status != StatusPending {
		return Order{}, ErrNotPending
	}
	if _, err := r.OpenSessionOf(context.Background(), "", row.DriverID); err != nil {
		return Order{}, ErrNoOpenSession
	}
	row.Status = StatusCompleted
	row.PaymentMethod = in.Method
	r.orders[in.OrderID] = row
	return row.Order, nil
}

func (r *fakeRepo) CreatePending(_ context.Context, o Order, items []Item, prefix string) (Order, error) {
	o.Code = prefix + "0001"
	r.orders[o.ID] = Row{Order: o, Items: items}
	return o, nil
}

func (r *fakeRepo) Create(_ context.Context, o Order, items []Item, p Payment, prefix string) (Order, error) {
	if o.StockSessionID != "" && r.sessions[o.StockSessionID].Status != StatusOpen {
		return Order{}, ErrSessionClosed
	}
	o.Code = prefix + "0001"
	r.orders[o.ID] = Row{Order: o, PaymentMethod: p.Method, Items: items}
	return o, nil
}

func (r *fakeRepo) Get(_ context.Context, _, id string) (Row, error) {
	row, ok := r.orders[id]
	if !ok {
		return Row{}, ErrNotFound
	}
	return row, nil
}

func codeOf(err error) apperror.Code {
	var appErr *apperror.Error
	if errors.As(err, &appErr) {
		return appErr.Code
	}
	return ""
}

func driver(id string) Caller { return Caller{OrganizationID: "org-1", UserID: id} }
func admin() Caller           { return Caller{OrganizationID: "org-1", UserID: "admin-1", CanAll: true} }

func sale(method string, pairs ...any) CreateOrderInput {
	in := CreateOrderInput{PaymentMethod: method}
	for i := 0; i < len(pairs); i += 2 {
		in.Items = append(in.Items, OrderLineInput{ItemID: pairs[i].(string), Qty: pairs[i+1].(int)})
	}
	return in
}

func TestService_CreateTotalsAndSnapshots(t *testing.T) {
	t.Parallel()
	svc := NewService(newFakeRepo())

	out, err := svc.Create(context.Background(), driver("driver-1"), sale(MethodCash, "latte", 2, "mocha", 1))
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if out.Code != "ORD-20261103-0001" || out.Source != SourceDriver || out.Status != StatusCompleted {
		t.Fatalf("unexpected order: %+v", out)
	}
	if out.TotalAmount != 69000 || out.TotalQty != 3 || out.PaymentMethod != MethodCash || out.CustomerID != nil {
		t.Fatalf("totals = %+v", out)
	}
	if out.DriverID != "driver-1" || out.StockSessionID != "s1" {
		t.Fatalf("driver/session = %s/%s", out.DriverID, out.StockSessionID)
	}
	if out.Items[0].Price != 22000 || out.Items[0].Subtotal != 44000 {
		t.Fatalf("line snapshot = %+v", out.Items[0])
	}
}

func TestService_CreateRules(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc := NewService(newFakeRepo())

	tests := []struct {
		name   string
		caller Caller
		in     CreateOrderInput
		want   apperror.Code
	}{
		{"no open shift", driver("driver-9"), sale(MethodCash, "latte", 1), apperror.CodeConflict},
		{"inactive item", driver("driver-1"), sale(MethodCash, "old", 1), apperror.CodeValidation},
		{"unknown item", driver("driver-1"), sale(MethodCash, "ghost", 1), apperror.CodeValidation},
		{"duplicate item", driver("driver-1"), sale(MethodCash, "latte", 1, "latte", 2), apperror.CodeValidation},
		{"another driver's session", driver("driver-1"), CreateOrderInput{StockSessionID: "s2", PaymentMethod: MethodQRIS, Items: sale("", "latte", 1).Items}, apperror.CodeNotFound},
		{"closed session", admin(), CreateOrderInput{StockSessionID: "closed", PaymentMethod: MethodQRIS, Items: sale("", "latte", 1).Items}, apperror.CodeConflict},
	}
	for _, tc := range tests {
		if _, err := svc.Create(ctx, tc.caller, tc.in); codeOf(err) != tc.want {
			t.Errorf("%s: got %v, want %s", tc.name, err, tc.want)
		}
	}

	// An admin may record into a named open session of any driver.
	out, err := svc.Create(ctx, admin(), CreateOrderInput{StockSessionID: "s2", PaymentMethod: MethodQRIS, Items: sale("", "mocha", 2).Items})
	if err != nil || out.DriverID != "driver-2" || out.PaymentMethod != MethodQRIS {
		t.Fatalf("admin create: %+v, %v", out, err)
	}
}

func TestService_GetIsLimitedToOwnOrders(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc := NewService(newFakeRepo())
	out, err := svc.Create(ctx, driver("driver-1"), sale(MethodCash, "latte", 1))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Get(ctx, driver("driver-2"), out.ID); codeOf(err) != apperror.CodeNotFound {
		t.Fatalf("another driver reading: %v", err)
	}
	if _, err := svc.Get(ctx, admin(), out.ID); err != nil {
		t.Fatalf("admin reading: %v", err)
	}
}

func TestService_Variants(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc := NewService(newFakeRepo())

	line := func(item, variant string, qty int) CreateOrderInput {
		return CreateOrderInput{PaymentMethod: MethodCash, Items: []OrderLineInput{{ItemID: item, VariantID: variant, Qty: qty}}}
	}
	for name, in := range map[string]CreateOrderInput{
		"variant missing":       line("matcha", "", 1),
		"variant not offered":   line("matcha", "vanilla", 1),
		"item without variants": line("latte", "straw", 1),
		"same item+variant":     {PaymentMethod: MethodCash, Items: []OrderLineInput{{ItemID: "matcha", VariantID: "straw", Qty: 1}, {ItemID: "matcha", VariantID: "straw", Qty: 1}}},
	} {
		if _, err := svc.Create(ctx, driver("driver-1"), in); codeOf(err) != apperror.CodeValidation {
			t.Errorf("%s: got %v, want a validation error", name, err)
		}
	}

	// One item can be sold in several variants on the same order; the variant name is a snapshot.
	out, err := svc.Create(ctx, driver("driver-1"), CreateOrderInput{PaymentMethod: MethodCash, Items: []OrderLineInput{
		{ItemID: "matcha", VariantID: "straw", Qty: 2}, {ItemID: "matcha", VariantID: "caramel", Qty: 1},
	}})
	if err != nil || len(out.Items) != 2 || out.TotalQty != 3 || out.TotalAmount != 81000 {
		t.Fatalf("create: %+v, %v", out, err)
	}
	names := map[string]string{}
	prices := map[string]int64{}
	for _, it := range out.Items {
		names[it.VariantID] = it.VariantName
		prices[it.VariantID] = it.Price
	}
	if prices["straw"] != 28000 || prices["caramel"] != 25000 {
		t.Fatalf("unit price must include the variant's extra price: %v", prices)
	}
	if names["straw"] != "Strawberry" || names["caramel"] != "Caramel" {
		t.Fatalf("variant snapshots = %v", names)
	}
}

func TestService_CreateForCustomer(t *testing.T) {
	t.Parallel()
	svc := NewService(newFakeRepo())
	out, err := svc.CreateForCustomer(context.Background(), "org-1", "cust-1", "driver-1", CreateCustomerOrderInput{
		Notes: " tanpa gula ",
		Items: []OrderLineInput{{ItemID: "latte", Qty: 2}, {ItemID: "matcha", VariantID: "straw", Qty: 1}},
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if out.Source != SourceCustomer || out.Status != StatusPending || out.DriverID != "driver-1" ||
		out.CustomerID == nil || *out.CustomerID != "cust-1" || out.StockSessionID != "" ||
		out.PaymentMethod != "" || out.TotalAmount != 72000 || out.Notes != "tanpa gula" {
		t.Fatalf("unexpected order: %+v", out)
	}

	// The same line rules apply: a variant is required where the item has variants.
	_, err = svc.CreateForCustomer(context.Background(), "org-1", "cust-1", "driver-1", CreateCustomerOrderInput{
		Items: []OrderLineInput{{ItemID: "matcha", Qty: 1}},
	})
	if codeOf(err) != apperror.CodeValidation {
		t.Fatalf("missing variant: %v", err)
	}
}

func TestService_PointsAndPickup(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := newFakeRepo()
	latte := repo.items["latte"]
	latte.PointsEarned = 3
	repo.items["latte"] = latte
	svc := NewService(repo)

	// Lines snapshot the points per unit; the order carries the total.
	out, err := svc.CreateForCustomer(ctx, "org-1", "cust-1", "driver-1", CreateCustomerOrderInput{
		Items: []OrderLineInput{{ItemID: "latte", Qty: 4}},
	})
	if err != nil || out.TotalPoints != 12 || out.Items[0].Points != 12 {
		t.Fatalf("create: %+v, %v", out, err)
	}

	if _, err := svc.Pickup(ctx, driver("driver-2"), out.ID, PickupOrderInput{PaymentMethod: MethodCash}); codeOf(err) != apperror.CodeNotFound {
		t.Fatalf("another driver's order: %v", err)
	}
	done, err := svc.Pickup(ctx, driver("driver-1"), out.ID, PickupOrderInput{PaymentMethod: MethodQRIS})
	if err != nil || done.Status != StatusCompleted || done.PaymentMethod != MethodQRIS {
		t.Fatalf("pickup: %+v, %v", done, err)
	}
	if _, err := svc.Pickup(ctx, driver("driver-1"), out.ID, PickupOrderInput{PaymentMethod: MethodCash}); codeOf(err) != apperror.CodeConflict {
		t.Fatalf("second pickup: %v", err)
	}

	// A driver without an open shift cannot hand orders over.
	other, _ := svc.CreateForCustomer(ctx, "org-1", "cust-1", "driver-9", CreateCustomerOrderInput{Items: []OrderLineInput{{ItemID: "latte", Qty: 1}}})
	if _, err := svc.Pickup(ctx, admin(), other.ID, PickupOrderInput{PaymentMethod: MethodCash}); codeOf(err) != apperror.CodeConflict {
		t.Fatalf("no open shift: %v", err)
	}
}

func TestService_CreateCashierNeedsNoSession(t *testing.T) {
	svc := NewService(newFakeRepo())
	out, err := svc.CreateCashier(context.Background(), driver("cashier-1"), CreateCashierOrderInput{
		PaymentMethod: MethodQRIS, Items: sale("", "latte", 2).Items,
	})
	if err != nil {
		t.Fatalf("CreateCashier: %v", err)
	}
	if out.Source != SourceCashier || out.Status != StatusCompleted || out.StockSessionID != "" || out.TotalAmount == 0 {
		t.Errorf("unexpected cashier order: %+v", out)
	}
	if _, err := svc.CreateCashier(context.Background(), driver("cashier-1"), CreateCashierOrderInput{
		PaymentMethod: MethodCash, Items: sale("", "nope", 1).Items,
	}); codeOf(err) != apperror.CodeValidation {
		t.Errorf("unknown item: got %q", codeOf(err))
	}
}
