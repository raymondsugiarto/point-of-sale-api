package stocksession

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
	drivers  map[string]bool
	items    map[string]ItemRef
	sessions map[string]*Row
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{
		drivers: map[string]bool{"driver-1": true, "driver-2": true},
		items: map[string]ItemRef{
			"latte": {ID: "latte", Name: "Es Latte", Price: 22000, CostPrice: 9000, Commission: 1500, IsActive: true},
			"mocha": {ID: "mocha", Name: "Mocha", Price: 25000, IsActive: true},
			"old":   {ID: "old", Name: "Menu lama", IsActive: false},
		},
		sessions: map[string]*Row{},
	}
}

func (r *fakeRepo) Timezone(context.Context, string) (string, error) { return "Asia/Jakarta", nil }
func (r *fakeRepo) IsDriver(_ context.Context, _, id string) (bool, error) {
	return r.drivers[id], nil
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

func (r *fakeRepo) Create(_ context.Context, s StockSession, items []Item) error {
	for _, o := range r.sessions {
		if o.DriverID == s.DriverID && o.Status == StatusOpen {
			return ErrOpenExists
		}
	}
	r.sessions[s.ID] = &Row{StockSession: s, Items: items}
	return nil
}

func (r *fakeRepo) Get(_ context.Context, _, id string) (Row, error) {
	row, ok := r.sessions[id]
	if !ok {
		return Row{}, ErrNotFound
	}
	return *row, nil
}

func (r *fakeRepo) Update(_ context.Context, _, id string, notes *string, items []Item, _ time.Time) error {
	row := r.sessions[id]
	if row.Status != StatusOpen {
		return ErrNotOpen
	}
	if notes != nil {
		row.Notes = *notes
	}
	if items != nil {
		row.Items = items
	}
	return nil
}

func (r *fakeRepo) Close(_ context.Context, _, id string, returns map[string]int, _ *string, reported *int64, now time.Time) error {
	row := r.sessions[id]
	if row.Status != StatusOpen {
		return ErrNotOpen
	}
	for i, it := range row.Items {
		if returns[it.ItemID] > it.OutQty {
			return ErrReturnExceeds
		}
		row.Items[i].ReturnQty = returns[it.ItemID]
	}
	row.Status, row.ClosedAt, row.ReportedAmount = StatusClosed, &now, reported
	r.sessions[id] = row
	return nil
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

func lines(pairs ...any) []CarriedItemInput {
	var out []CarriedItemInput
	for i := 0; i < len(pairs); i += 2 {
		out = append(out, CarriedItemInput{ItemID: pairs[i].(string), OutQty: pairs[i+1].(int)})
	}
	return out
}

func TestService_StartAndClose(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc := NewService(newFakeRepo())
	svc.now = func() time.Time { return time.Date(2026, 11, 3, 18, 30, 0, 0, time.UTC) } // 01:30 next day in Jakarta

	out, err := svc.Start(ctx, driver("driver-1"), CreateStockSessionInput{Items: lines("latte", 20, "mocha", 10)})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	if out.DriverID != "driver-1" || out.Status != StatusOpen || out.TotalOutQty != 30 || out.SessionDate != "2026-11-04" {
		t.Fatalf("unexpected session: %+v", out)
	}
	if out.Items[0].Price != 22000 || out.Items[0].Commission != 1500 {
		t.Fatalf("item snapshot = %+v", out.Items[0])
	}

	closed, err := svc.Close(ctx, driver("driver-1"), out.ID, CloseStockSessionInput{Items: []ReturnedItemInput{{ItemID: "latte", ReturnQty: 3}}})
	if err != nil || closed.Status != StatusClosed || closed.TotalReturnQty != 3 || closed.ClosedAt == nil {
		t.Fatalf("close: %+v, %v", closed, err)
	}
	if _, err := svc.Close(ctx, driver("driver-1"), out.ID, CloseStockSessionInput{}); codeOf(err) != apperror.CodeConflict {
		t.Fatalf("closing twice: %v", err)
	}
	if _, err := svc.Update(ctx, driver("driver-1"), out.ID, UpdateStockSessionInput{Items: lines("latte", 5)}); codeOf(err) != apperror.CodeConflict {
		t.Fatalf("changing a closed session: %v", err)
	}
}

func TestService_StartRules(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc := NewService(newFakeRepo())
	if _, err := svc.Start(ctx, driver("driver-1"), CreateStockSessionInput{Items: lines("latte", 5)}); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name   string
		caller Caller
		in     CreateStockSessionInput
		want   apperror.Code
	}{
		{"second open session of the same driver", driver("driver-1"), CreateStockSessionInput{Items: lines("mocha", 1)}, apperror.CodeConflict},
		{"a driver cannot start for another driver", driver("driver-2"), CreateStockSessionInput{DriverID: "driver-1", Items: lines("mocha", 1)}, apperror.CodeForbidden},
		{"admin starts for a driver", admin(), CreateStockSessionInput{DriverID: "driver-2", Items: lines("mocha", 1)}, ""},
		{"admin is not a driver", admin(), CreateStockSessionInput{Items: lines("mocha", 1)}, apperror.CodeValidation},
		{"inactive item", driver("driver-2"), CreateStockSessionInput{Items: lines("old", 1)}, apperror.CodeValidation},
		{"unknown item", driver("driver-2"), CreateStockSessionInput{Items: lines("nope", 1)}, apperror.CodeValidation},
		{"same item twice", driver("driver-2"), CreateStockSessionInput{Items: lines("mocha", 1, "mocha", 2)}, apperror.CodeValidation},
		{"only zero quantities", driver("driver-2"), CreateStockSessionInput{Items: lines("mocha", 0)}, apperror.CodeValidation},
		{"bad date", driver("driver-2"), CreateStockSessionInput{SessionDate: "03-11-2026", Items: lines("mocha", 1)}, apperror.CodeValidation},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := svc.Start(ctx, tt.caller, tt.in); codeOf(err) != tt.want {
				t.Fatalf("code = %q (err %v), want %q", codeOf(err), err, tt.want)
			}
		})
	}
}

