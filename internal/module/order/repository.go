package order

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"

	"github.com/raymondsugiarto/point-of-sale-api/internal/database"
)

// Repository-level sentinel errors. The service translates these into apperror values.
var (
	ErrNotFound        = errors.New("order not found")
	ErrSessionNotFound = errors.New("stock session not found")
	ErrSessionClosed   = errors.New("stock session is not open")
	ErrNotPending      = errors.New("order is not waiting for pickup")
	ErrNoOpenSession   = errors.New("the driver has no open stock session")
)

// Repository is defined where it is consumed (here, by Service). Every method is scoped to one
// organization and ignores soft-deleted rows.
type Repository interface {
	List(ctx context.Context, p ListParams) ([]Row, int64, error)
	Get(ctx context.Context, organizationID, id string) (Row, error)
	// ItemRefs returns the live catalogue entries among ids.
	ItemRefs(ctx context.Context, organizationID string, ids []string) ([]ItemRef, error)
	// ItemVariants returns the active variants each of the items is sold in.
	ItemVariants(ctx context.Context, organizationID string, itemIDs []string) ([]VariantRef, error)
	// Pickup hands a PENDING customer order over: it becomes COMPLETED in the driver's open stock
	// session, is paid, and its points are credited to the customer (point_mutation EARN), all in one
	// transaction. ErrNotFound, ErrNotPending, ErrNoOpenSession.
	Pickup(ctx context.Context, in PickupInput) (Order, error)
	// Session returns a stock session by id; ErrSessionNotFound when missing.
	Session(ctx context.Context, organizationID, id string) (SessionRef, error)
	// OpenSessionOf returns the driver's open stock session; ErrSessionNotFound when there is none.
	OpenSessionOf(ctx context.Context, organizationID, driverID string) (SessionRef, error)
	// CreatePending inserts a customer's order with its lines (no payment, no stock session). It
	// numbers the order as codePrefix + a 4-digit sequence per organization.
	CreatePending(ctx context.Context, o Order, items []Item, codePrefix string) (Order, error)
	// Create inserts the order with its lines and payment. It numbers the order as codePrefix + a
	// 4-digit sequence per organization, and re-checks that the session is still open
	// (ErrSessionClosed) inside the same transaction.
	Create(ctx context.Context, o Order, items []Item, p Payment, codePrefix string) (Order, error)
}

type repository struct{ db *gorm.DB }

// NewRepository wires the GORM-backed Repository.
func NewRepository(db *gorm.DB) Repository { return &repository{db: db} }

func (r *repository) orders(tx *gorm.DB) *gorm.DB {
	return tx.Table(`"order"`).
		Joins(`LEFT JOIN "user" d ON d.id = "order".driver_id`).
		Joins(`LEFT JOIN order_payment p ON p.order_id = "order".id AND p.deleted_at IS NULL`).
		Joins(`LEFT JOIN customer c ON c.id = "order".customer_id AND c.deleted_at IS NULL`).
		Joins(`LEFT JOIN "user" cu ON cu.id = c.user_id AND cu.deleted_at IS NULL`).
		Select(`"order".*, COALESCE(d.full_name, '') AS driver_name, COALESCE(cu.full_name, '') AS customer_name,
			COALESCE(cu.phone_number, '') AS customer_phone, COALESCE(p.method, '') AS payment_method`).
		Where(`"order".deleted_at IS NULL`)
}

// attachItems loads the lines of the given orders in one query.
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
	if err := tx.Where("order_id IN ?", ids).Order("item_name ASC, id ASC").Find(&items).Error; err != nil {
		return fmt.Errorf("load order items: %w", err)
	}
	for _, it := range items {
		i := index[it.OrderID]
		rows[i].Items = append(rows[i].Items, it)
	}
	return nil
}

