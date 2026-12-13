package stocksession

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
	ErrNotFound      = errors.New("stock session not found")
	ErrNotOpen       = errors.New("stock session is not open")
	ErrOpenExists    = errors.New("driver already has an open stock session")
	ErrReturnExceeds = errors.New("return quantity exceeds the carried quantity")
)

// Repository is defined where it is consumed (here, by Service). Every method is scoped to one
// organization and ignores soft-deleted rows.
type Repository interface {
	List(ctx context.Context, p ListParams) ([]Row, int64, error)
	Get(ctx context.Context, organizationID, id string) (Row, error)
	// Timezone is the organization's IANA time zone ("" when unset).
	Timezone(ctx context.Context, organizationID string) (string, error)
	// IsDriver reports whether userID is a live user of the organization holding an active DRIVER role.
	IsDriver(ctx context.Context, organizationID, userID string) (bool, error)
	// ItemRefs returns the live catalogue entries among ids.
	ItemRefs(ctx context.Context, organizationID string, ids []string) ([]ItemRef, error)
	// Create inserts the session with its items; ErrOpenExists while the driver has an open one.
	Create(ctx context.Context, s StockSession, items []Item) error
	// Update changes the notes (when notes != nil) and replaces the carried items (when items != nil)
	// of an open session; ErrNotOpen otherwise.
	Update(ctx context.Context, organizationID, id string, notes *string, items []Item, now time.Time) error
	// Close records the returned quantities (itemID → qty; missing = 0) and closes an open session;
	// ErrNotOpen when it is closed, ErrReturnExceeds when a quantity is larger than what was carried.
	Close(ctx context.Context, organizationID, id string, returns map[string]int, notes *string, reported *int64, now time.Time) error
}

type repository struct{ db *gorm.DB }

// NewRepository wires the GORM-backed Repository.
func NewRepository(db *gorm.DB) Repository { return &repository{db: db} }

func (r *repository) sessions(tx *gorm.DB) *gorm.DB {
	return tx.Table("stock_session").
		Joins(`LEFT JOIN "user" d ON d.id = stock_session.driver_id`).
		Select("stock_session.*, COALESCE(d.full_name, '') AS driver_name").
		Where("stock_session.deleted_at IS NULL")
}

// attachItems loads the carried items of the given sessions in one query.
func attachItems(tx *gorm.DB, rows []Row) error {
	if len(rows) == 0 {
		return nil
	}
	ids := make([]string, 0, len(rows))
	index := make(map[string]int, len(rows))
	for i, row := range rows {
		ids = append(ids, row.ID)
		index[row.ID] = i
	}
	var items []Item
	if err := tx.Where("stock_session_id IN ?", ids).Order("item_name ASC, id ASC").Find(&items).Error; err != nil {
		return fmt.Errorf("load stock session items: %w", err)
	}
	sold, err := soldQuantities(tx, ids)
	if err != nil {
		return err
	}
	amounts, err := salesAmounts(tx, ids)
	if err != nil {
		return err
	}
	for id, amount := range amounts {
		rows[index[id]].SalesAmount = amount
	}
	for _, it := range items {
		i := index[it.StockSessionID]
		for _, v := range sold[it.StockSessionID+"|"+it.ItemID] {
			it.SoldQty += v.Qty
			it.SoldVariants = append(it.SoldVariants, v)
		}
		rows[i].Items = append(rows[i].Items, it)
	}
	return nil
}

// salesAmounts derives what each session's COMPLETED orders add up to, keyed by session id.
func salesAmounts(tx *gorm.DB, sessionIDs []string) (map[string]int64, error) {
	var rows []struct {
		StockSessionID string `gorm:"column:stock_session_id"`
		Amount         int64  `gorm:"column:amount"`
	}
	err := tx.Raw(`SELECT stock_session_id, COALESCE(SUM(total_amount), 0) AS amount
		FROM "order" WHERE stock_session_id IN ? AND status = ? AND deleted_at IS NULL
		GROUP BY stock_session_id`, sessionIDs, "COMPLETED").Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("load sales amounts: %w", err)
	}
	out := make(map[string]int64, len(rows))
	for _, r := range rows {
		out[r.StockSessionID] = r.Amount
	}
	return out, nil
}

