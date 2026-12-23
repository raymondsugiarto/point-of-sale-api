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
	drivers      map[string]bool
	components   []SalaryComponent
	sales        []SessionSales
	paid         map[string]bool
	payrolls     map[string]PayrollRow
	setting      Setting
	settingSaved bool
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
			{StockSessionID: "s1", SessionDate: day(1), SoldQty: 25, Lines: cups(25, 1500)},
			{StockSessionID: "s2", SessionDate: day(2), SoldQty: 32, Lines: cups(32, 1500)},
			{StockSessionID: "s3", SessionDate: day(3), SoldQty: 45, Lines: cups(45, 1500)},
		},
		paid:     map[string]bool{},
		payrolls: map[string]PayrollRow{},
	}
}

func (r *fakeRepo) GetSetting(context.Context, string) (Setting, bool, error) {
	return r.setting, r.settingSaved, nil
}

func (r *fakeRepo) SaveSetting(_ context.Context, s Setting) error {
	r.setting, r.settingSaved = s, true
	return nil
}

func (r *fakeRepo) IsDriver(_ context.Context, _, id string) (bool, error) { return r.drivers[id], nil }
func (r *fakeRepo) Components(context.Context, string) ([]SalaryComponent, error) {
	return r.components, nil
}

func (r *fakeRepo) UnpaidSessions(_ context.Context, _, _ string, from, to time.Time, _ int) ([]SessionSales, error) {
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
		{"below every tier", 25, 0, 15000, 0, 15000},
		{"reaches the first tier", 32, 6000, 15000, 10000, 31000},
		{"highest tier only", 45, 25500, 15000, 20000, 60500},
		{"no sales still earns the meal allowance", 0, 0, 15000, 0, 15000},
		{"exactly on a tier", 40, 18000, 15000, 20000, 53000},
	}
	for _, tc := range tests {
		got := computePay(comps, DefaultSetting(), SessionSales{SoldQty: tc.sold, Lines: cups(tc.sold, 1500)})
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
	if prev.SessionCount != 3 || prev.TotalSoldQty != 102 || prev.TotalCommission != 31500 ||
		prev.TotalMealAllowance != 45000 || prev.TotalBonusTarget != 30000 || prev.TotalSalary != 106500 {
		t.Fatalf("preview = %+v", prev)
	}

	out, err := svc.Create(ctx, "org-1", "admin-1", CreatePayrollInput{
		DriverID: "driver-1", DateFrom: "2026-11-01", DateTo: "2026-11-02", PaidAmount: 30000,
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if out.SessionCount != 2 || out.TotalSalary != 46000 || out.RemainingAmount != 16000 || len(out.Sessions) != 2 {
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
	paid := int64(15000)
	upd, err := svc.Update(ctx, "org-1", out.ID, UpdatePayrollInput{PaidAmount: &paid})
	if err != nil || upd.RemainingAmount != 0 {
		t.Fatalf("settle: %+v, %v", upd, err)
	}
	tooMuch := int64(20000)
	if _, err := svc.Update(ctx, "org-1", out.ID, UpdatePayrollInput{PaidAmount: &tooMuch}); codeOf(err) != apperror.CodeValidation {
		t.Fatalf("overpaying: %v", err)
	}

	if _, err := svc.CreateComponent(ctx, "org-1", CreateSalaryComponentInput{ComponentType: TypeMealAllowance, MinimumTarget: 5, Amount: 1}); codeOf(err) != apperror.CodeValidation {
		t.Fatalf("meal allowance with a target: %v", err)
	}
	if _, err := svc.CreateComponent(ctx, "org-1", CreateSalaryComponentInput{ComponentType: "COMMISSION_TIER", Amount: 1}); err == nil {
		t.Fatal("the removed COMMISSION_TIER type must not be accepted")
	}
}

// ---- rider commission rules: 68-cup target, per-item commission from cup 29, attendance, overtime ----

// cups is one order line of qty cups, each earning rate.
func cups(qty int, rate int64) []SaleLine {
	if qty == 0 {
		return nil
	}
	return []SaleLine{{Qty: qty, Commission: rate}}
}

func riderRules() []SalaryComponent {
	return []SalaryComponent{
		{ComponentType: TypeMealAllowance, MinCups: 1, MinHours: 8, Amount: 15000},
		{ComponentType: TypeAttendanceBonus, MinCups: 28, MinHours: 8, Amount: 35000},
		{ComponentType: TypeBonusTarget, MinimumTarget: 0, Amount: 20000}, // 0 = daily target (68)
		{ComponentType: TypeOvertimeBonus, MinCups: 23, Amount: 10000},
	}
}

// sessionOf builds a session that opened at 08:00 and ran for the given hours.
func sessionOf(qty, overtimeQty int, hours float64) SessionSales {
	open := time.Date(2026, 11, 1, 8, 0, 0, 0, time.UTC)
	closed := open.Add(time.Duration(hours * float64(time.Hour)))
	return SessionSales{SoldQty: qty, OvertimeQty: overtimeQty, OpenedAt: &open, ClosedAt: &closed, Lines: cups(qty, 1000)}
}

func TestComputePay_RiderRules(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name                                string
		s                                   SessionSales
		commission, meal, att, target, over int64
	}{
		{"28 cups: attendance but no commission", sessionOf(28, 0, 8), 0, 15000, 35000, 0, 0},
		{"27 cups: no attendance", sessionOf(27, 0, 8), 0, 15000, 0, 0, 0},
		{"29 cups: first commissioned cup", sessionOf(29, 0, 8), 1000, 15000, 35000, 0, 0},
		{"67 cups: 39 cups at 1000", sessionOf(67, 0, 8), 39000, 15000, 35000, 0, 0},
		{"68 cups: target bonus", sessionOf(68, 0, 8), 40000, 15000, 35000, 20000, 0},
		{"70 cups", sessionOf(70, 0, 8), 42000, 15000, 35000, 20000, 0},
		{"under 8 hours: no meal, no attendance", sessionOf(40, 0, 7.5), 12000, 0, 0, 0, 0},
		{"0 cups: no meal allowance (min 1 cup)", sessionOf(0, 0, 8), 0, 0, 0, 0, 0},
		{"overtime 23 cups, 10h: one block per 2h", sessionOf(70, 23, 10), 42000, 15000, 35000, 20000, 10000},
		{"overtime 22 cups: no overtime bonus", sessionOf(70, 22, 10), 42000, 15000, 35000, 20000, 0},
		{"overtime 23 cups but target missed", sessionOf(67, 23, 10), 39000, 15000, 35000, 0, 0},
		{"11h: two full blocks", sessionOf(68, 30, 12), 40000, 15000, 35000, 20000, 20000},
		{"9h59: below one full block", sessionOf(68, 30, 9.9), 40000, 15000, 35000, 20000, 0},
		{"exactly 8h: no overtime", sessionOf(68, 30, 8), 40000, 15000, 35000, 20000, 0},
	}
	for _, tc := range tests {
		got := computePay(riderRules(), DefaultSetting(), tc.s)
		if got.Commission != tc.commission || got.MealAllowance != tc.meal || got.AttendanceBonus != tc.att ||
			got.BonusTarget != tc.target || got.OvertimeBonus != tc.over {
			t.Errorf("%s: got commission=%d meal=%d att=%d target=%d over=%d", tc.name,
				got.Commission, got.MealAllowance, got.AttendanceBonus, got.BonusTarget, got.OvertimeBonus)
		}
		if want := got.Commission + got.MealAllowance + got.AttendanceBonus + got.BonusTarget + got.OvertimeBonus; got.Total != want {
			t.Errorf("%s: total %d, want %d", tc.name, got.Total, want)
		}
	}
}

func TestLineCommission(t *testing.T) {
	t.Parallel()
	// 20 cups at 1000 (cups 1-20), then 20 at 1200 (21-40), then 30 at 1000 (41-70).
	lines := []SaleLine{{Qty: 20, Commission: 1000}, {Qty: 20, Commission: 1200}, {Qty: 30, Commission: 1000}}
	tests := []struct {
		name  string
		lines []SaleLine
		start int
		want  int64
	}{
		{"start 29 straddles line two", lines, 29, 12*1200 + 30*1000},
		{"start 21 pays line two on", lines, 21, 20*1200 + 30*1000},
		{"start 1 pays everything", lines, 1, 20*1000 + 20*1200 + 30*1000},
		{"start 0 is treated as 1", lines, 0, 20*1000 + 20*1200 + 30*1000},
		{"start past the last cup", lines, 71, 0},
		{"28 cups earn nothing", []SaleLine{{Qty: 28, Commission: 1200}}, 29, 0},
		{"29th cup only", []SaleLine{{Qty: 29, Commission: 1200}}, 29, 1200},
		{"no lines", nil, 29, 0},
	}
	for _, tc := range tests {
		if got := lineCommission(tc.lines, tc.start); got != tc.want {
			t.Errorf("%s: got %d, want %d", tc.name, got, tc.want)
		}
	}
}

func TestComputePay_ConfigurableStartCup(t *testing.T) {
	t.Parallel()
	set := DefaultSetting()
	set.CommissionStartCup = 10
	if got := computePay(nil, set, SessionSales{SoldQty: 12, Lines: cups(12, 1000)}); got.Commission != 3000 {
		t.Fatalf("start cup 10: %+v", got)
	}
	set.CommissionStartCup = 0 // unsaved column: falls back to 29
	if got := computePay(nil, set, SessionSales{SoldQty: 30, Lines: cups(30, 1000)}); got.Commission != 2000 {
		t.Fatalf("fallback start cup: %+v", got)
	}
}

func TestComputePay_CustomSetting(t *testing.T) {
	t.Parallel()
	set := Setting{DailyTarget: 50, OvertimeAfterHours: 9, OvertimeBlockHours: 3}
	got := computePay(riderRules(), set, sessionOf(50, 23, 15))
	if got.BonusTarget != 20000 || got.OvertimeBonus != 20000 { // (15-9)/3 = 2 blocks
		t.Fatalf("got %+v", got)
	}
}

func TestService_SettingAndComponentShapes(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc := NewService(newFakeRepo())
	def, err := svc.GetSetting(ctx, "org-1")
	if err != nil || !def.IsDefault || def.DailyTarget != 68 || def.CommissionStartCup != 29 || def.OvertimeAfterHours != 8 || def.OvertimeBlockHours != 2 {
		t.Fatalf("default setting: %+v, %v", def, err)
	}
	saved, err := svc.SaveSetting(ctx, "org-1", UpdateSettingInput{DailyTarget: 70, CommissionStartCup: 29, OvertimeAfterHours: 9, OvertimeBlockHours: 2})
	if err != nil || saved.IsDefault || saved.DailyTarget != 70 {
		t.Fatalf("save: %+v, %v", saved, err)
	}
	bad := []CreateSalaryComponentInput{
		{ComponentType: TypeAttendanceBonus, MinimumTarget: 5, Amount: 1},
		{ComponentType: TypeBonusTarget, MinimumTarget: 68, MinHours: 8, Amount: 1},
		{ComponentType: TypeOvertimeBonus, MinHours: 8, MinCups: 23, Amount: 1},
	}
	for i, in := range bad {
		if _, err := svc.CreateComponent(ctx, "org-1", in); codeOf(err) != apperror.CodeValidation {
			t.Errorf("case %d accepted: %v", i, err)
		}
	}
}