func (r *repository) List(ctx context.Context, p ListParams) ([]Row, int64, error) {
	q := r.orders(r.db.WithContext(ctx)).Where(`"order".organization_id = ?`, p.OrganizationID)
	if p.DriverID != "" {
		q = q.Where(`"order".driver_id = ?`, p.DriverID)
	}
	if p.StockSessionID != "" {
		q = q.Where(`"order".stock_session_id = ?`, p.StockSessionID)
	}
	if p.CustomerID != "" {
		q = q.Where(`"order".customer_id = ?`, p.CustomerID)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("count orders: %w", err)
	}
	var rows []Row
	err := q.Order(`"order".ordered_at DESC, "order".id DESC`).Limit(p.Limit).Offset(p.Offset).Scan(&rows).Error
	if err != nil {
		return nil, 0, fmt.Errorf("list orders: %w", err)
	}
	if err := attachItems(r.db.WithContext(ctx), rows); err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

func (r *repository) Get(ctx context.Context, organizationID, id string) (Row, error) {
	var rows []Row
	err := r.orders(r.db.WithContext(ctx)).
		Where(`"order".organization_id = ? AND "order".id = ?`, organizationID, id).Scan(&rows).Error
	if err != nil {
		return Row{}, fmt.Errorf("get order: %w", err)
	}
	if len(rows) == 0 {
		return Row{}, ErrNotFound
	}
	if err := attachItems(r.db.WithContext(ctx), rows); err != nil {
		return Row{}, err
	}
	return rows[0], nil
}

func (r *repository) ItemRefs(ctx context.Context, organizationID string, ids []string) ([]ItemRef, error) {
	var refs []ItemRef
	err := r.db.WithContext(ctx).Table("item").
		Select("id, name, COALESCE(price, 0) AS price, COALESCE(cost_price, 0) AS cost_price, COALESCE(commission, 0) AS commission, COALESCE(points_earned, 0) AS points_earned, COALESCE(is_active, false) AS is_active").
		Where("organization_id = ? AND id IN ? AND deleted_at IS NULL", organizationID, ids).Scan(&refs).Error
	if err != nil {
		return nil, fmt.Errorf("load items: %w", err)
	}
	return refs, nil
}

func (r *repository) ItemVariants(ctx context.Context, organizationID string, itemIDs []string) ([]VariantRef, error) {
	var refs []VariantRef
	err := r.db.WithContext(ctx).Table("item_variant iv").
		Joins("JOIN variant v ON v.id = iv.variant_id AND v.deleted_at IS NULL").
		Select("iv.item_id, v.id, v.name, COALESCE(iv.extra_price, 0) AS extra_price, iv.commission").
		Where("iv.organization_id = ? AND iv.item_id IN ? AND iv.deleted_at IS NULL AND v.is_active = ?", organizationID, itemIDs, true).
		Scan(&refs).Error
	if err != nil {
		return nil, fmt.Errorf("load item variants: %w", err)
	}
	return refs, nil
}

func (r *repository) sessionRefs(tx *gorm.DB, organizationID string) *gorm.DB {
	return tx.Table("stock_session").Select("id, driver_id, session_date, status").
		Where("organization_id = ? AND deleted_at IS NULL", organizationID)
}

func (r *repository) Session(ctx context.Context, organizationID, id string) (SessionRef, error) {
	var refs []SessionRef
	if err := r.sessionRefs(r.db.WithContext(ctx), organizationID).Where("id = ?", id).Scan(&refs).Error; err != nil {
		return SessionRef{}, fmt.Errorf("get stock session: %w", err)
	}
	if len(refs) == 0 {
		return SessionRef{}, ErrSessionNotFound
	}
	return refs[0], nil
}

func (r *repository) OpenSessionOf(ctx context.Context, organizationID, driverID string) (SessionRef, error) {
	var refs []SessionRef
	err := r.sessionRefs(r.db.WithContext(ctx), organizationID).
		Where("driver_id = ? AND status = ?", driverID, StatusOpen).Order("opened_at DESC").Limit(1).Scan(&refs).Error
	if err != nil {
		return SessionRef{}, fmt.Errorf("get open stock session: %w", err)
	}
	if len(refs) == 0 {
		return SessionRef{}, ErrSessionNotFound
	}
	return refs[0], nil
}

func (r *repository) Create(ctx context.Context, o Order, items []Item, p Payment, codePrefix string) (Order, error) {
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := database.LockOrganization(tx, o.OrganizationID); err != nil {
			return err
		}
		if o.StockSessionID != "" { // a cashier sale has no session
			var open int64
			err := tx.Table("stock_session").
				Where("organization_id = ? AND id = ? AND status = ? AND deleted_at IS NULL", o.OrganizationID, o.StockSessionID, StatusOpen).
				Count(&open).Error
			if err != nil {
				return fmt.Errorf("check stock session: %w", err)
			}
			if open == 0 {
				return ErrSessionClosed
			}
		}
		// The organization lock serializes writers, so counting the day's codes is race-free.
		var issued int64
		err := tx.Model(&Order{}).Where("organization_id = ? AND code LIKE ?", o.OrganizationID, codePrefix+"%").Count(&issued).Error
		if err != nil {
			return fmt.Errorf("number order: %w", err)
		}
		o.Code = fmt.Sprintf("%s%04d", codePrefix, issued+1)
		p.OrderID = o.ID
		for i := range items {
			items[i].OrderID = o.ID
		}
		if err := tx.Create(&o).Error; err != nil {
			return fmt.Errorf("create order: %w", err)
		}
		if err := tx.Create(&items).Error; err != nil {
			return fmt.Errorf("create order items: %w", err)
		}
		if err := tx.Create(&p).Error; err != nil {
			return fmt.Errorf("create order payment: %w", err)
		}
		return nil
	})
	if err != nil {
		return Order{}, err
	}
	return o, nil
}

func (r *repository) CreatePending(ctx context.Context, o Order, items []Item, codePrefix string) (Order, error) {
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := database.LockOrganization(tx, o.OrganizationID); err != nil {
			return err
		}
		var issued int64
		err := tx.Model(&Order{}).Where("organization_id = ? AND code LIKE ?", o.OrganizationID, codePrefix+"%").Count(&issued).Error
		if err != nil {
			return fmt.Errorf("number order: %w", err)
		}
		o.Code = fmt.Sprintf("%s%04d", codePrefix, issued+1)
		for i := range items {
			items[i].OrderID = o.ID
		}
		if err := tx.Create(&o).Error; err != nil {
			return fmt.Errorf("create order: %w", err)
		}
		if err := tx.Create(&items).Error; err != nil {
			return fmt.Errorf("create order items: %w", err)
		}
		return nil
	})
	if err != nil {
		return Order{}, err
	}
	return o, nil
}
