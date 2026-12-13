package variant

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/raymondsugiarto/point-of-sale-api/internal/database"
)

// Repository-level sentinel errors. The service translates these into apperror values.
var (
	ErrNotFound  = errors.New("variant not found")
	ErrNameTaken = errors.New("variant name already used")
	ErrInUse     = errors.New("variant still belongs to items")
)

// Repository is defined where it is consumed (here, by Service). Every method is scoped to one
// organization and ignores soft-deleted rows.
type Repository interface {
	List(ctx context.Context, p ListParams) ([]Variant, int64, error)
	Get(ctx context.Context, organizationID, id string) (Variant, error)
	Create(ctx context.Context, v Variant) error
	Update(ctx context.Context, v Variant) error
	// Delete soft-deletes the variant; ErrInUse while live items still offer it.
	Delete(ctx context.Context, organizationID, id string, now time.Time) error
}

type repository struct{ db *gorm.DB }

// NewRepository wires the GORM-backed Repository.
func NewRepository(db *gorm.DB) Repository { return &repository{db: db} }

func (r *repository) List(ctx context.Context, p ListParams) ([]Variant, int64, error) {
	q := r.db.WithContext(ctx).Model(&Variant{}).Where("organization_id = ?", p.OrganizationID)
	if s := strings.ToLower(p.Search); s != "" {
		q = q.Where("LOWER(name) LIKE ?", "%"+s+"%")
	}
	if p.IsActive != nil {
		q = q.Where("is_active = ?", *p.IsActive)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("count variants: %w", err)
	}
	var rows []Variant
	if err := q.Order("name ASC, id ASC").Limit(p.Limit).Offset(p.Offset).Find(&rows).Error; err != nil {
		return nil, 0, fmt.Errorf("list variants: %w", err)
	}
	return rows, total, nil
}

func (r *repository) Get(ctx context.Context, organizationID, id string) (Variant, error) {
	var v Variant
	err := r.db.WithContext(ctx).Where("organization_id = ? AND id = ?", organizationID, id).Take(&v).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return Variant{}, ErrNotFound
	}
	if err != nil {
		return Variant{}, fmt.Errorf("get variant: %w", err)
	}
	return v, nil
}

// nameTaken reports whether another live variant of the organization has the name.
func nameTaken(tx *gorm.DB, organizationID, name, exceptID string) (bool, error) {
	q := tx.Model(&Variant{}).Where("organization_id = ? AND LOWER(name) = LOWER(?)", organizationID, name)
	if exceptID != "" {
		q = q.Where("id <> ?", exceptID)
	}
	var n int64
	if err := q.Count(&n).Error; err != nil {
		return false, fmt.Errorf("check variant name: %w", err)
	}
	return n > 0, nil
}

func (r *repository) Create(ctx context.Context, v Variant) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := database.LockOrganization(tx, v.OrganizationID); err != nil {
			return err
		}
		if taken, err := nameTaken(tx, v.OrganizationID, v.Name, ""); err != nil {
			return err
		} else if taken {
			return ErrNameTaken
		}
		if err := tx.Create(&v).Error; err != nil {
			return fmt.Errorf("create variant: %w", err)
		}
		return nil
	})
}

func (r *repository) Update(ctx context.Context, v Variant) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := database.LockOrganization(tx, v.OrganizationID); err != nil {
			return err
		}
		if taken, err := nameTaken(tx, v.OrganizationID, v.Name, v.ID); err != nil {
			return err
		} else if taken {
			return ErrNameTaken
		}
		res := tx.Model(&Variant{}).Where("organization_id = ? AND id = ?", v.OrganizationID, v.ID).
			Updates(map[string]any{"name": v.Name, "is_active": v.IsActive, "updated_at": v.UpdatedAt})
		if res.Error != nil {
			return fmt.Errorf("update variant: %w", res.Error)
		}
		if res.RowsAffected == 0 {
			return ErrNotFound
		}
		return nil
	})
}

func (r *repository) Delete(ctx context.Context, organizationID, id string, now time.Time) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := database.LockOrganization(tx, organizationID); err != nil {
			return err
		}
		var used int64
		err := tx.Table("item_variant").
			Where("organization_id = ? AND variant_id = ? AND deleted_at IS NULL", organizationID, id).Count(&used).Error
		if err != nil {
			return fmt.Errorf("count items of variant: %w", err)
		}
		if used > 0 {
			return ErrInUse
		}
		res := tx.Model(&Variant{}).Where("organization_id = ? AND id = ?", organizationID, id).
			Updates(map[string]any{"deleted_at": now, "updated_at": now})
		if res.Error != nil {
			return fmt.Errorf("delete variant: %w", res.Error)
		}
		if res.RowsAffected == 0 {
			return ErrNotFound
		}
		return nil
	})
}
