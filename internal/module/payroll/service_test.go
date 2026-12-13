package payroll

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
	drivers    map[string]bool
	components []SalaryComponent
	sales      []SessionSales
	paid       map[string]bool
	payrolls   map[string]PayrollRow
}

func day(d int) time.Time { return time.Date(2026, 11, d, 0, 0, 0, 0, time.UTC) }

func newFakeRepo() *fakeRepo {
	return &fakeRepo{
		drivers: map[string]bool{"driver-1": true},
		components: []SalaryComponent{
			{ComponentType: TypeMealAllowance, Amount: 15000},
			{ComponentType: TypeBonusTarget, MinimumTarget: 30, Amount: 10000},
			{ComponentType: TypeBonusTarget, MinimumTarget: 40, Amount: 20000},
		},
		sales: []SessionSales{
			{StockSessionID: "s1", SessionDate: day(1), SoldQty: 25, Commission: 37500},
			{StockSessionID: "s2", SessionDate: day(2), SoldQty: 32, Commission: 48000},
			{StockSessionID: "s3", SessionDate: day(3), SoldQty: 45, Commission: 67500},
		},
		paid:     map[string]bool{},
		payrolls: map[string]PayrollRow{},
	}
}

func (r *fakeRepo) IsDriver(_ context.Context, _, id string) (bool, error) { return r.drivers[id], nil }
func (r *fakeRepo) Components(context.Context, string) ([]SalaryComponent, error) {
	return r.components, nil
}

func (r *fakeRepo) UnpaidSessions(_ context.Context, _, _ string, from, to time.Time) ([]SessionSales, error) {
	var out []SessionSales
	for _, s := range r.sales {
		if !r.paid[s.StockSessionID] && !s.SessionDate.Before(from) && !s.SessionDate.After(to) {
			out = append(out, s)
		}
	}
	return out, nil
}

func (r *fakeRepo) CreatePayroll(_ context.Context, p Payroll, sessions []PayrollSession) error {
	for _, s := range sessions {
		if r.paid[s.StockSessionID] {
			return ErrSessionsPaid
		}
	}
	for _, s := range sessions {
		r.paid[s.StockSessionID] = true
	}
	r.payrolls[p.ID] = PayrollRow{Payroll: p, Sessions: sessions}
	return nil
}

func (r *fakeRepo) GetPayroll(_ context.Context, _, id string) (PayrollRow, error) {
	row, ok := r.payrolls[id]
	if !ok {
		return PayrollRow{}, ErrPayrollNotFound
	}
	return row, nil
}

func (r *fakeRepo) SetPaid(_ context.Context, _, id string, paid *int64, _ *string, _ time.Time) error {
	row := r.payrolls[id]
	if paid != nil {
		row.PaidAmount, row.RemainingAmount = *paid, row.TotalSalary-*paid
	}
	r.payrolls[id] = row
	return nil
}

func codeOf(err error) apperror.Code {
	var appErr *apperror.Error
	if errors.As(err, &appErr) {
		return appErr.Code
	}
	return ""
}

func TestComputePay(t *testing.T) {
	t.Parallel()
	comps := newFakeRepo().components
	tests := []struct {
		name        string
		sold        int
		commission  int64
		meal, bonus int64
		total       int64
	}{
		{"below every tier", 25, 37500, 15000, 0, 52500},
		{"reaches the first tier", 32, 48000, 15000, 10000, 73000},
		{"highest tier only", 45, 67500, 15000, 20000, 102500},
		{"no sales still earns the meal allowance", 0, 0, 15000, 0, 15000},
		{"exactly on a tier", 40, 60000, 15000, 20000, 95000},
	}
	for _, tc := range tests {
		got := computePay(comps, SessionSales{SoldQty: tc.sold, Commission: tc.commission})
		if got.MealAllowance != tc.meal || got.BonusTarget != tc.bonus || got.Total != tc.total {
			t.Errorf("%s: got %+v", tc.name, got)
		}
	}
}

