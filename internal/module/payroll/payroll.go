// Package payroll is driver pay. Pay is derived from closed stock sessions and their orders:
// commission = the sold lines' commission snapshots, plus the organization's salary components
// (a flat meal allowance and sales-target bonus tiers) per session. A saved payroll run freezes the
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
)

// SalaryComponent mirrors the `salary_component` table.
type SalaryComponent struct {
	ID             string         `gorm:"column:id;primaryKey;type:varchar(36)"`
	OrganizationID string         `gorm:"column:organization_id;type:varchar(36)"`
	ComponentType  string         `gorm:"column:component_type;type:varchar(32)"`
	MinimumTarget  int            `gorm:"column:minimum_target;type:integer"`
	Amount         int64          `gorm:"column:amount;type:bigint"`
	CreatedAt      *time.Time     `gorm:"column:created_at;type:timestamptz"`
	UpdatedAt      *time.Time     `gorm:"column:updated_at;type:timestamptz"`
	DeletedAt      gorm.DeletedAt `gorm:"column:deleted_at;type:timestamptz;index"`
}

// TableName pins the table to the singular `salary_component`.
func (SalaryComponent) TableName() string { return "salary_component" }

// Payroll mirrors the `payroll` table.
type Payroll struct {
	ID                 string         `gorm:"column:id;primaryKey;type:varchar(36)"`
	OrganizationID     string         `gorm:"column:organization_id;type:varchar(36)"`
	DriverID           string         `gorm:"column:driver_id;type:varchar(36)"`
	DateFrom           time.Time      `gorm:"column:date_from;type:date"`
	DateTo             time.Time      `gorm:"column:date_to;type:date"`
	SessionCount       int            `gorm:"column:session_count;type:integer"`
	TotalSoldQty       int            `gorm:"column:total_sold_qty;type:integer"`
	TotalCommission    int64          `gorm:"column:total_commission;type:bigint"`
	TotalMealAllowance int64          `gorm:"column:total_meal_allowance;type:bigint"`
	TotalBonusTarget   int64          `gorm:"column:total_bonus_target;type:bigint"`
	TotalSalary        int64          `gorm:"column:total_salary;type:bigint"`
	PaidAmount         int64          `gorm:"column:paid_amount;type:bigint"`
	RemainingAmount    int64          `gorm:"column:remaining_amount;type:bigint"`
	Notes              string         `gorm:"column:notes;type:text"`
	CreatedBy          string         `gorm:"column:created_by;type:varchar(36)"`
	CreatedAt          *time.Time     `gorm:"column:created_at;type:timestamptz"`
	UpdatedAt          *time.Time     `gorm:"column:updated_at;type:timestamptz"`
	DeletedAt          gorm.DeletedAt `gorm:"column:deleted_at;type:timestamptz;index"`
}

// TableName pins the table to the singular `payroll`.
func (Payroll) TableName() string { return "payroll" }

// PayrollSession mirrors the `payroll_session` table: one closed session a run paid.
type PayrollSession struct {
	ID             string         `gorm:"column:id;primaryKey;type:varchar(36)"`
	OrganizationID string         `gorm:"column:organization_id;type:varchar(36)"`
	PayrollID      string         `gorm:"column:payroll_id;type:varchar(36)"`
	StockSessionID string         `gorm:"column:stock_session_id;type:varchar(36)"`
	SessionDate    time.Time      `gorm:"column:session_date;type:date"`
	SoldQty        int            `gorm:"column:sold_qty;type:integer"`
	Commission     int64          `gorm:"column:commission;type:bigint"`
	MealAllowance  int64          `gorm:"column:meal_allowance;type:bigint"`
	BonusTarget    int64          `gorm:"column:bonus_target;type:bigint"`
	Total          int64          `gorm:"column:total;type:bigint"`
	CreatedAt      *time.Time     `gorm:"column:created_at;type:timestamptz"`
	UpdatedAt      *time.Time     `gorm:"column:updated_at;type:timestamptz"`
	DeletedAt      gorm.DeletedAt `gorm:"column:deleted_at;type:timestamptz;index"`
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
// completed orders' lines.
type SessionSales struct {
	StockSessionID string    `gorm:"column:stock_session_id"`
	SessionDate    time.Time `gorm:"column:session_date"`
	SoldQty        int       `gorm:"column:sold_qty"`
	Commission     int64     `gorm:"column:commission"`
}

// SessionPay is what one session earns the driver.
type SessionPay struct {
	SessionSales
	MealAllowance int64
	BonusTarget   int64
	Total         int64
}

// computePay applies the organization's components to one session: every MEAL_ALLOWANCE is paid
// flat; of the BONUS_TARGET tiers the session reached, only the highest one is paid.
func computePay(components []SalaryComponent, s SessionSales) SessionPay {
	pay := SessionPay{SessionSales: s}
	bestTier := -1
	for _, c := range components {
		switch c.ComponentType {
		case TypeMealAllowance:
			pay.MealAllowance += c.Amount
		case TypeBonusTarget:
			if c.MinimumTarget <= s.SoldQty && c.MinimumTarget > bestTier {
				bestTier = c.MinimumTarget
				pay.BonusTarget = c.Amount
			}
		}
	}
	pay.Total = s.Commission + pay.MealAllowance + pay.BonusTarget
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
