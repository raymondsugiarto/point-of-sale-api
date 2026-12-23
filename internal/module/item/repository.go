package item

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/raymondsugiarto/point-of-sale-api/internal/database"
	"github.com/raymondsugiarto/point-of-sale-api/internal/module/activitylog"
)

// Repository-level sentinel errors. The service translates these into apperror values.
var (
	ErrNotFound         = errors.New("item not found")
	ErrCodeTaken        = errors.New("item code already used")
	ErrCategoryNotFound = errors.New("item category not found")
	ErrParentInvalid    = errors.New("parent must be a top-level item of this organization")
	ErrHasVariants      = errors.New("item still has variants")
	ErrVariantNotFound  = errors.New("variant not found")
)

// Repository is defined where it is consumed (here, by Service). Every method is scoped to one
// organization and ignores soft-deleted rows. Writes also store the audit entry in the same
// transaction.
type Repository interface {
	List(ctx context.Context, p ListParams) ([]Row, int64, error)
	Get(ctx context.Context, organizationID, id string) (Row, error)
	// Create inserts the item and links it to variants (ErrVariantNotFound unless all are variants
	// of the organization).
	Create(ctx context.Context, it Item, variants []ItemVariantInput, entry activitylog.Entry) error
	// Update saves the item; non-nil variants replace its variants and surcharges (empty = none).
	Update(ctx context.Context, it Item, variants []ItemVariantInput, entry activitylog.Entry) error
	// Delete soft-deletes the item; ErrHasVariants while live variants still point at it.
	Delete(ctx context.Context, organizationID, id string, now time.Time) error
	// Reorder numbers the listed items 1..n in that order and the organization's other items after
	// them, keeping their current order; it returns the resulting order of every item.
	// ErrNotFound unless every id is a live item of the organization.
	Reorder(ctx context.Context, organizationID string, ids []string, now time.Time) ([]string, error)
}

type repository struct{ db *gorm.DB }

// NewRepository wires the GORM-backed Repository.
func NewRepository(db *gorm.DB) Repository { return &repository{db: db} }

func rows(tx *gorm.DB) *gorm.DB {
	return tx.Table("item").
		Joins("LEFT JOIN item_category c ON c.id = item.category_id AND c.deleted_at IS NULL").
		Select("item.*, COALESCE(c.name, '') AS category_name").
		Where("item.deleted_at IS NULL")
}

func (r *repository) List(ctx context.Context, p ListParams) ([]Row, int64, error) {
	q := rows(r.db.WithContext(ctx)).Where("item.organization_id = ?", p.OrganizationID)
	if s := strings.ToLower(p.Search); s != "" {
		q = q.Where("(LOWER(item.name) LIKE ? OR LOWER(item.code) LIKE ?)", "%"+s+"%", "%"+s+"%")
	}
	if p.CategoryID != "" {
		q = q.Where("item.category_id = ?", p.CategoryID)
	}
	if p.IsActive != nil {
		q = q.Where("item.is_active = ?", *p.IsActive)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("count items: %w", err)
	}
	var out []Row
	if err := q.Order("item.sort_order ASC, item.name ASC, item.id ASC").Limit(p.Limit).Offset(p.Offset).Scan(&out).Error; err != nil {
		return nil, 0, fmt.Errorf("list items: %w", err)
	}
	if err := attachVariants(r.db.WithContext(ctx), out); err != nil {
		return nil, 0, err
	}
	return out, total, nil
}

func (r *repository) Get(ctx context.Context, organizationID, id string) (Row, error) {
	var out []Row
	err := rows(r.db.WithContext(ctx)).Where("item.organization_id = ? AND item.id = ?", organizationID, id).Scan(&out).Error
	if err != nil {
		return Row{}, fmt.Errorf("get item: %w", err)
	}
	if len(out) == 0 {
		return Row{}, ErrNotFound
	}
	if err := attachVariants(r.db.WithContext(ctx), out); err != nil {
		return Row{}, err
	}
	return out[0], nil
}

