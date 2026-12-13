package driver

import (
	"fmt"
	"time"

	"gorm.io/gorm"

	"context"

	"github.com/raymondsugiarto/point-of-sale-api/internal/database"
	"github.com/raymondsugiarto/point-of-sale-api/internal/module/access"
	"github.com/raymondsugiarto/point-of-sale-api/internal/module/activitylog"
	"github.com/raymondsugiarto/point-of-sale-api/internal/module/user"
)

// lockDriver locks the organization and loads the driver, failing with ErrNotFound.
func lockDriver(tx *gorm.DB, organizationID, userID string) (Row, error) {
	if err := database.LockOrganization(tx, organizationID); err != nil {
		return Row{}, err
	}
	return getRow(tx, organizationID, userID)
}

// ensureProfile returns the driver's profile row, creating it (active, with the given token) when
// the user holds the DRIVER role but has no profile yet.
func ensureProfile(tx *gorm.DB, organizationID, userID, profileID, token string, now time.Time) (Driver, error) {
	var p Driver
	err := tx.Where("user_id = ?", userID).Limit(1).Find(&p).Error
	if err != nil {
		return Driver{}, fmt.Errorf("load driver: %w", err)
	}
	if p.ID != "" {
		return p, nil
	}
	p = Driver{
		ID: profileID, OrganizationID: organizationID, UserID: userID, QRToken: token, QRRotatedAt: &now,
		IsActive: true, CreatedAt: &now, UpdatedAt: &now,
	}
	if err := tx.Create(&p).Error; err != nil {
		return Driver{}, fmt.Errorf("create driver: %w", err)
	}
	return p, nil
}

func (r *repository) Update(ctx context.Context, organizationID, userID string, c Changes, now time.Time) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if _, err := lockDriver(tx, organizationID, userID); err != nil {
			return err
		}
		if _, err := ensureProfile(tx, organizationID, userID, c.NewProfileID, c.NewQRToken, now); err != nil {
			return err
		}
		profile := map[string]any{"updated_at": now}
		account := map[string]any{"updated_at": now}
		if c.DisplayName != nil {
			profile["display_name"] = *c.DisplayName
		}
		if c.FullName != nil {
			account["full_name"] = *c.FullName
		}
		if c.IsActive != nil {
			profile["is_active"] = *c.IsActive
			account["status"] = user.StatusSuspended
			if *c.IsActive {
				account["status"] = user.StatusActive
			}
		}
		if err := tx.Model(&Driver{}).Where("user_id = ?", userID).Updates(profile).Error; err != nil {
			return fmt.Errorf("update driver: %w", err)
		}
		if err := tx.Model(&user.User{}).Where("id = ?", userID).Updates(account).Error; err != nil {
			return fmt.Errorf("update user: %w", err)
		}
		return nil
	})
}

func (r *repository) SetPassword(ctx context.Context, organizationID, userID, hash string, now time.Time) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if _, err := lockDriver(tx, organizationID, userID); err != nil {
			return err
		}
		err := tx.Model(&user.Credential{}).Where("user_id = ? AND provider = ?", userID, user.ProviderLocal).
			Updates(map[string]any{"password_hash": hash, "updated_at": now}).Error
		if err != nil {
			return fmt.Errorf("set password: %w", err)
		}
		return nil
	})
}

func (r *repository) RotateQR(ctx context.Context, organizationID, actorID, userID, profileID, token string, now time.Time) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		row, err := lockDriver(tx, organizationID, userID)
		if err != nil {
			return err
		}
		if _, err := ensureProfile(tx, organizationID, userID, profileID, token, now); err != nil {
			return err
		}
		err = tx.Model(&Driver{}).Where("user_id = ?", userID).
			Updates(map[string]any{"qr_token": token, "qr_rotated_at": now, "updated_at": now}).Error
		if err != nil {
			return fmt.Errorf("rotate qr token: %w", err)
		}
		entry := activitylog.Entry{
			OrganizationID: organizationID, UserID: actorID, Action: activitylog.ActionDriverQRRotate,
			EntityType: activitylog.EntityDriver, EntityID: userID, EntityLabel: row.FullName,
		}
		return activitylog.Insert(tx, &entry)
	})
}

func (r *repository) Delete(ctx context.Context, organizationID, userID string, now time.Time) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if _, err := lockDriver(tx, organizationID, userID); err != nil {
			return err
		}
		var open int64
		err := tx.Table("stock_session").
			Where("organization_id = ? AND driver_id = ? AND status = ? AND deleted_at IS NULL", organizationID, userID, "OPEN").
			Count(&open).Error
		if err != nil {
			return fmt.Errorf("check open session: %w", err)
		}
		if open > 0 {
			return ErrHasOpenSession
		}
		gone := map[string]any{"deleted_at": now, "updated_at": now}
		for _, m := range []struct {
			name  string
			model any
			col   string
		}{
			{"driver", &Driver{}, "user_id"},
			{"credentials", &user.Credential{}, "user_id"},
			{"role grants", &access.UserRole{}, "user_id"},
			{"user", &user.User{}, "id"},
		} {
			if err := tx.Model(m.model).Where(m.col+" = ?", userID).Updates(gone).Error; err != nil {
				return fmt.Errorf("delete %s: %w", m.name, err)
			}
		}
		return nil
	})
}
