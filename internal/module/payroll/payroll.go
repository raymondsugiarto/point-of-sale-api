// Package payroll is driver pay. Pay is derived from closed stock sessions and their orders:
// commission = the sold lines' commission snapshots (the item's or its variant's rate per cup) for
// the cups from the setting's commission_start_cup on, plus the organization's salary components
// (meal allowance, attendance, sales-target and overtime bonuses) per session. A saved payroll run freezes the
// figures for one driver and period; a session is paid at most once.
//
//	payroll.go     entities, component types, the pay calculation
//	dto.go         payloads and response data
//	repository.go  storage interface + GORM implementation
//	service.go     rules (components, preview, saving runs, payments)
//	handler.go     HTTP for /payrolls; component_handler.go for /salary-components
//	router.go      routes
package payroll

import (
	"time"

	"gorm.io/gorm"
)

// Component types (salary_component.component_type).
const (
	TypeMealAllowance = "MEAL_ALLOWANCE"
	TypeBonusTarget   = "BONUS_TARGET"
	// TypeAttendanceBonus is paid when the session sold min_cups and lasted min_hours.
	TypeAttendanceBonus = "ATTENDANCE_BONUS"
	// TypeOvertimeBonus is paid per overtime block once the daily target is reached and min_cups
	// were sold during overtime.
	TypeOvertimeBonus = "OVERTIME_BONUS"
)

// Defaults used until an organization saves its payroll_setting.
const (
	DefaultDailyTarget        = 68
	DefaultCommissionStartCup = 29
	DefaultOvertimeAfterHours = 8
	DefaultOvertimeBlockHours = 2
)

// Setting mirrors the `payroll_setting` table: values shared by several rules.
type Setting struct {
	ID                 string         `gorm:"column:id;primaryKey;type:varchar(36)"`
	OrganizationID     string         `gorm:"column:organization_id;type:varchar(36)"`
	DailyTarget        int            `gorm:"column:daily_target;type:integer"`
	CommissionStartCup int            `gorm:"column:commission_start_cup;type:integer"`
	OvertimeAfterHours int            `gorm:"column:overtime_after_hours;type:integer"`
	OvertimeBlockHours int            `gorm:"column:overtime_block_hours;type:integer"`
	CreatedAt          *time.Time     `gorm:"column:created_at;type:timestamptz"`
	UpdatedAt          *time.Time     `gorm:"column:updated_at;type:timestamptz"`
	DeletedAt          gorm.DeletedAt `gorm:"column:deleted_at;type:timestamptz;index"`
}

// TableName pins the table to the singular `payroll_setting`.
func (Setting) TableName() string { return "payroll_setting" }

// DefaultSetting is what applies while an organization has saved none.
func DefaultSetting() Setting {
	return Setting{DailyTarget: DefaultDailyTarget, CommissionStartCup: DefaultCommissionStartCup, OvertimeAfterHours: DefaultOvertimeAfterHours, OvertimeBlockHours: DefaultOvertimeBlockHours}
}

// SalaryComponent mirrors the `salary_component` table.
type SalaryComponent struct {
	ID             string         `gorm:"column:id;primaryKey;type:varchar(36)"`
	OrganizationID string         `gorm:"column:organization_id;type:varchar(36)"`
	ComponentType  string         `gorm:"column:component_type;type:varchar(32)"`
	MinimumTarget  int            `gorm:"column:minimum_target;type:integer"`
	MinCups        int            `gorm:"column:min_cups;type:integer"`
	MinHours       int            `gorm:"column:min_hours;type:integer"`
	Amount         int64          `gorm:"column:amount;type:bigint"`
	CreatedAt      *time.Time     `gorm:"column:created_at;type:timestamptz"`
	UpdatedAt      *time.Time     `gorm:"column:updated_at;type:timestamptz"`
	DeletedAt      gorm.DeletedAt `gorm:"column:deleted_at;type:timestamptz;index"`
}

// TableName pins the table to the singular `salary_component`.
func (SalaryComponent) TableName() string { return "salary_component" }