// attachVariants loads the variants of the given items in one query, by name.
func attachVariants(tx *gorm.DB, rows []Row) error {
	if len(rows) == 0 {
		return nil
	}
	ids := make([]string, 0, len(rows))
	index := make(map[string]int, len(rows))
	for i, row := range rows {
		ids = append(ids, row.ID)
		index[row.ID] = i
	}
	var links []struct {
		ItemID     string `gorm:"column:item_id"`
		ID         string `gorm:"column:id"`
		Name       string `gorm:"column:name"`
		IsActive   bool   `gorm:"column:is_active"`
		ExtraPrice int64  `gorm:"column:extra_price"`
		Commission *int64 `gorm:"column:commission"`
	}
	err := tx.Raw(`SELECT iv.item_id, v.id, v.name, COALESCE(v.is_active, false) AS is_active, COALESCE(iv.extra_price, 0) AS extra_price, iv.commission
		FROM item_variant iv
		JOIN variant v ON v.id = iv.variant_id AND v.deleted_at IS NULL
		WHERE iv.item_id IN ? AND iv.deleted_at IS NULL
		ORDER BY v.name ASC, v.id ASC`, ids).Scan(&links).Error
	if err != nil {
		return fmt.Errorf("load item variants: %w", err)
	}
	for _, l := range links {
		i := index[l.ItemID]
		rows[i].Variants = append(rows[i].Variants, VariantRef{ID: l.ID, Name: l.Name, IsActive: l.IsActive, ExtraPrice: l.ExtraPrice, Commission: l.Commission})
	}
	return nil
}

// syncVariants makes the item offer exactly wanted: links that are gone are soft-deleted, new ones
// created, and a kept link gets its new extra price. It returns the variants before and after,
// comma-joined ("Strawberry +3000"), for the audit log. Every wanted id must be a live variant of
// the organization (ErrVariantNotFound).
func syncVariants(tx *gorm.DB, it Item, wanted []ItemVariantInput, now time.Time) (before, after string, err error) {
	want := make(map[string]int64, len(wanted))
	wantComm := make(map[string]*int64, len(wanted))
	ids := make([]string, 0, len(wanted))
	for _, w := range wanted {
		want[w.VariantID] = w.ExtraPrice
		wantComm[w.VariantID] = w.Commission
		ids = append(ids, w.VariantID)
	}
	var found []VariantRef
	if len(ids) > 0 {
		err = tx.Table("variant").Select("id, name").
			Where("organization_id = ? AND id IN ? AND deleted_at IS NULL", it.OrganizationID, ids).
			Order("name ASC").Scan(&found).Error
		if err != nil {
			return "", "", fmt.Errorf("check variants: %w", err)
		}
		if len(found) != len(ids) {
			return "", "", ErrVariantNotFound
		}
	}
	var current []struct {
		LinkID     string `gorm:"column:link_id"`
		VariantID  string `gorm:"column:variant_id"`
		Name       string `gorm:"column:name"`
		ExtraPrice int64  `gorm:"column:extra_price"`
		Commission *int64 `gorm:"column:commission"`
	}
	err = tx.Raw(`SELECT iv.id AS link_id, iv.variant_id, COALESCE(v.name, '') AS name, COALESCE(iv.extra_price, 0) AS extra_price, iv.commission
		FROM item_variant iv LEFT JOIN variant v ON v.id = iv.variant_id AND v.deleted_at IS NULL
		WHERE iv.item_id = ? AND iv.deleted_at IS NULL ORDER BY v.name ASC`, it.ID).Scan(&current).Error
	if err != nil {
		return "", "", fmt.Errorf("load item variants: %w", err)
	}
	have := make(map[string]bool, len(current))
	var beforeNames, afterNames []string
	for _, c := range current {
		have[c.VariantID] = true
		beforeNames = append(beforeNames, variantLabel(c.Name, c.ExtraPrice))
		extra, kept := want[c.VariantID]
		switch {
		case !kept:
			err = tx.Table("item_variant").Where("id = ?", c.LinkID).
				Updates(map[string]any{"deleted_at": now, "updated_at": now}).Error
		case extra != c.ExtraPrice || !sameCommission(wantComm[c.VariantID], c.Commission):
			err = tx.Table("item_variant").Where("id = ?", c.LinkID).
				Updates(map[string]any{"extra_price": extra, "commission": wantComm[c.VariantID], "updated_at": now}).Error
		}
		if err != nil {
			return "", "", fmt.Errorf("update variant link: %w", err)
		}
	}
	var links []ItemVariant
	for _, f := range found {
		afterNames = append(afterNames, variantLabel(f.Name, want[f.ID]))
		if !have[f.ID] {
			links = append(links, ItemVariant{
				ID: uuid.NewString(), OrganizationID: it.OrganizationID, ItemID: it.ID, VariantID: f.ID,
				ExtraPrice: want[f.ID], Commission: wantComm[f.ID], CreatedAt: &now, UpdatedAt: &now,
			})
		}
	}
	if len(links) > 0 {
		if err = tx.Create(&links).Error; err != nil {
			return "", "", fmt.Errorf("link variants: %w", err)
		}
	}
	return strings.Join(beforeNames, ", "), strings.Join(afterNames, ", "), nil
}