// soldQuantities derives what each session sold from the completed orders' lines, keyed by
// "session id|item id" and split by variant. Sales are never stored on the session itself (PRD 5.1).
func soldQuantities(tx *gorm.DB, sessionIDs []string) (map[string][]SoldVariant, error) {
	var rows []struct {
		StockSessionID string `gorm:"column:stock_session_id"`
		ItemID         string `gorm:"column:item_id"`
		VariantID      string `gorm:"column:variant_id"`
		VariantName    string `gorm:"column:variant_name"`
		Qty            int    `gorm:"column:qty"`
	}
	err := tx.Raw(`SELECT o.stock_session_id, oi.item_id, COALESCE(oi.variant_id, '') AS variant_id,
			COALESCE(oi.variant_name, '') AS variant_name, COALESCE(SUM(oi.qty), 0) AS qty
		FROM order_item oi
		JOIN "order" o ON o.id = oi.order_id AND o.deleted_at IS NULL
		WHERE o.stock_session_id IN ? AND o.status = ? AND oi.deleted_at IS NULL
		GROUP BY o.stock_session_id, oi.item_id, COALESCE(oi.variant_id, ''), COALESCE(oi.variant_name, '')
		ORDER BY variant_name ASC, variant_id ASC`, sessionIDs, "COMPLETED").Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("load sold quantities: %w", err)
	}
	sold := make(map[string][]SoldVariant, len(rows))
	for _, r := range rows {
		key := r.StockSessionID + "|" + r.ItemID
		sold[key] = append(sold[key], SoldVariant{VariantID: r.VariantID, VariantName: r.VariantName, Qty: r.Qty})
	}
	return sold, nil
}

func (r *repository) List(ctx context.Context, p ListParams) ([]Row, int64, error) {
	q := r.sessions(r.db.WithContext(ctx)).Where("stock_session.organization_id = ?", p.OrganizationID)
	if p.DriverID != "" {
		q = q.Where("stock_session.driver_id = ?", p.DriverID)
	}
	if p.Status != "" {
		q = q.Where("stock_session.status = ?", p.Status)
	}
	if p.From != nil {
		q = q.Where("stock_session.session_date >= ?", *p.From)
	}
	if p.To != nil {
		q = q.Where("stock_session.session_date <= ?", *p.To)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("count stock sessions: %w", err)
	}
	var rows []Row
	err := q.Order("stock_session.session_date DESC, stock_session.opened_at DESC, stock_session.id DESC").
		Limit(p.Limit).Offset(p.Offset).Scan(&rows).Error
	if err != nil {
		return nil, 0, fmt.Errorf("list stock sessions: %w", err)
	}
	if err := attachItems(r.db.WithContext(ctx), rows); err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

func (r *repository) Get(ctx context.Context, organizationID, id string) (Row, error) {
	var rows []Row
	err := r.sessions(r.db.WithContext(ctx)).
		Where("stock_session.organization_id = ? AND stock_session.id = ?", organizationID, id).Scan(&rows).Error
	if err != nil {
		return Row{}, fmt.Errorf("get stock session: %w", err)
	}
	if len(rows) == 0 {
		return Row{}, ErrNotFound
	}
	if err := attachItems(r.db.WithContext(ctx), rows); err != nil {
		return Row{}, err
	}
	return rows[0], nil
}

func (r *repository) Timezone(ctx context.Context, organizationID string) (string, error) {
	var tz []string
	err := r.db.WithContext(ctx).Table("organization").Where("id = ? AND deleted_at IS NULL", organizationID).
		Pluck("COALESCE(timezone, '')", &tz).Error
	if err != nil {
		return "", fmt.Errorf("get time zone: %w", err)
	}
	if len(tz) == 0 {
		return "", database.ErrOrganizationNotFound
	}
	return tz[0], nil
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

func (r *repository) ItemRefs(ctx context.Context, organizationID string, ids []string) ([]ItemRef, error) {
	var refs []ItemRef
	err := r.db.WithContext(ctx).Table("item").
		Select("id, name, COALESCE(price, 0) AS price, COALESCE(cost_price, 0) AS cost_price, COALESCE(commission, 0) AS commission, COALESCE(is_active, false) AS is_active").
		Where("organization_id = ? AND id IN ? AND deleted_at IS NULL", organizationID, ids).Scan(&refs).Error
	if err != nil {
		return nil, fmt.Errorf("load items: %w", err)
	}
	return refs, nil
}

func (r *repository) Create(ctx context.Context, s StockSession, items []Item) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := database.LockOrganization(tx, s.OrganizationID); err != nil {
			return err
		}
		var open int64
		err := tx.Model(&StockSession{}).
			Where("organization_id = ? AND driver_id = ? AND status = ?", s.OrganizationID, s.DriverID, StatusOpen).
			Count(&open).Error
		if err != nil {
			return fmt.Errorf("check open session: %w", err)
		}
		if open > 0 {
			return ErrOpenExists
		}
		if err := tx.Create(&s).Error; err != nil {
			return fmt.Errorf("create stock session: %w", err)
		}
		if err := tx.Create(&items).Error; err != nil {
			return fmt.Errorf("create stock session items: %w", err)
		}
		return nil
	})
}

