package payroll

import (
	"context"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"

	"github.com/raymondsugiarto/point-of-sale-api/internal/database"
	"github.com/raymondsugiarto/point-of-sale-api/internal/module/access"
)

// Repository-level sentinel errors. The service translates these into apperror values.
var (
	ErrComponentNotFound = errors.New("salary component not found")
	ErrComponentTaken    = errors.New("salary component already exists")
	ErrPayrollNotFound   = errors.New("payroll not found")
	ErrSessionsPaid      = errors.New("a session is already in a payroll")
)

// Repository is defined where it is consumed (here, by Service). Every method is scoped to one
// organization and ignores soft-deleted rows.
type Repository interface {
	ListComponents(ctx context.Context, p ComponentListParams) ([]SalaryComponent, int64, error)
	// Components returns every live component of the organization.
	Components(ctx context.Context, organizationID string) ([]SalaryComponent, error)
	GetComponent(ctx context.Context, organizationID, id string) (SalaryComponent, error)
	// CreateComponent inserts it; ErrComponentTaken when the type + minimum target already exist.
	CreateComponent(ctx context.Context, c SalaryComponent) error
	// UpdateComponent changes the target and amount; ErrComponentTaken on a duplicate type + target.
	UpdateComponent(ctx context.Context, c SalaryComponent) error
	DeleteComponent(ctx context.Context, organizationID, id string, now time.Time) error

	// GetSetting returns the organization's payroll setting; found is false when none was saved.
	GetSetting(ctx context.Context, organizationID string) (Setting, bool, error)
	// SaveSetting creates the setting or replaces the existing one's values.
	SaveSetting(ctx context.Context, s Setting) error

	// IsDriver reports whether userID is a live user of the organization holding an active DRIVER role.
	IsDriver(ctx context.Context, organizationID, userID string) (bool, error)
	// UnpaidSessions returns the driver's closed sessions in [from, to] that no payroll covers yet,
	// with what each sold, oldest first. overtimeAfterHours marks when overtime starts (hours after
	// the session opened); the cups of orders placed from then on come back as OvertimeQty.
	UnpaidSessions(ctx context.Context, organizationID, driverID string, from, to time.Time, overtimeAfterHours int) ([]SessionSales, error)
	// CreatePayroll inserts the run and its sessions; ErrSessionsPaid when one is already in a run.
	CreatePayroll(ctx context.Context, p Payroll, sessions []PayrollSession) error
	ListPayrolls(ctx context.Context, p ListParams) ([]PayrollRow, int64, error)
	GetPayroll(ctx context.Context, organizationID, id string) (PayrollRow, error)
	// SetPaid records the amount paid out so far (and the remainder) and/or the notes.
	SetPaid(ctx context.Context, organizationID, id string, paid *int64, notes *string, now time.Time) error
}

type repository struct{ db *gorm.DB }

// NewRepository wires the GORM-backed Repository.
func NewRepository(db *gorm.DB) Repository { return &repository{db: db} }

func (r *repository) ListComponents(ctx context.Context, p ComponentListParams) ([]SalaryComponent, int64, error) {
	q := r.db.WithContext(ctx).Model(&SalaryComponent{}).Where("organization_id = ?", p.OrganizationID)
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("count salary components: %w", err)
	}
	var rows []SalaryComponent
	err := q.Order("component_type ASC, minimum_target ASC, id ASC").Limit(p.Limit).Offset(p.Offset).Find(&rows).Error
	if err != nil {
		return nil, 0, fmt.Errorf("list salary components: %w", err)
	}
	return rows, total, nil
}

func (r *repository) Components(ctx context.Context, organizationID string) ([]SalaryComponent, error) {
	var rows []SalaryComponent
	if err := r.db.WithContext(ctx).Where("organization_id = ?", organizationID).Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("load salary components: %w", err)
	}
	return rows, nil
}

func (r *repository) GetComponent(ctx context.Context, organizationID, id string) (SalaryComponent, error) {
	var c SalaryComponent
	err := r.db.WithContext(ctx).Where("organization_id = ? AND id = ?", organizationID, id).Take(&c).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return SalaryComponent{}, ErrComponentNotFound
	}
	if err != nil {
		return SalaryComponent{}, fmt.Errorf("get salary component: %w", err)
	}
	return c, nil
}

// componentTaken reports whether another live component has the same type and target.
func componentTaken(tx *gorm.DB, c SalaryComponent) (bool, error) {
	var n int64
	err := tx.Model(&SalaryComponent{}).
		Where("organization_id = ? AND component_type = ? AND minimum_target = ? AND id <> ?",
			c.OrganizationID, c.ComponentType, c.MinimumTarget, c.ID).Count(&n).Error
	if err != nil {
		return false, fmt.Errorf("check salary component: %w", err)
	}
	return n > 0, nil
}

