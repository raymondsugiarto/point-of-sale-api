package order

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/raymondsugiarto/point-of-sale-api/internal/apperror"
	"github.com/raymondsugiarto/point-of-sale-api/internal/database"
)

// PickupInput is everything Repository.Pickup needs; the service mints the ids and the clock.
type PickupInput struct {
	OrganizationID string
	OrderID        string
	Method         string
	PaymentID      string
	MutationID     string
	Now            time.Time
}

// Pickup hands a customer's order over: it becomes COMPLETED and counts as sold in the driver's open
// stock session, the customer's payment is recorded, and the points its lines earn are credited to
// the customer. A driver can only hand over their own orders.
func (s *Service) Pickup(ctx context.Context, c Caller, id string, in PickupOrderInput) (OrderOutput, error) {
	row, err := s.repo.Get(ctx, c.OrganizationID, id)
	if err != nil {
		return OrderOutput{}, mapRepoErr(err)
	}
	if !c.CanAll && row.DriverID != c.UserID {
		return OrderOutput{}, apperror.NotFound("order not found")
	}
	_, err = s.repo.Pickup(ctx, PickupInput{
		OrganizationID: c.OrganizationID, OrderID: id, Method: in.PaymentMethod,
		PaymentID: uuid.NewString(), MutationID: uuid.NewString(), Now: s.now(),
	})
	if err != nil {
		return OrderOutput{}, mapRepoErr(err)
	}
	return s.Get(ctx, c, id)
}

func (r *repository) Pickup(ctx context.Context, in PickupInput) (Order, error) {
	var o Order
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := database.LockOrganization(tx, in.OrganizationID); err != nil {
			return err
		}
		err := tx.Where("organization_id = ? AND id = ?", in.OrganizationID, in.OrderID).Take(&o).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("load order: %w", err)
		}
		if o.Source != SourceCustomer || o.Status != StatusPending {
			return ErrNotPending
		}
		var sessions []SessionRef
		err = r.sessionRefs(tx, in.OrganizationID).
			Where("driver_id = ? AND status = ?", o.DriverID, StatusOpen).Order("opened_at DESC").Limit(1).Scan(&sessions).Error
		if err != nil {
			return fmt.Errorf("find open stock session: %w", err)
		}
		if len(sessions) == 0 {
			return ErrNoOpenSession
		}

		o.Status, o.StockSessionID, o.PickedUpAt, o.UpdatedAt = StatusCompleted, sessions[0].ID, &in.Now, &in.Now
		err = tx.Model(&Order{}).Where("id = ?", o.ID).Updates(map[string]any{
			"status": o.Status, "stock_session_id": o.StockSessionID, "picked_up_at": in.Now, "updated_at": in.Now,
		}).Error
		if err != nil {
			return fmt.Errorf("complete order: %w", err)
		}
		pay := Payment{
			ID: in.PaymentID, OrganizationID: in.OrganizationID, OrderID: o.ID, Method: in.Method,
			Amount: o.TotalAmount, PaidAt: &in.Now, CreatedAt: &in.Now, UpdatedAt: &in.Now,
		}
		if err := tx.Create(&pay).Error; err != nil {
			return fmt.Errorf("create order payment: %w", err)
		}
		if o.CustomerID == nil || o.TotalPoints <= 0 {
			return nil
		}

		// Credit the customer's points. The organization lock serializes every balance change.
		var bal struct{ PointsBalance int64 }
		err = tx.Table("customer").Select("COALESCE(points_balance, 0) AS points_balance").
			Where("organization_id = ? AND id = ? AND deleted_at IS NULL", in.OrganizationID, *o.CustomerID).
			Take(&bal).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil // the customer is gone: the sale stands, there is nobody to credit
		}
		if err != nil {
			return fmt.Errorf("load customer: %w", err)
		}
		after := bal.PointsBalance + o.TotalPoints
		err = tx.Table("customer").Where("id = ?", *o.CustomerID).
			Updates(map[string]any{"points_balance": after, "updated_at": in.Now}).Error
		if err != nil {
			return fmt.Errorf("credit points: %w", err)
		}
		err = tx.Table("point_mutation").Create(map[string]any{
			"id": in.MutationID, "organization_id": in.OrganizationID, "customer_id": *o.CustomerID,
			"type": "EARN", "points": o.TotalPoints, "balance_after": after, "ref_type": "order", "ref_id": o.ID,
			"note": o.Code, "created_at": in.Now, "updated_at": in.Now,
		}).Error
		if err != nil {
			return fmt.Errorf("create point mutation: %w", err)
		}
		return nil
	})
	if err != nil {
		return Order{}, err
	}
	return o, nil
}
