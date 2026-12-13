package payroll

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

// maxPeriodDays caps one run so a typo cannot sweep years of sessions into a single payroll.
const maxPeriodDays = 92

// Service holds the payroll rules. Every method works inside one organization (the caller's).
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

// ---- salary components ----

// validTarget enforces the shape of a component: a meal allowance has no target, a bonus tier needs one.
func validTarget(componentType string, target int) error {
	if componentType == TypeMealAllowance && target != 0 {
		return fieldError("minimum_target", "must be 0 for a meal allowance")
	}
	if componentType == TypeBonusTarget && target < 1 {
		return fieldError("minimum_target", "a bonus tier needs at least 1 unit")
	}
	return nil
}

// ListComponents returns one page of pay rules.
func (s *Service) ListComponents(ctx context.Context, organizationID string, in ListSalaryComponentsInput) (pagination.ListOutput[SalaryComponentOutput], error) {
	in.Normalize()
	rows, total, err := s.repo.ListComponents(ctx, ComponentListParams{
		OrganizationID: organizationID, Offset: in.Offset(), Limit: in.PageSize,
	})
	if err != nil {
		return pagination.ListOutput[SalaryComponentOutput]{}, mapRepoErr(err)
	}
	items := make([]SalaryComponentOutput, 0, len(rows))
	for _, c := range rows {
		items = append(items, toComponentOutput(c))
	}
	return pagination.NewList(items, in.Input, total), nil
}

// CreateComponent adds a pay rule; the type and target must be unused (409).
func (s *Service) CreateComponent(ctx context.Context, organizationID string, in CreateSalaryComponentInput) (SalaryComponentOutput, error) {
	if err := validTarget(in.ComponentType, in.MinimumTarget); err != nil {
		return SalaryComponentOutput{}, err
	}
	now := s.now()
	c := SalaryComponent{
		ID: uuid.NewString(), OrganizationID: organizationID, ComponentType: in.ComponentType,
		MinimumTarget: in.MinimumTarget, Amount: in.Amount, CreatedAt: &now, UpdatedAt: &now,
	}
	if err := s.repo.CreateComponent(ctx, c); err != nil {
		return SalaryComponentOutput{}, mapRepoErr(err)
	}
	return toComponentOutput(c), nil
}

// UpdateComponent changes only the fields set in in (PATCH semantics).
func (s *Service) UpdateComponent(ctx context.Context, organizationID, id string, in UpdateSalaryComponentInput) (SalaryComponentOutput, error) {
	c, err := s.repo.GetComponent(ctx, organizationID, id)
	if err != nil {
		return SalaryComponentOutput{}, mapRepoErr(err)
	}
	if in.MinimumTarget != nil {
		c.MinimumTarget = *in.MinimumTarget
	}
	if in.Amount != nil {
		c.Amount = *in.Amount
	}
	if err := validTarget(c.ComponentType, c.MinimumTarget); err != nil {
		return SalaryComponentOutput{}, err
	}
	now := s.now()
	c.UpdatedAt = &now
	if err := s.repo.UpdateComponent(ctx, c); err != nil {
		return SalaryComponentOutput{}, mapRepoErr(err)
	}
	return toComponentOutput(c), nil
}

// DeleteComponent removes a pay rule (soft). Saved payrolls keep the figures they used.
func (s *Service) DeleteComponent(ctx context.Context, organizationID, id string) error {
	return mapRepoErr(s.repo.DeleteComponent(ctx, organizationID, id, s.now()))
}

// ---- payroll runs ----

// period parses and checks a date range.
func period(rawFrom, rawTo string) (from, to time.Time, err error) {
	if rawFrom == "" {
		return from, to, fieldError("date_from", "is required")
	}
	if rawTo == "" {
		return from, to, fieldError("date_to", "is required")
	}
	if from, err = time.Parse("2006-01-02", rawFrom); err != nil {
		return from, to, fieldError("date_from", "must be YYYY-MM-DD")
	}
	if to, err = time.Parse("2006-01-02", rawTo); err != nil {
		return from, to, fieldError("date_to", "must be YYYY-MM-DD")
	}
	if to.Before(from) {
		return from, to, fieldError("date_to", "must not be before date_from")
	}
	if to.Sub(from) > maxPeriodDays*24*time.Hour {
		return from, to, fieldError("date_to", "the period is too long")
	}
	return from, to, nil
}