// variantLabel shows a variant with its surcharge for the audit log.
func variantLabel(name string, extra int64) string {
	if extra == 0 {
		return name
	}
	return fmt.Sprintf("%s +%d", name, extra)
}

// checkRules enforces, inside the write transaction, what the database does not: the code is
// unused in the organization, the category and parent exist, and variants stay one level deep.
func checkRules(tx *gorm.DB, it Item) error {
	var n int64
	if it.Code != "" {
		q := tx.Model(&Item{}).Where("organization_id = ? AND LOWER(code) = LOWER(?)", it.OrganizationID, it.Code)
		if it.ID != "" {
			q = q.Where("id <> ?", it.ID)
		}
		if err := q.Count(&n).Error; err != nil {
			return fmt.Errorf("check item code: %w", err)
		}
		if n > 0 {
			return ErrCodeTaken
		}
	}
	if it.CategoryID != "" {
		err := tx.Table("item_category").
			Where("organization_id = ? AND id = ? AND deleted_at IS NULL", it.OrganizationID, it.CategoryID).Count(&n).Error
		if err != nil {
			return fmt.Errorf("check item category: %w", err)
		}
		if n == 0 {
			return ErrCategoryNotFound
		}
	}
	if it.ParentID != "" {
		var parent Item
		err := tx.Where("organization_id = ? AND id = ?", it.OrganizationID, it.ParentID).Take(&parent).Error
		if errors.Is(err, gorm.ErrRecordNotFound) || parent.ParentID != "" || parent.ID == it.ID {
			return ErrParentInvalid
		}
		if err != nil {
			return fmt.Errorf("check parent item: %w", err)
		}
		// An item that has variants of its own cannot become a variant.
		if it.ID != "" {
			if err := tx.Model(&Item{}).Where("organization_id = ? AND parent_id = ?", it.OrganizationID, it.ID).
				Count(&n).Error; err != nil {
				return fmt.Errorf("check variants: %w", err)
			}
			if n > 0 {
				return ErrParentInvalid
			}
		}
	}
	return nil
}

func (r *repository) Create(ctx context.Context, it Item, variants []ItemVariantInput, entry activitylog.Entry) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := database.LockOrganization(tx, it.OrganizationID); err != nil {
			return err
		}
		if err := checkRules(tx, it); err != nil {
			return err
		}
		var last int
		if err := tx.Model(&Item{}).Where("organization_id = ? AND deleted_at IS NULL", it.OrganizationID).
			Select("COALESCE(MAX(sort_order), 0)").Scan(&last).Error; err != nil {
			return fmt.Errorf("next sort order: %w", err)
		}
		it.SortOrder = last + 1
		if err := tx.Create(&it).Error; err != nil {
			return fmt.Errorf("create item: %w", err)
		}
		if _, _, err := syncVariants(tx, it, variants, *it.CreatedAt); err != nil {
			return err
		}
		return activitylog.Insert(tx, &entry)
	})
}

