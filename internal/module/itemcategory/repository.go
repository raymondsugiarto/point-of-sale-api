package itemcategory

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
	ErrNotFound  = errors.New("item category not found")
	ErrNameTaken = errors.New("item category name already used")
	ErrInUse     = errors.New("item category still has items")
)

// Repository is defined where it is consumed (here, by Service). Every method is scoped to one
// organization and ignores soft-deleted rows.
type Repository interface {
	List(ctx context.Context, p ListParams) ([]ItemCategory, int64, error)
	Get(ctx context.Context, organizationID, id string) (ItemCategory, error)
	Create(ctx context.Context, c ItemCategory) error
	Update(ctx context.Context, c ItemCategory) error
	// Delete soft-deletes the category; ErrInUse while live items still reference it.
	Delete(ctx context.Context, organizationID, id string, now time.Time) error
}

type repository struct{ db *gorm.DB }

// NewRepository wires the GORM-backed Repository.
func NewRepository(db *gorm.DB) Repository { return &repository{db: db} }

func (r *repository) List(ctx context.Context, p ListParams) ([]ItemCategory, int64, error) {
	q := r.db.WithContext(ctx).Model(&ItemCategory{}).Where("organization_id = ?", p.OrganizationID)
	if s := strings.ToLower(p.Search); s != "" {
		q = q.Where("LOWER(name) LIKE ?", "%"+s+"%")
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("count item categories: %w", err)
	}
	var rows []ItemCategory
	if err := q.Order("name ASC, id ASC").Limit(p.Limit).Offset(p.Offset).Find(&rows).Error; err != nil {
		return nil, 0, fmt.Errorf("list item categories: %w", err)
	}
	return rows, total, nil
}

func (r *repository) Get(ctx context.Context, organizationID, id string) (ItemCategory, error) {
	var c ItemCategory
	err := r.db.WithContext(ctx).Where("organization_id = ? AND id = ?", organizationID, id).Take(&c).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ItemCategory{}, ErrNotFound
	}
	if err != nil {
		return ItemCategory{}, fmt.Errorf("get item category: %w", err)
	}
	return c, nil
}

// nameTaken reports whether another live category of the organization has the name.
func nameTaken(tx *gorm.DB, organizationID, name, exceptID string) (bool, error) {
	q := tx.Model(&ItemCategory{}).Where("organization_id = ? AND LOWER(name) = LOWER(?)", organizationID, name)
	if exceptID != "" {
		q = q.Where("id <> ?", exceptID)
	}
	var n int64
	if err := q.Count(&n).Error; err != nil {
		return false, fmt.Errorf("check item category name: %w", err)
	}
	return n > 0, nil
}

func (r *repository) Create(ctx context.Context, c ItemCategory) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := database.LockOrganization(tx, c.OrganizationID); err != nil {
			return err
		}
		if taken, err := nameTaken(tx, c.OrganizationID, c.Name, ""); err != nil {
			return err
		} else if taken {
			return ErrNameTaken
		}
		if err := tx.Create(&c).Error; err != nil {
			return fmt.Errorf("create item category: %w", err)
		}
		return nil
	})
}

func (r *repository) Update(ctx context.Context, c ItemCategory) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := database.LockOrganization(tx, c.OrganizationID); err != nil {
			return err
		}
		if taken, err := nameTaken(tx, c.OrganizationID, c.Name, c.ID); err != nil {
			return err
		} else if taken {
			return ErrNameTaken
		}
		res := tx.Model(&ItemCategory{}).Where("organization_id = ? AND id = ?", c.OrganizationID, c.ID).
			Updates(map[string]any{"name": c.Name, "updated_at": c.UpdatedAt})
		if res.Error != nil {
			return fmt.Errorf("update item category: %w", res.Error)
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
		err := tx.Table("item").Where("organization_id = ? AND category_id = ? AND deleted_at IS NULL", organizationID, id).
			Count(&used).Error
		if err != nil {
			return fmt.Errorf("count items of category: %w", err)
		}
		if used > 0 {
			return ErrInUse
		}
		res := tx.Model(&ItemCategory{}).Where("organization_id = ? AND id = ?", organizationID, id).
			Updates(map[string]any{"deleted_at": now, "updated_at": now})
		if res.Error != nil {
			return fmt.Errorf("delete item category: %w", res.Error)
		}
		if res.RowsAffected == 0 {
			return ErrNotFound
		}
		return nil
	})
}
