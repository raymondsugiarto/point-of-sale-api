package payroll

import (
	"time"

	"github.com/raymondsugiarto/point-of-sale-api/internal/pagination"
)

// CreateSalaryComponentInput is the body of POST /salary-components. Which fields apply depends on
// the type (see the service's validShape): MEAL_ALLOWANCE and ATTENDANCE_BONUS use min_cups and
// min_hours; BONUS_TARGET uses minimum_target (0 = the daily target); OVERTIME_BONUS uses min_cups
// (cups sold during overtime) and amount per overtime block. Commission is not a component: it comes
// from each item's or variant's commission per cup, from the setting's commission_start_cup on.
type CreateSalaryComponentInput struct {
	ComponentType string `json:"component_type" validate:"required,oneof=MEAL_ALLOWANCE BONUS_TARGET ATTENDANCE_BONUS OVERTIME_BONUS"`
	MinimumTarget int    `json:"minimum_target" validate:"gte=0,lte=100000"`
	MinCups       int    `json:"min_cups"       validate:"gte=0,lte=100000"`
	MinHours      int    `json:"min_hours"      validate:"gte=0,lte=24"`
	Amount        int64  `json:"amount"         validate:"gte=0,lte=1000000000"`
}

// UpdateSalaryComponentInput is the body of PATCH /salary-components/:id (pointer = "not sent").
type UpdateSalaryComponentInput struct {
	MinimumTarget *int   `json:"minimum_target" validate:"omitempty,gte=0,lte=100000"`
	MinCups       *int   `json:"min_cups"       validate:"omitempty,gte=0,lte=100000"`
	MinHours      *int   `json:"min_hours"      validate:"omitempty,gte=0,lte=24"`
	Amount        *int64 `json:"amount"         validate:"omitempty,gte=0,lte=1000000000"`
}

// UpdateSettingInput is the body of PUT /payroll-settings.
type UpdateSettingInput struct {
	DailyTarget        int `json:"daily_target"         validate:"gte=1,lte=100000"`
	CommissionStartCup int `json:"commission_start_cup" validate:"gte=1,lte=100000"`
	OvertimeAfterHours int `json:"overtime_after_hours" validate:"gte=1,lte=24"`
	OvertimeBlockHours int `json:"overtime_block_hours" validate:"gte=1,lte=24"`
}

// SettingOutput is the organization's shared payroll values as returned in "data".
type SettingOutput struct {
	DailyTarget        int  `json:"daily_target"`
	CommissionStartCup int  `json:"commission_start_cup"`
	OvertimeAfterHours int  `json:"overtime_after_hours"`
	OvertimeBlockHours int  `json:"overtime_block_hours"`
	IsDefault          bool `json:"is_default"` // true while nothing has been saved yet
}

// ListSalaryComponentsInput is the query of GET /salary-components.
type ListSalaryComponentsInput struct {
	pagination.Input
}

// SalaryComponentOutput is a pay rule as returned in "data".
type SalaryComponentOutput struct {
	ID            string     `json:"id"`
	ComponentType string     `json:"component_type"`
	MinimumTarget int        `json:"minimum_target"`
	MinCups       int        `json:"min_cups"`
	MinHours      int        `json:"min_hours"`
	Amount        int64      `json:"amount"`
	CreatedAt     *time.Time `json:"created_at"`
	UpdatedAt     *time.Time `json:"updated_at"`
}

func toComponentOutput(c SalaryComponent) SalaryComponentOutput {
	return SalaryComponentOutput{
		ID: c.ID, ComponentType: c.ComponentType, MinimumTarget: c.MinimumTarget,
		MinCups: c.MinCups, MinHours: c.MinHours, Amount: c.Amount,
		CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt,
	}
}

// ListPayrollsInput is the query of GET /payrolls. With view=preview it instead computes what a run
// would pay (driver_id, date_from and date_to are then required) without saving anything.
type ListPayrollsInput struct {
	pagination.Input
	View     string `query:"view"      validate:"omitempty,oneof=preview"`
	DriverID string `query:"driver_id" validate:"omitempty,uuid"`
	DateFrom string `query:"date_from" validate:"omitempty,datetime=2006-01-02"`
	DateTo   string `query:"date_to"   validate:"omitempty,datetime=2006-01-02"`
}

// CreatePayrollInput is the body of POST /payrolls: save a run for every unpaid closed session of
// the driver in [date_from, date_to]. paid_amount is what is handed over right now (0 to pay later).
type CreatePayrollInput struct {
	DriverID   string `json:"driver_id"   validate:"required,uuid"`
	DateFrom   string `json:"date_from"   validate:"required,datetime=2006-01-02"`
	DateTo     string `json:"date_to"     validate:"required,datetime=2006-01-02"`
	PaidAmount int64  `json:"paid_amount" validate:"gte=0,lte=100000000000"`
	Notes      string `json:"notes"       validate:"omitempty,max=500"`
}