func (r *repository) Update(ctx context.Context, it Item, variants []ItemVariantInput, entry activitylog.Entry) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := database.LockOrganization(tx, it.OrganizationID); err != nil {
			return err
		}
		if err := checkRules(tx, it); err != nil {
			return err
		}
		res := tx.Model(&Item{}).Where("organization_id = ? AND id = ?", it.OrganizationID, it.ID).Updates(map[string]any{
			"category_id": it.CategoryID, "parent_id": it.ParentID, "code": it.Code, "name": it.Name,
			"price": it.Price, "cost_price": it.CostPrice, "commission": it.Commission, "points_earned": it.PointsEarned,
			"is_active": it.IsActive, "updated_at": it.UpdatedAt,
		})
		if res.Error != nil {
			return fmt.Errorf("update item: %w", res.Error)
		}
		if res.RowsAffected == 0 {
			return ErrNotFound
		}
		if variants != nil {
			before, after, err := syncVariants(tx, it, variants, *it.UpdatedAt)
			if err != nil {
				return err
			}
			if before != after {
				entry.Changes = append(entry.Changes, activitylog.Change{Field: "variants", Before: before, After: after})
			}
		}
		return activitylog.Insert(tx, &entry)
	})
}

func (r *repository) Delete(ctx context.Context, organizationID, id string, now time.Time) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := database.LockOrganization(tx, organizationID); err != nil {
			return err
		}
		var variants int64
		if err := tx.Model(&Item{}).Where("organization_id = ? AND parent_id = ?", organizationID, id).
			Count(&variants).Error; err != nil {
			return fmt.Errorf("count variants: %w", err)
		}
		if variants > 0 {
			return ErrHasVariants
		}
		res := tx.Model(&Item{}).Where("organization_id = ? AND id = ?", organizationID, id).
			Updates(map[string]any{"deleted_at": now, "updated_at": now})
		if res.Error != nil {
			return fmt.Errorf("delete item: %w", res.Error)
		}
		if res.RowsAffected == 0 {
			return ErrNotFound
		}
		return nil
	})
}

func (r *repository) Reorder(ctx context.Context, organizationID string, ids []string, now time.Time) ([]string, error) {
	var final []string
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := database.LockOrganization(tx, organizationID); err != nil {
			return err
		}
		var cur []Item
		if err := tx.Select("id, sort_order").Where("organization_id = ? AND deleted_at IS NULL", organizationID).
			Order("sort_order ASC, name ASC, id ASC").Find(&cur).Error; err != nil {
			return fmt.Errorf("load items: %w", err)
		}
		pos := make(map[string]int, len(cur))
		for _, it := range cur {
			pos[it.ID] = it.SortOrder
		}
		listed := make(map[string]bool, len(ids))
		for _, id := range ids {
			if _, ok := pos[id]; !ok {
				return ErrNotFound
			}
			listed[id] = true
		}
		final = append(final[:0], ids...)
		for _, it := range cur {
			if !listed[it.ID] {
				final = append(final, it.ID)
			}
		}
		for i, id := range final {
			if pos[id] == i+1 {
				continue
			}
			err := tx.Model(&Item{}).Where("organization_id = ? AND id = ?", organizationID, id).
				Updates(map[string]any{"sort_order": i + 1, "updated_at": now}).Error
			if err != nil {
				return fmt.Errorf("reorder item: %w", err)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return final, nil
}

// sameCommission reports whether two optional variant commissions are equal.
func sameCommission(a, b *int64) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}
