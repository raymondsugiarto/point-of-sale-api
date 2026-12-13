package reward

import (
	"context"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"

	"github.com/raymondsugiarto/point-of-sale-api/internal/database"
)

// RedeemInput is everything Repository.Redeem needs; the service mints the ids and the clock.
type RedeemInput struct {
	OrganizationID string
	CustomerID     string
	RewardID       string
	RedemptionID   string
	MutationID     string
	Now            time.Time
}

// customerBalance reads the part of the `customer` table a redemption changes.
type customerBalance struct {
	ID            string `gorm:"column:id"`
	PointsBalance int64  `gorm:"column:points_balance"`
}

func (r *repository) Redeem(ctx context.Context, in RedeemInput) (RedemptionRow, error) {
	var out RedemptionRow
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// The organization lock serializes every redemption of one organization, so the balance
		// and stock checks below cannot race.
		if err := database.LockOrganization(tx, in.OrganizationID); err != nil {
			return err
		}
		var found []Row
		err := rows(tx).Where("reward.organization_id = ? AND reward.id = ?", in.OrganizationID, in.RewardID).Scan(&found).Error
		if err != nil {
			return fmt.Errorf("load reward: %w", err)
		}
		if len(found) == 0 {
			return ErrNotFound
		}
		rw := found[0]
		if !rw.IsActive {
			return ErrInactive
		}
		if rw.Stock != nil && *rw.Stock <= 0 {
			return ErrOutOfStock
		}

		var bal customerBalance
		err = tx.Table("customer").Select("id, COALESCE(points_balance, 0) AS points_balance").
			Where("organization_id = ? AND id = ? AND deleted_at IS NULL", in.OrganizationID, in.CustomerID).
			Take(&bal).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrCustomerNotFound
		}
		if err != nil {
			return fmt.Errorf("load customer: %w", err)
		}
		if bal.PointsBalance < rw.PointsCost {
			return ErrInsufficientPoints
		}
		after := bal.PointsBalance - rw.PointsCost

		if rw.Stock != nil {
			err = tx.Model(&Reward{}).Where("id = ?", rw.ID).
				Updates(map[string]any{"stock": *rw.Stock - 1, "updated_at": in.Now}).Error
			if err != nil {
				return fmt.Errorf("lower reward stock: %w", err)
			}
		}
		err = tx.Table("customer").Where("id = ?", in.CustomerID).
			Updates(map[string]any{"points_balance": after, "updated_at": in.Now}).Error
		if err != nil {
			return fmt.Errorf("spend points: %w", err)
		}

		prefix := "RDM-" + in.Now.Format("20060102") + "-"
		var issued int64
		if err := tx.Model(&Redemption{}).Where("organization_id = ? AND code LIKE ?", in.OrganizationID, prefix+"%").
			Count(&issued).Error; err != nil {
			return fmt.Errorf("number redemption: %w", err)
		}
		red := Redemption{
			ID: in.RedemptionID, OrganizationID: in.OrganizationID, Code: fmt.Sprintf("%s%04d", prefix, issued+1),
			CustomerID: in.CustomerID, RewardID: rw.ID, RewardName: rw.Name, ItemID: rw.ItemID, ItemName: rw.ItemName,
			ItemQty: rw.ItemQty, PointsSpent: rw.PointsCost, Status: StatusRedeemed, RedeemedAt: &in.Now,
			CreatedAt: &in.Now, UpdatedAt: &in.Now,
		}
		if err := tx.Create(&red).Error; err != nil {
			return fmt.Errorf("create redemption: %w", err)
		}
		mut := PointMutation{
			ID: in.MutationID, OrganizationID: in.OrganizationID, CustomerID: in.CustomerID, Type: TypeRedeem,
			Points: -rw.PointsCost, BalanceAfter: after, RefType: "reward_redemption", RefID: red.ID,
			Note: rw.Name, CreatedAt: &in.Now, UpdatedAt: &in.Now,
		}
		if err := tx.Create(&mut).Error; err != nil {
			return fmt.Errorf("create point mutation: %w", err)
		}
		out = RedemptionRow{Redemption: red, BalanceAfter: &after}
		return nil
	})
	if err != nil {
		return RedemptionRow{}, err
	}
	return out, nil
}

func (r *repository) ListRedemptions(ctx context.Context, p RedemptionParams) ([]RedemptionRow, int64, error) {
	q := r.db.WithContext(ctx).Table("reward_redemption rr").
		Joins("LEFT JOIN customer c ON c.id = rr.customer_id").
		Joins(`LEFT JOIN "user" u ON u.id = c.user_id`).
		Select(`rr.*, COALESCE(u.full_name, '') AS customer_name, COALESCE(u.phone_number, '') AS customer_phone`).
		Where("rr.organization_id = ? AND rr.deleted_at IS NULL", p.OrganizationID)
	if p.CustomerID != "" {
		q = q.Where("rr.customer_id = ?", p.CustomerID)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("count redemptions: %w", err)
	}
	var out []RedemptionRow
	if err := q.Order("rr.redeemed_at DESC, rr.id DESC").Limit(p.Limit).Offset(p.Offset).Scan(&out).Error; err != nil {
		return nil, 0, fmt.Errorf("list redemptions: %w", err)
	}
	return out, total, nil
}