func (r *repository) CreateComponent(ctx context.Context, c SalaryComponent) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := database.LockOrganization(tx, c.OrganizationID); err != nil {
			return err
		}
		if taken, err := componentTaken(tx, c); err != nil {
			return err
		} else if taken {
			return ErrComponentTaken
		}
		if err := tx.Create(&c).Error; err != nil {
			return fmt.Errorf("create salary component: %w", err)
		}
		return nil
	})
}

func (r *repository) UpdateComponent(ctx context.Context, c SalaryComponent) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := database.LockOrganization(tx, c.OrganizationID); err != nil {
			return err
		}
		if taken, err := componentTaken(tx, c); err != nil {
			return err
		} else if taken {
			return ErrComponentTaken
		}
		res := tx.Model(&SalaryComponent{}).Where("organization_id = ? AND id = ?", c.OrganizationID, c.ID).
			Updates(map[string]any{"minimum_target": c.MinimumTarget, "min_cups": c.MinCups, "min_hours": c.MinHours, "amount": c.Amount, "updated_at": c.UpdatedAt})
		if res.Error != nil {
			return fmt.Errorf("update salary component: %w", res.Error)
		}
		if res.RowsAffected == 0 {
			return ErrComponentNotFound
		}
		return nil
	})
}

func (r *repository) DeleteComponent(ctx context.Context, organizationID, id string, now time.Time) error {
	res := r.db.WithContext(ctx).Model(&SalaryComponent{}).Where("organization_id = ? AND id = ?", organizationID, id).
		Updates(map[string]any{"deleted_at": now, "updated_at": now})
	if res.Error != nil {
		return fmt.Errorf("delete salary component: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return ErrComponentNotFound
	}
	return nil
}

func (r *repository) GetSetting(ctx context.Context, organizationID string) (Setting, bool, error) {
	var set Setting
	err := r.db.WithContext(ctx).Where("organization_id = ?", organizationID).Take(&set).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return Setting{}, false, nil
	}
	if err != nil {
		return Setting{}, false, fmt.Errorf("get payroll setting: %w", err)
	}
	return set, true, nil
}

func (r *repository) SaveSetting(ctx context.Context, set Setting) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := database.LockOrganization(tx, set.OrganizationID); err != nil {
			return err
		}
		var n int64
		if err := tx.Model(&Setting{}).Where("organization_id = ?", set.OrganizationID).Count(&n).Error; err != nil {
			return fmt.Errorf("check payroll setting: %w", err)
		}
		if n == 0 {
			if err := tx.Create(&set).Error; err != nil {
				return fmt.Errorf("create payroll setting: %w", err)
			}
			return nil
		}
		err := tx.Model(&Setting{}).Where("organization_id = ?", set.OrganizationID).Updates(map[string]any{
			"daily_target": set.DailyTarget, "commission_start_cup": set.CommissionStartCup, "overtime_after_hours": set.OvertimeAfterHours,
			"overtime_block_hours": set.OvertimeBlockHours, "updated_at": set.UpdatedAt,
		}).Error
		if err != nil {
			return fmt.Errorf("update payroll setting: %w", err)
		}
		return nil
	})
}

func (r *repository) IsDriver(ctx context.Context, organizationID, userID string) (bool, error) {
	var n int64
	err := r.db.WithContext(ctx).Table(`"user" u`).
		Joins("JOIN user_role ur ON ur.user_id = u.id AND ur.deleted_at IS NULL").
		Joins(`JOIN "role" ro ON ro.id = ur.role_id AND ro.deleted_at IS NULL`).
		Where("u.id = ? AND u.organization_id = ? AND u.deleted_at IS NULL AND ro.role = ? AND ro.status = ?",
			userID, organizationID, access.RoleDriver, access.StatusActive).Count(&n).Error
	if err != nil {
		return false, fmt.Errorf("check driver: %w", err)
	}
	return n > 0, nil
}