func TestService_DriversSeeOnlyTheirOwn(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := newFakeRepo()
	svc := NewService(repo)
	mine, _ := svc.Start(ctx, driver("driver-1"), CreateStockSessionInput{Items: lines("latte", 5)})

	if _, err := svc.Get(ctx, driver("driver-2"), mine.ID); codeOf(err) != apperror.CodeNotFound {
		t.Fatalf("another driver's session must look missing: %v", err)
	}
	if _, err := svc.Close(ctx, driver("driver-2"), mine.ID, CloseStockSessionInput{}); codeOf(err) != apperror.CodeNotFound {
		t.Fatalf("closing another driver's session: %v", err)
	}
	if _, err := svc.Get(ctx, admin(), mine.ID); err != nil {
		t.Fatalf("admin must see every session: %v", err)
	}
	over := []ReturnedItemInput{{ItemID: "latte", ReturnQty: 6}}
	if _, err := svc.Close(ctx, driver("driver-1"), mine.ID, CloseStockSessionInput{Items: over}); codeOf(err) != apperror.CodeValidation {
		t.Fatalf("returning more than carried: %v", err)
	}
}

func TestToOutput_DerivesSoldAndVariance(t *testing.T) {
	t.Parallel()
	row := Row{Items: []Item{
		{ItemID: "latte", OutQty: 20, SoldQty: 14, ReturnQty: 5},
		{ItemID: "mocha", OutQty: 10, SoldQty: 10},
	}}
	out := toOutput(row, true)
	if out.TotalSoldQty != 24 || out.TotalVariance != 1 || out.Items[0].VarianceQty != 1 || out.Items[1].VarianceQty != 0 {
		t.Fatalf("derived quantities = %+v", out)
	}
}

func TestToOutput_SplitsSoldByVariant(t *testing.T) {
	t.Parallel()
	row := Row{Items: []Item{{
		ItemID: "matcha", OutQty: 30, SoldQty: 25,
		SoldVariants: []SoldVariant{{VariantID: "straw", VariantName: "Strawberry", Qty: 15}, {VariantID: "caramel", VariantName: "Caramel", Qty: 10}},
	}}}
	got := toOutput(row, true).Items[0].SoldVariants
	if len(got) != 2 || got[0].VariantName != "Strawberry" || got[0].Qty != 15 || got[1].Qty != 10 {
		t.Fatalf("sold_variants = %+v", got)
	}
}

func TestToOutput_AmountVariance(t *testing.T) {
	t.Parallel()
	open := toOutput(Row{SalesAmount: 120000}, false)
	if open.TotalSalesAmount != 120000 || open.ReportedAmount != nil || open.AmountVariance != nil {
		t.Fatalf("open session = %+v", open)
	}
	short := int64(115000)
	closed := toOutput(Row{StockSession: StockSession{ReportedAmount: &short}, SalesAmount: 120000}, false)
	if closed.AmountVariance == nil || *closed.AmountVariance != -5000 {
		t.Fatalf("closed session = %+v", closed)
	}
}