// Payroll mirrors the `payroll` table.
type Payroll struct {
	ID                   string         `gorm:"column:id;primaryKey;type:varchar(36)"`
	OrganizationID       string         `gorm:"column:organization_id;type:varchar(36)"`
	DriverID             string         `gorm:"column:driver_id;type:varchar(36)"`
	DateFrom             time.Time      `gorm:"column:date_from;type:date"`
	DateTo               time.Time      `gorm:"column:date_to;type:date"`
	SessionCount         int            `gorm:"column:session_count;type:integer"`
	TotalSoldQty         int            `gorm:"column:total_sold_qty;type:integer"`
	TotalCommission      int64          `gorm:"column:total_commission;type:bigint"`
	TotalMealAllowance   int64          `gorm:"column:total_meal_allowance;type:bigint"`
	TotalBonusTarget     int64          `gorm:"column:total_bonus_target;type:bigint"`
	TotalAttendanceBonus int64          `gorm:"column:total_attendance_bonus;type:bigint"`
	TotalOvertimeBonus   int64          `gorm:"column:total_overtime_bonus;type:bigint"`
	TotalSalary          int64          `gorm:"column:total_salary;type:bigint"`
	PaidAmount           int64          `gorm:"column:paid_amount;type:bigint"`
	RemainingAmount      int64          `gorm:"column:remaining_amount;type:bigint"`
	Notes                string         `gorm:"column:notes;type:text"`
	CreatedBy            string         `gorm:"column:created_by;type:varchar(36)"`
	CreatedAt            *time.Time     `gorm:"column:created_at;type:timestamptz"`
	UpdatedAt            *time.Time     `gorm:"column:updated_at;type:timestamptz"`
	DeletedAt            gorm.DeletedAt `gorm:"column:deleted_at;type:timestamptz;index"`
}

// TableName pins the table to the singular `payroll`.
func (Payroll) TableName() string { return "payroll" }

// PayrollSession mirrors the `payroll_session` table: one closed session a run paid.
type PayrollSession struct {
	ID              string         `gorm:"column:id;primaryKey;type:varchar(36)"`
	OrganizationID  string         `gorm:"column:organization_id;type:varchar(36)"`
	PayrollID       string         `gorm:"column:payroll_id;type:varchar(36)"`
	StockSessionID  string         `gorm:"column:stock_session_id;type:varchar(36)"`
	SessionDate     time.Time      `gorm:"column:session_date;type:date"`
	SoldQty         int            `gorm:"column:sold_qty;type:integer"`
	Commission      int64          `gorm:"column:commission;type:bigint"`
	MealAllowance   int64          `gorm:"column:meal_allowance;type:bigint"`
	BonusTarget     int64          `gorm:"column:bonus_target;type:bigint"`
	AttendanceBonus int64          `gorm:"column:attendance_bonus;type:bigint"`
	OvertimeBonus   int64          `gorm:"column:overtime_bonus;type:bigint"`
	WorkedMinutes   int            `gorm:"column:worked_minutes;type:integer"`
	OvertimeQty     int            `gorm:"column:overtime_qty;type:integer"`
	Total           int64          `gorm:"column:total;type:bigint"`
	CreatedAt       *time.Time     `gorm:"column:created_at;type:timestamptz"`
	UpdatedAt       *time.Time     `gorm:"column:updated_at;type:timestamptz"`
	DeletedAt       gorm.DeletedAt `gorm:"column:deleted_at;type:timestamptz;index"`
}

// TableName pins the table to the singular `payroll_session`.
func (PayrollSession) TableName() string { return "payroll_session" }

// PayrollRow is a run with its driver's name and the sessions it paid.
type PayrollRow struct {
	Payroll
	DriverName string           `gorm:"column:driver_name"`
	Sessions   []PayrollSession `gorm:"-"`
}

// SessionSales is what one closed session sold: the quantity and the commission snapshots of its
// completed orders' lines, how long it ran and how many cups were sold after overtime began.
type SessionSales struct {
	StockSessionID string     `gorm:"column:stock_session_id"`
	SessionDate    time.Time  `gorm:"column:session_date"`
	SoldQty        int        `gorm:"column:sold_qty"`
	Commission     int64      `gorm:"-"` // filled by computePay from Lines
	Lines          []SaleLine `gorm:"-"` // the completed order lines, in sale order
	OvertimeQty    int        `gorm:"column:overtime_qty"`
	OpenedAt       *time.Time `gorm:"column:opened_at"`
	ClosedAt       *time.Time `gorm:"column:closed_at"`
}