// UpdatePayrollInput is the body of PATCH /payrolls/:id: record the total paid out so far and/or
// the notes.
type UpdatePayrollInput struct {
	PaidAmount *int64  `json:"paid_amount" validate:"omitempty,gte=0,lte=100000000000"`
	Notes      *string `json:"notes"       validate:"omitempty,max=500"`
}

// PayrollSessionOutput is one closed session a run pays.
type PayrollSessionOutput struct {
	StockSessionID  string `json:"stock_session_id"`
	SessionDate     string `json:"session_date"` // YYYY-MM-DD
	SoldQty         int    `json:"sold_qty"`
	Commission      int64  `json:"commission"`
	MealAllowance   int64  `json:"meal_allowance"`
	BonusTarget     int64  `json:"bonus_target"`
	AttendanceBonus int64  `json:"attendance_bonus"`
	OvertimeBonus   int64  `json:"overtime_bonus"`
	WorkedMinutes   int    `json:"worked_minutes"`
	OvertimeQty     int    `json:"overtime_qty"`
	Total           int64  `json:"total"`
}

// PayrollOutput is a saved run as returned in "data". Sessions are only filled on the detail,
// create and update responses.
type PayrollOutput struct {
	ID                   string                 `json:"id"`
	DriverID             string                 `json:"driver_id"`
	DriverName           string                 `json:"driver_name"`
	DateFrom             string                 `json:"date_from"`
	DateTo               string                 `json:"date_to"`
	SessionCount         int                    `json:"session_count"`
	TotalSoldQty         int                    `json:"total_sold_qty"`
	TotalCommission      int64                  `json:"total_commission"`
	TotalMealAllowance   int64                  `json:"total_meal_allowance"`
	TotalBonusTarget     int64                  `json:"total_bonus_target"`
	TotalAttendanceBonus int64                  `json:"total_attendance_bonus"`
	TotalOvertimeBonus   int64                  `json:"total_overtime_bonus"`
	TotalSalary          int64                  `json:"total_salary"`
	PaidAmount           int64                  `json:"paid_amount"`
	RemainingAmount      int64                  `json:"remaining_amount"`
	Notes                string                 `json:"notes"`
	CreatedAt            *time.Time             `json:"created_at"`
	Sessions             []PayrollSessionOutput `json:"sessions"`
}

// PayrollPreviewOutput is the view=preview of /payrolls: what saving a run now would pay.
type PayrollPreviewOutput struct {
	DriverID             string                 `json:"driver_id"`
	DateFrom             string                 `json:"date_from"`
	DateTo               string                 `json:"date_to"`
	SessionCount         int                    `json:"session_count"`
	TotalSoldQty         int                    `json:"total_sold_qty"`
	TotalCommission      int64                  `json:"total_commission"`
	TotalMealAllowance   int64                  `json:"total_meal_allowance"`
	TotalBonusTarget     int64                  `json:"total_bonus_target"`
	TotalAttendanceBonus int64                  `json:"total_attendance_bonus"`
	TotalOvertimeBonus   int64                  `json:"total_overtime_bonus"`
	TotalSalary          int64                  `json:"total_salary"`
	Sessions             []PayrollSessionOutput `json:"sessions"`
}

func toPayrollOutput(r PayrollRow, withSessions bool) PayrollOutput {
	out := PayrollOutput{
		ID: r.ID, DriverID: r.DriverID, DriverName: r.DriverName,
		DateFrom: r.DateFrom.Format("2006-01-02"), DateTo: r.DateTo.Format("2006-01-02"),
		SessionCount: r.SessionCount, TotalSoldQty: r.TotalSoldQty, TotalCommission: r.TotalCommission,
		TotalMealAllowance: r.TotalMealAllowance, TotalBonusTarget: r.TotalBonusTarget,
		TotalAttendanceBonus: r.TotalAttendanceBonus, TotalOvertimeBonus: r.TotalOvertimeBonus,
		TotalSalary: r.TotalSalary, PaidAmount: r.PaidAmount, RemainingAmount: r.RemainingAmount,
		Notes: r.Notes, CreatedAt: r.CreatedAt, Sessions: []PayrollSessionOutput{},
	}
	if withSessions {
		for _, s := range r.Sessions {
			out.Sessions = append(out.Sessions, PayrollSessionOutput{
				StockSessionID: s.StockSessionID, SessionDate: s.SessionDate.Format("2006-01-02"),
				SoldQty: s.SoldQty, Commission: s.Commission, MealAllowance: s.MealAllowance,
				BonusTarget: s.BonusTarget, AttendanceBonus: s.AttendanceBonus, OvertimeBonus: s.OvertimeBonus,
				WorkedMinutes: s.WorkedMinutes, OvertimeQty: s.OvertimeQty, Total: s.Total,
			})
		}
	}
	return out
}