// calculate loads the driver's unpaid closed sessions and prices each one with the components.
func (s *Service) calculate(ctx context.Context, organizationID, driverID, rawFrom, rawTo string) (from, to time.Time, pays []SessionPay, err error) {
	if driverID == "" {
		return from, to, nil, fieldError("driver_id", "is required")
	}
	if from, to, err = period(rawFrom, rawTo); err != nil {
		return from, to, nil, err
	}
	isDriver, err := s.repo.IsDriver(ctx, organizationID, driverID)
	if err != nil {
		return from, to, nil, mapRepoErr(err)
	}
	if !isDriver {
		return from, to, nil, fieldError("driver_id", "must be a user with the DRIVER role in this organization")
	}
	components, err := s.repo.Components(ctx, organizationID)
	if err != nil {
		return from, to, nil, mapRepoErr(err)
	}
	sales, err := s.repo.UnpaidSessions(ctx, organizationID, driverID, from, to)
	if err != nil {
		return from, to, nil, mapRepoErr(err)
	}
	pays = make([]SessionPay, 0, len(sales))
	for _, sale := range sales {
		pays = append(pays, computePay(components, sale))
	}
	return from, to, pays, nil
}

// totals sums the sessions of a run.
func totals(pays []SessionPay) Payroll {
	var p Payroll
	p.SessionCount = len(pays)
	for _, pay := range pays {
		p.TotalSoldQty += pay.SoldQty
		p.TotalCommission += pay.Commission
		p.TotalMealAllowance += pay.MealAllowance
		p.TotalBonusTarget += pay.BonusTarget
		p.TotalSalary += pay.Total
	}
	return p
}

func sessionOutputs(pays []SessionPay) []PayrollSessionOutput {
	out := make([]PayrollSessionOutput, 0, len(pays))
	for _, p := range pays {
		out = append(out, PayrollSessionOutput{
			StockSessionID: p.StockSessionID, SessionDate: p.SessionDate.Format("2006-01-02"), SoldQty: p.SoldQty,
			Commission: p.Commission, MealAllowance: p.MealAllowance, BonusTarget: p.BonusTarget, Total: p.Total,
		})
	}
	return out
}

// Preview shows what a run would pay, without saving it.
func (s *Service) Preview(ctx context.Context, organizationID string, in ListPayrollsInput) (PayrollPreviewOutput, error) {
	from, to, pays, err := s.calculate(ctx, organizationID, in.DriverID, in.DateFrom, in.DateTo)
	if err != nil {
		return PayrollPreviewOutput{}, err
	}
	t := totals(pays)
	return PayrollPreviewOutput{
		DriverID: in.DriverID, DateFrom: from.Format("2006-01-02"), DateTo: to.Format("2006-01-02"),
		SessionCount: t.SessionCount, TotalSoldQty: t.TotalSoldQty, TotalCommission: t.TotalCommission,
		TotalMealAllowance: t.TotalMealAllowance, TotalBonusTarget: t.TotalBonusTarget, TotalSalary: t.TotalSalary,
		Sessions: sessionOutputs(pays),
	}, nil
}