// SaleLine is one sold order line: qty cups, each earning the commission snapshot taken at sale.
type SaleLine struct {
	StockSessionID string `gorm:"column:stock_session_id"`
	Qty            int    `gorm:"column:qty"`
	Commission     int64  `gorm:"column:commission"`
}

// lineCommission pays the lines in sale order, numbering cups from 1 across the session; a cup
// earns its line's per-cup commission only when its number is >= startCup.
func lineCommission(lines []SaleLine, startCup int) int64 {
	if startCup < 1 {
		startCup = 1
	}
	var total int64
	cup := 0 // cups sold before the current line
	for _, l := range lines {
		first := cup + 1
		cup += l.Qty
		paid := cup - max(first, startCup) + 1
		if paid > 0 {
			total += int64(min(paid, l.Qty)) * l.Commission
		}
	}
	return total
}

// WorkedMinutes is how long the session ran (0 when a timestamp is missing).
func (s SessionSales) WorkedMinutes() int {
	if s.OpenedAt == nil || s.ClosedAt == nil || s.ClosedAt.Before(*s.OpenedAt) {
		return 0
	}
	return int(s.ClosedAt.Sub(*s.OpenedAt) / time.Minute)
}

// SessionPay is what one session earns the driver.
type SessionPay struct {
	SessionSales
	MealAllowance   int64
	BonusTarget     int64
	AttendanceBonus int64
	OvertimeBonus   int64
	Total           int64
}

// computePay applies the organization's components to one session:
//   - commission is the lines' per-cup snapshots for cups from commission_start_cup on;
//   - MEAL_ALLOWANCE and ATTENDANCE_BONUS are paid when the session sold min_cups and ran min_hours;
//   - of the BONUS_TARGET tiers reached only the highest is paid (minimum_target 0 = the daily target);
//   - OVERTIME_BONUS pays amount per full overtime block, when the daily target is reached and at
//     least min_cups were sold after overtime began.
func computePay(components []SalaryComponent, set Setting, s SessionSales) SessionPay {
	pay := SessionPay{SessionSales: s}
	worked := s.WorkedMinutes()
	bestTier := -1
	start := set.CommissionStartCup
	if start < 1 {
		start = DefaultCommissionStartCup
	}
	pay.Commission = lineCommission(s.Lines, start)
	for _, c := range components {
		qualifies := s.SoldQty >= c.MinCups && worked >= c.MinHours*60
		switch c.ComponentType {
		case TypeMealAllowance:
			if qualifies {
				pay.MealAllowance += c.Amount
			}
		case TypeAttendanceBonus:
			if qualifies {
				pay.AttendanceBonus += c.Amount
			}
		case TypeBonusTarget:
			target := c.MinimumTarget
			if target == 0 {
				target = set.DailyTarget
			}
			if target > 0 && target <= s.SoldQty && target > bestTier {
				bestTier = target
				pay.BonusTarget = c.Amount
			}
		case TypeOvertimeBonus:
			over := worked - set.OvertimeAfterHours*60
			if over > 0 && set.OvertimeBlockHours > 0 && set.DailyTarget > 0 &&
				s.SoldQty >= set.DailyTarget && s.OvertimeQty >= c.MinCups {
				pay.OvertimeBonus += int64(over/(set.OvertimeBlockHours*60)) * c.Amount
			}
		}
	}
	pay.Total = pay.Commission + pay.MealAllowance + pay.BonusTarget + pay.AttendanceBonus + pay.OvertimeBonus
	return pay
}

// ListParams is the repository-level payroll query. Offset/limit are derived from page/page size.
type ListParams struct {
	OrganizationID string
	DriverID       string // "" = every driver
	Offset, Limit  int
}

// ComponentListParams is the repository-level component query.
type ComponentListParams struct {
	OrganizationID string
	Offset, Limit  int
}