func TestService_PreviewAndCreate(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc := NewService(newFakeRepo())

	prev, err := svc.Preview(ctx, "org-1", ListPayrollsInput{View: "preview", DriverID: "driver-1", DateFrom: "2026-11-01", DateTo: "2026-11-30"})
	if err != nil {
		t.Fatalf("preview: %v", err)
	}
	if prev.SessionCount != 3 || prev.TotalSoldQty != 102 || prev.TotalCommission != 153000 ||
		prev.TotalMealAllowance != 45000 || prev.TotalBonusTarget != 30000 || prev.TotalSalary != 228000 {
		t.Fatalf("preview = %+v", prev)
	}

	out, err := svc.Create(ctx, "org-1", "admin-1", CreatePayrollInput{
		DriverID: "driver-1", DateFrom: "2026-11-01", DateTo: "2026-11-02", PaidAmount: 100000,
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if out.SessionCount != 2 || out.TotalSalary != 125500 || out.RemainingAmount != 25500 || len(out.Sessions) != 2 {
		t.Fatalf("payroll = %+v", out)
	}

	// The two paid sessions no longer show up; only the third is left.
	left, _ := svc.Preview(ctx, "org-1", ListPayrollsInput{DriverID: "driver-1", DateFrom: "2026-11-01", DateTo: "2026-11-30"})
	if left.SessionCount != 1 || left.Sessions[0].StockSessionID != "s3" {
		t.Fatalf("left = %+v", left)
	}
	// A period with nothing left to pay is a conflict.
	_, err = svc.Create(ctx, "org-1", "admin-1", CreatePayrollInput{DriverID: "driver-1", DateFrom: "2026-11-01", DateTo: "2026-11-02"})
	if codeOf(err) != apperror.CodeConflict {
		t.Fatalf("paying the same period twice: %v", err)
	}
}

func TestService_CreateRules(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc := NewService(newFakeRepo())
	tests := []struct {
		name string
		in   CreatePayrollInput
	}{
		{"not a driver", CreatePayrollInput{DriverID: "someone", DateFrom: "2026-11-01", DateTo: "2026-11-02"}},
		{"reversed period", CreatePayrollInput{DriverID: "driver-1", DateFrom: "2026-11-05", DateTo: "2026-11-01"}},
		{"period too long", CreatePayrollInput{DriverID: "driver-1", DateFrom: "2026-01-01", DateTo: "2026-11-01"}},
		{"paid more than owed", CreatePayrollInput{DriverID: "driver-1", DateFrom: "2026-11-01", DateTo: "2026-11-01", PaidAmount: 999999}},
	}
	for _, tc := range tests {
		if _, err := svc.Create(ctx, "org-1", "admin-1", tc.in); codeOf(err) != apperror.CodeValidation {
			t.Errorf("%s: got %v", tc.name, err)
		}
	}
}

func TestService_UpdateAndComponentRules(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc := NewService(newFakeRepo())
	out, err := svc.Create(ctx, "org-1", "admin-1", CreatePayrollInput{DriverID: "driver-1", DateFrom: "2026-11-01", DateTo: "2026-11-01"})
	if err != nil {
		t.Fatal(err)
	}
	paid := int64(52500)
	upd, err := svc.Update(ctx, "org-1", out.ID, UpdatePayrollInput{PaidAmount: &paid})
	if err != nil || upd.RemainingAmount != 0 {
		t.Fatalf("settle: %+v, %v", upd, err)
	}
	tooMuch := int64(60000)
	if _, err := svc.Update(ctx, "org-1", out.ID, UpdatePayrollInput{PaidAmount: &tooMuch}); codeOf(err) != apperror.CodeValidation {
		t.Fatalf("overpaying: %v", err)
	}

	if _, err := svc.CreateComponent(ctx, "org-1", CreateSalaryComponentInput{ComponentType: TypeMealAllowance, MinimumTarget: 5, Amount: 1}); codeOf(err) != apperror.CodeValidation {
		t.Fatalf("meal allowance with a target: %v", err)
	}
	if _, err := svc.CreateComponent(ctx, "org-1", CreateSalaryComponentInput{ComponentType: TypeBonusTarget, Amount: 1}); codeOf(err) != apperror.CodeValidation {
		t.Fatalf("bonus tier without a target: %v", err)
	}
}
