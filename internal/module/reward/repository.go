package reward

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
	ErrNotFound           = errors.New("reward not found")
	ErrNameTaken          = errors.New("reward name already used")
	ErrItemNotFound       = errors.New("item not found")
	ErrInactive           = errors.New("reward is not active")
	ErrOutOfStock         = errors.New("reward is out of stock")
	ErrInsufficientPoints = errors.New("not enough points")
	ErrCustomerNotFound   = errors.New("customer not found")
)

// Repository is defined where it is consumed (here, by Service). Every method is scoped to one
// organization and ignores soft-deleted rows.
type Repository interface {
	List(ctx context.Context, p ListParams) ([]Row, int64, error)
	Get(ctx context.Context, organizationID, id string) (Row, error)
	// Create inserts the reward; ErrNameTaken, ErrItemNotFound.
	Create(ctx context.Context, rw Reward) error
	// Update saves the reward (name, description, item, cost, stock, active flag).
	Update(ctx context.Context, rw Reward) error
	Delete(ctx context.Context, organizationID, id string, now time.Time) error
	// Redeem spends the customer's points on the reward in one transaction and records the
	// redemption and the point mutation. ErrNotFound, ErrInactive, ErrOutOfStock,
	// ErrInsufficientPoints, ErrCustomerNotFound.
	Redeem(ctx context.Context, in RedeemInput) (RedemptionRow, error)
	// ListRedemptions returns one page of redemptions, newest first.
	ListRedemptions(ctx context.Context, p RedemptionParams) ([]RedemptionRow, int64, error)
}

type repository struct{ db *gorm.DB }

// NewRepository wires the GORM-backed Repository.
func NewRepository(db *gorm.DB) Repository { return &repository{db: db} }

func rows(tx *gorm.DB) *gorm.DB {
	return tx.Table("reward").
		Joins("LEFT JOIN item i ON i.id = reward.item_id AND i.deleted_at IS NULL").
		Select("reward.*, COALESCE(i.name, '') AS item_name").
		Where("reward.deleted_at IS NULL")
}

func (r *repository) List(ctx context.Context, p ListParams) ([]Row, int64, error) {
	q := rows(r.db.WithContext(ctx)).Where("reward.organization_id = ?", p.OrganizationID)
	if s := strings.ToLower(p.Search); s != "" {
		q = q.Where("LOWER(reward.name) LIKE ?", "%"+s+"%")
	}
	if p.IsActive != nil {
		q = q.Where("reward.is_active = ?", *p.IsActive)
	}
	if p.Redeemable {
		q = q.Where("reward.is_active = ? AND (reward.stock IS NULL OR reward.stock > 0)", true)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("count rewards: %w", err)
	}
	var out []Row
	if err := q.Order("reward.points_cost ASC, reward.name ASC, reward.id ASC").
		Limit(p.Limit).Offset(p.Offset).Scan(&out).Error; err != nil {
		return nil, 0, fmt.Errorf("list rewards: %w", err)
	}
	return out, total, nil
}

func (r *repository) Get(ctx context.Context, organizationID, id string) (Row, error) {
	var out []Row
	err := rows(r.db.WithContext(ctx)).Where("reward.organization_id = ? AND reward.id = ?", organizationID, id).Scan(&out).Error
	if err != nil {
		return Row{}, fmt.Errorf("get reward: %w", err)
	}
	if len(out) == 0 {
		return Row{}, ErrNotFound
	}
	return out[0], nil
}

// checkRules enforces, inside the write transaction, what the database does not: the name is unused
// in the organization and the item (when given) exists.
func checkRules(tx *gorm.DB, rw Reward) error {
	var n int64
	q := tx.Model(&Reward{}).Where("organization_id = ? AND LOWER(name) = LOWER(?)", rw.OrganizationID, rw.Name)
	if rw.ID != "" {
		q = q.Where("id <> ?", rw.ID)
	}
	if err := q.Count(&n).Error; err != nil {
		return fmt.Errorf("check reward name: %w", err)
	}
	if n > 0 {
		return ErrNameTaken
	}
	if rw.ItemID != "" {
		err := tx.Table("item").Where("organization_id = ? AND id = ? AND deleted_at IS NULL", rw.OrganizationID, rw.ItemID).
			Count(&n).Error
		if err != nil {
			return fmt.Errorf("check reward item: %w", err)
		}
		if n == 0 {
			return ErrItemNotFound
		}
	}
	return nil
}

func (r *repository) Create(ctx context.Context, rw Reward) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := database.LockOrganization(tx, rw.OrganizationID); err != nil {
			return err
		}
		if err := checkRules(tx, rw); err != nil {
			return err
		}
		if err := tx.Create(&rw).Error; err != nil {
			return fmt.Errorf("create reward: %w", err)
		}
		return nil
	})
}

func (r *repository) Update(ctx context.Context, rw Reward) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := database.LockOrganization(tx, rw.OrganizationID); err != nil {
			return err
		}
		if err := checkRules(tx, rw); err != nil {
			return err
		}
		res := tx.Model(&Reward{}).Where("organization_id = ? AND id = ?", rw.OrganizationID, rw.ID).Updates(map[string]any{
			"name": rw.Name, "description": rw.Description, "item_id": rw.ItemID, "item_qty": rw.ItemQty,
			"points_cost": rw.PointsCost, "stock": rw.Stock, "is_active": rw.IsActive, "updated_at": rw.UpdatedAt,
		})
		if res.Error != nil {
			return fmt.Errorf("update reward: %w", res.Error)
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
		res := tx.Model(&Reward{}).Where("organization_id = ? AND id = ?", organizationID, id).
			Updates(map[string]any{"deleted_at": now, "updated_at": now})
		if res.Error != nil {
			return fmt.Errorf("delete reward: %w", res.Error)
		}
		if res.RowsAffected == 0 {
			return ErrNotFound
		}
		return nil
	})
}