func (r *repository) UnpaidSessions(ctx context.Context, organizationID, driverID string, from, to time.Time, overtimeAfterHours int) ([]SessionSales, error) {
	var rows []SessionSales
	err := r.db.WithContext(ctx).Raw(`SELECT s.id AS stock_session_id, s.session_date,
			s.opened_at, s.closed_at,
			COALESCE(SUM(oi.qty), 0) AS sold_qty,
			COALESCE(SUM(CASE WHEN o.ordered_at >= s.opened_at + make_interval(hours => ?) THEN oi.qty ELSE 0 END), 0) AS overtime_qty
		FROM stock_session s
		LEFT JOIN "order" o ON o.stock_session_id = s.id AND o.status = ? AND o.deleted_at IS NULL
		LEFT JOIN order_item oi ON oi.order_id = o.id AND oi.deleted_at IS NULL
		WHERE s.organization_id = ? AND s.driver_id = ? AND s.status = ? AND s.deleted_at IS NULL
			AND s.session_date >= ? AND s.session_date <= ?
			AND s.id NOT IN (SELECT ps.stock_session_id FROM payroll_session ps
				WHERE ps.organization_id = ? AND ps.deleted_at IS NULL AND ps.stock_session_id IS NOT NULL)
		GROUP BY s.id, s.session_date, s.opened_at, s.closed_at
		ORDER BY s.session_date ASC, s.id ASC`,
		overtimeAfterHours, "COMPLETED", organizationID, driverID, "CLOSED", from, to, organizationID).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("load unpaid sessions: %w", err)
	}
	if len(rows) == 0 {
		return rows, nil
	}
	ids := make([]string, 0, len(rows))
	at := make(map[string]int, len(rows))
	for i, row := range rows {
		ids = append(ids, row.StockSessionID)
		at[row.StockSessionID] = i
	}
	var lines []SaleLine
	err = r.db.WithContext(ctx).Table("order_item oi").
		Joins(`JOIN "order" o ON o.id = oi.order_id AND o.status = ? AND o.deleted_at IS NULL`, "COMPLETED").
		Select("o.stock_session_id, oi.qty, oi.commission").
		Where("o.organization_id = ? AND o.stock_session_id IN ? AND oi.deleted_at IS NULL", organizationID, ids).
		Order("o.stock_session_id ASC, o.ordered_at ASC, oi.created_at ASC, oi.id ASC").Scan(&lines).Error
	if err != nil {
		return nil, fmt.Errorf("load session lines: %w", err)
	}
	for _, l := range lines {
		i := at[l.StockSessionID]
		rows[i].Lines = append(rows[i].Lines, l)
	}
	return rows, nil
}

func (r *repository) CreatePayroll(ctx context.Context, p Payroll, sessions []PayrollSession) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := database.LockOrganization(tx, p.OrganizationID); err != nil {
			return err
		}
		ids := make([]string, 0, len(sessions))
		for _, s := range sessions {
			ids = append(ids, s.StockSessionID)
		}
		var paid int64
		err := tx.Model(&PayrollSession{}).
			Where("organization_id = ? AND stock_session_id IN ?", p.OrganizationID, ids).Count(&paid).Error
		if err != nil {
			return fmt.Errorf("check paid sessions: %w", err)
		}
		if paid > 0 {
			return ErrSessionsPaid
		}
		if err := tx.Create(&p).Error; err != nil {
			return fmt.Errorf("create payroll: %w", err)
		}
		if err := tx.Create(&sessions).Error; err != nil {
			return fmt.Errorf("create payroll sessions: %w", err)
		}
		return nil
	})
}

func (r *repository) payrolls(tx *gorm.DB) *gorm.DB {
	return tx.Table("payroll").
		Joins(`LEFT JOIN "user" d ON d.id = payroll.driver_id`).
		Select("payroll.*, COALESCE(d.full_name, '') AS driver_name").
		Where("payroll.deleted_at IS NULL")
}

func (r *repository) ListPayrolls(ctx context.Context, p ListParams) ([]PayrollRow, int64, error) {
	q := r.payrolls(r.db.WithContext(ctx)).Where("payroll.organization_id = ?", p.OrganizationID)
	if p.DriverID != "" {
		q = q.Where("payroll.driver_id = ?", p.DriverID)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("count payrolls: %w", err)
	}
	var rows []PayrollRow
	err := q.Order("payroll.date_to DESC, payroll.created_at DESC, payroll.id DESC").
		Limit(p.Limit).Offset(p.Offset).Scan(&rows).Error
	if err != nil {
		return nil, 0, fmt.Errorf("list payrolls: %w", err)
	}
	return rows, total, nil
}

func (r *repository) GetPayroll(ctx context.Context, organizationID, id string) (PayrollRow, error) {
	var rows []PayrollRow
	err := r.payrolls(r.db.WithContext(ctx)).
		Where("payroll.organization_id = ? AND payroll.id = ?", organizationID, id).Scan(&rows).Error
	if err != nil {
		return PayrollRow{}, fmt.Errorf("get payroll: %w", err)
	}
	if len(rows) == 0 {
		return PayrollRow{}, ErrPayrollNotFound
	}
	err = r.db.WithContext(ctx).Where("payroll_id = ?", id).Order("session_date ASC, id ASC").Find(&rows[0].Sessions).Error
	if err != nil {
		return PayrollRow{}, fmt.Errorf("load payroll sessions: %w", err)
	}
	return rows[0], nil
}

func (r *repository) SetPaid(ctx context.Context, organizationID, id string, paid *int64, notes *string, now time.Time) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := database.LockOrganization(tx, organizationID); err != nil {
			return err
		}
		var p Payroll
		err := tx.Where("organization_id = ? AND id = ?", organizationID, id).Take(&p).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrPayrollNotFound
		}
		if err != nil {
			return fmt.Errorf("load payroll: %w", err)
		}
		fields := map[string]any{"updated_at": now}
		if paid != nil {
			fields["paid_amount"] = *paid
			fields["remaining_amount"] = p.TotalSalary - *paid
		}
		if notes != nil {
			fields["notes"] = *notes
		}
		if err := tx.Model(&Payroll{}).Where("id = ?", id).Updates(fields).Error; err != nil {
			return fmt.Errorf("update payroll: %w", err)
		}
		return nil
	})
}