// lockOpen locks the organization and loads the session, failing with ErrNotFound / ErrNotOpen.
func lockOpen(tx *gorm.DB, organizationID, id string) (StockSession, error) {
	if err := database.LockOrganization(tx, organizationID); err != nil {
		return StockSession{}, err
	}
	var s StockSession
	err := tx.Where("organization_id = ? AND id = ?", organizationID, id).Take(&s).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return StockSession{}, ErrNotFound
	}
	if err != nil {
		return StockSession{}, fmt.Errorf("load stock session: %w", err)
	}
	if s.Status != StatusOpen {
		return StockSession{}, ErrNotOpen
	}
	return s, nil
}

func (r *repository) Update(ctx context.Context, organizationID, id string, notes *string, items []Item, now time.Time) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if _, err := lockOpen(tx, organizationID, id); err != nil {
			return err
		}
		fields := map[string]any{"updated_at": now}
		if notes != nil {
			fields["notes"] = *notes
		}
		if err := tx.Model(&StockSession{}).Where("id = ?", id).Updates(fields).Error; err != nil {
			return fmt.Errorf("update stock session: %w", err)
		}
		if items == nil {
			return nil
		}
		// Replace the carried lines: the old ones are soft-deleted, the new ones inserted.
		gone := map[string]any{"deleted_at": now, "updated_at": now}
		if err := tx.Model(&Item{}).Where("stock_session_id = ?", id).Updates(gone).Error; err != nil {
			return fmt.Errorf("replace stock session items: %w", err)
		}
		if len(items) > 0 {
			if err := tx.Create(&items).Error; err != nil {
				return fmt.Errorf("create stock session items: %w", err)
			}
		}
		return nil
	})
}

func (r *repository) Close(ctx context.Context, organizationID, id string, returns map[string]int, notes *string, reported *int64, now time.Time) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if _, err := lockOpen(tx, organizationID, id); err != nil {
			return err
		}
		var items []Item
		if err := tx.Where("stock_session_id = ?", id).Find(&items).Error; err != nil {
			return fmt.Errorf("load stock session items: %w", err)
		}
		for _, it := range items {
			qty := returns[it.ItemID]
			if qty > it.OutQty {
				return ErrReturnExceeds
			}
			if err := tx.Model(&Item{}).Where("id = ?", it.ID).
				Updates(map[string]any{"return_qty": qty, "updated_at": now}).Error; err != nil {
				return fmt.Errorf("record returned quantity: %w", err)
			}
		}
		fields := map[string]any{"status": StatusClosed, "closed_at": now, "updated_at": now}
		if notes != nil {
			fields["notes"] = *notes
		}
		if reported != nil {
			fields["reported_amount"] = *reported
		}
		if err := tx.Model(&StockSession{}).Where("id = ?", id).Updates(fields).Error; err != nil {
			return fmt.Errorf("close stock session: %w", err)
		}
		return nil
	})
}