// Create saves a run for every unpaid closed session of the driver in the period. The figures are
// recomputed here, never taken from the client. 409 when the period has nothing to pay.
func (s *Service) Create(ctx context.Context, organizationID, userID string, in CreatePayrollInput) (PayrollOutput, error) {
	from, to, pays, err := s.calculate(ctx, organizationID, in.DriverID, in.DateFrom, in.DateTo)
	if err != nil {
		return PayrollOutput{}, err
	}
	if len(pays) == 0 {
		return PayrollOutput{}, apperror.Conflict("no closed sessions left to pay in this period")
	}
	p := totals(pays)
	if in.PaidAmount > p.TotalSalary {
		return PayrollOutput{}, fieldError("paid_amount", "cannot exceed the total salary")
	}
	now := s.now()
	p.ID, p.OrganizationID, p.DriverID = uuid.NewString(), organizationID, in.DriverID
	p.DateFrom, p.DateTo = from, to
	p.PaidAmount, p.RemainingAmount = in.PaidAmount, p.TotalSalary-in.PaidAmount
	p.Notes, p.CreatedBy, p.CreatedAt, p.UpdatedAt = strings.TrimSpace(in.Notes), userID, &now, &now

	sessions := make([]PayrollSession, 0, len(pays))
	for _, pay := range pays {
		sessions = append(sessions, PayrollSession{
			ID: uuid.NewString(), OrganizationID: organizationID, PayrollID: p.ID, StockSessionID: pay.StockSessionID,
			SessionDate: pay.SessionDate, SoldQty: pay.SoldQty, Commission: pay.Commission,
			MealAllowance: pay.MealAllowance, BonusTarget: pay.BonusTarget, Total: pay.Total,
			CreatedAt: &now, UpdatedAt: &now,
		})
	}
	if err := s.repo.CreatePayroll(ctx, p, sessions); err != nil {
		return PayrollOutput{}, mapRepoErr(err)
	}
	return s.Get(ctx, organizationID, p.ID)
}

// List returns one page of saved runs, newest period first.
func (s *Service) List(ctx context.Context, organizationID string, in ListPayrollsInput) (pagination.ListOutput[PayrollOutput], error) {
	in.Normalize()
	rows, total, err := s.repo.ListPayrolls(ctx, ListParams{
		OrganizationID: organizationID, DriverID: in.DriverID, Offset: in.Offset(), Limit: in.PageSize,
	})
	if err != nil {
		return pagination.ListOutput[PayrollOutput]{}, mapRepoErr(err)
	}
	items := make([]PayrollOutput, 0, len(rows))
	for _, r := range rows {
		items = append(items, toPayrollOutput(r, false))
	}
	return pagination.NewList(items, in.Input, total), nil
}

// Get returns one run with the sessions it paid.
func (s *Service) Get(ctx context.Context, organizationID, id string) (PayrollOutput, error) {
	row, err := s.repo.GetPayroll(ctx, organizationID, id)
	if err != nil {
		return PayrollOutput{}, mapRepoErr(err)
	}
	return toPayrollOutput(row, true), nil
}

// Update records the amount paid out so far (never above the total) and/or the notes.
func (s *Service) Update(ctx context.Context, organizationID, id string, in UpdatePayrollInput) (PayrollOutput, error) {
	row, err := s.repo.GetPayroll(ctx, organizationID, id)
	if err != nil {
		return PayrollOutput{}, mapRepoErr(err)
	}
	if in.PaidAmount != nil && *in.PaidAmount > row.TotalSalary {
		return PayrollOutput{}, fieldError("paid_amount", "cannot exceed the total salary")
	}
	var notes *string
	if in.Notes != nil {
		n := strings.TrimSpace(*in.Notes)
		notes = &n
	}
	if err := s.repo.SetPaid(ctx, organizationID, id, in.PaidAmount, notes, s.now()); err != nil {
		return PayrollOutput{}, mapRepoErr(err)
	}
	return s.Get(ctx, organizationID, id)
}

// mapRepoErr is the one place where storage errors become client-facing errors.
func mapRepoErr(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ErrComponentNotFound):
		return apperror.NotFound("salary component not found")
	case errors.Is(err, ErrComponentTaken):
		return apperror.Conflict("a rule with this type and target already exists")
	case errors.Is(err, ErrPayrollNotFound):
		return apperror.NotFound("payroll not found")
	case errors.Is(err, ErrSessionsPaid):
		return apperror.Conflict("some sessions are already paid in another payroll; preview again")
	case errors.Is(err, database.ErrOrganizationNotFound):
		return apperror.NotFound("organization not found")
	default:
		return apperror.Internal(err)
	}
}
