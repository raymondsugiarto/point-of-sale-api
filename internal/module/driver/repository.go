package driver

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/raymondsugiarto/point-of-sale-api/internal/database"
	"github.com/raymondsugiarto/point-of-sale-api/internal/module/access"
	"github.com/raymondsugiarto/point-of-sale-api/internal/module/user"
)

// Repository-level sentinel errors. The service translates these into apperror values.
var (
	ErrNotFound       = errors.New("driver not found")
	ErrNoDriverRole   = errors.New("organization has no active DRIVER role")
	ErrEmailTaken     = errors.New("email already registered")
	ErrPhoneTaken     = errors.New("phone number already registered")
	ErrHasOpenSession = errors.New("driver has an open stock session")
)

// ListParams filters Repository.List.
type ListParams struct {
	OrganizationID string
	Search         string
	IsActive       *bool
	Offset, Limit  int
}

// NewDriver is what Create inserts: the user, its logins, the DRIVER role grant and the profile.
type NewDriver struct {
	OrganizationID string
	UserID         string
	DriverID       string
	RoleGrantID    string
	PhoneLoginID   string
	EmailLoginID   string // used only when Email is not empty
	FullName       string
	Email          string // normalized, may be empty
	PhoneNumber    string // normalized E.164
	PasswordHash   string
	DisplayName    string
	QRToken        string
}

// Changes is what Update applies; nil fields are left alone.
type Changes struct {
	FullName    *string
	DisplayName *string
	IsActive    *bool
	// NewProfileID and NewQRToken are used when the user has no profile row yet.
	NewProfileID string
	NewQRToken   string
}

// Repository is defined where it is consumed (here, by Service). Every method is scoped to one
// organization and ignores soft-deleted rows.
type Repository interface {
	// List returns the organization's live users holding an active DRIVER role, by name.
	List(ctx context.Context, p ListParams) ([]Row, int64, error)
	// Get returns one driver; ErrNotFound when the user is not a driver of the organization.
	Get(ctx context.Context, organizationID, userID string) (Row, error)
	// FindByQRToken returns the active driver the QR token belongs to (any organization);
	// ErrNotFound when the token is unknown, the driver is inactive or deleted.
	FindByQRToken(ctx context.Context, token string) (Located, error)
	// Create adds the account; ErrPhoneTaken / ErrEmailTaken / ErrNoDriverRole.
	Create(ctx context.Context, d NewDriver, now time.Time) error
	// Update applies the changes, creating the profile row first when it is missing.
	Update(ctx context.Context, organizationID, userID string, c Changes, now time.Time) error
	// SetPassword replaces the hash of every local login of the driver.
	SetPassword(ctx context.Context, organizationID, userID, hash string, now time.Time) error
	// RotateQR replaces the QR token (creating the profile row when missing) and logs it.
	RotateQR(ctx context.Context, organizationID, actorID, userID, profileID, token string, now time.Time) error
	// Delete soft-deletes the driver with its user, logins and role grants; ErrHasOpenSession.
	Delete(ctx context.Context, organizationID, userID string, now time.Time) error
}

type repository struct{ db *gorm.DB }

// NewRepository wires the GORM-backed Repository.
func NewRepository(db *gorm.DB) Repository { return &repository{db: db} }

// drivers selects the organization's driver users joined with their profile.
func drivers(tx *gorm.DB, organizationID string) *gorm.DB {
	return tx.Table(`"user" u`).
		Joins("LEFT JOIN driver d ON d.user_id = u.id AND d.deleted_at IS NULL").
		Select(`u.id AS user_id, COALESCE(u.full_name, '') AS full_name, COALESCE(u.email, '') AS email,
			COALESCE(u.phone_number, '') AS phone_number, COALESCE(u.status, '') AS status,
			COALESCE(d.display_name, '') AS display_name, COALESCE(d.is_active, true) AS is_active,
			COALESCE(d.qr_token, '') AS qr_token, d.qr_rotated_at, u.created_at`).
		Where(`u.organization_id = ? AND u.deleted_at IS NULL AND EXISTS (
			SELECT 1 FROM user_role ur JOIN "role" ro ON ro.id = ur.role_id AND ro.deleted_at IS NULL
			WHERE ur.user_id = u.id AND ur.deleted_at IS NULL AND ro.role = ? AND ro.status = ?)`,
			organizationID, access.RoleDriver, access.StatusActive)
}

func (r *repository) List(ctx context.Context, p ListParams) ([]Row, int64, error) {
	q := drivers(r.db.WithContext(ctx), p.OrganizationID)
	if s := strings.TrimSpace(p.Search); s != "" {
		like := "%" + strings.ToLower(s) + "%"
		q = q.Where("(LOWER(u.full_name) LIKE ? OR u.phone_number LIKE ?)", like, like)
	}
	if p.IsActive != nil {
		q = q.Where("COALESCE(d.is_active, true) = ?", *p.IsActive)
	}
	var total int64
	if err := q.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("count drivers: %w", err)
	}
	var rows []Row
	if err := q.Order("full_name ASC, u.id ASC").Limit(p.Limit).Offset(p.Offset).Scan(&rows).Error; err != nil {
		return nil, 0, fmt.Errorf("list drivers: %w", err)
	}
	return rows, total, nil
}

// Located is the driver a QR token points to, with the organization it belongs to.
type Located struct {
	OrganizationID string `gorm:"column:organization_id"`
	UserID         string `gorm:"column:user_id"`
	Name           string `gorm:"column:name"`
}

func (r *repository) FindByQRToken(ctx context.Context, token string) (Located, error) {
	var out []Located
	err := r.db.WithContext(ctx).Table("driver d").
		Joins(`JOIN "user" u ON u.id = d.user_id AND u.deleted_at IS NULL`).
		Select(`d.organization_id, d.user_id, COALESCE(NULLIF(d.display_name, ''), u.full_name, '') AS name`).
		Where("d.qr_token = ? AND d.is_active = ? AND d.deleted_at IS NULL", token, true).
		Limit(1).Scan(&out).Error
	if err != nil {
		return Located{}, fmt.Errorf("find driver by qr token: %w", err)
	}
	if len(out) == 0 {
		return Located{}, ErrNotFound
	}
	return out[0], nil
}

func getRow(tx *gorm.DB, organizationID, userID string) (Row, error) {
	var rows []Row
	if err := drivers(tx, organizationID).Where("u.id = ?", userID).Limit(1).Scan(&rows).Error; err != nil {
		return Row{}, fmt.Errorf("get driver: %w", err)
	}
	if len(rows) == 0 {
		return Row{}, ErrNotFound
	}
	return rows[0], nil
}

func (r *repository) Get(ctx context.Context, organizationID, userID string) (Row, error) {
	return getRow(r.db.WithContext(ctx), organizationID, userID)
}

// loginTaken reports whether a live local credential of the organization uses the username.
func loginTaken(tx *gorm.DB, organizationID, username string) (bool, error) {
	var n int64
	err := tx.Model(&user.Credential{}).
		Where("LOWER(username) = LOWER(?) AND provider = ? AND organization_id = ?", username, user.ProviderLocal, organizationID).
		Count(&n).Error
	if err != nil {
		return false, fmt.Errorf("check login: %w", err)
	}
	return n > 0, nil
}

func ensureFree(tx *gorm.DB, d NewDriver) error {
	var n int64
	err := tx.Model(&user.User{}).
		Where("organization_id = ? AND phone_number IN ?", d.OrganizationID, []string{d.PhoneNumber, user.PhoneUsername(d.PhoneNumber)}).
		Count(&n).Error
	if err != nil {
		return fmt.Errorf("check phone: %w", err)
	}
	if n > 0 {
		return ErrPhoneTaken
	}
	for _, u := range []string{user.PhoneUsername(d.PhoneNumber), d.PhoneNumber} {
		if taken, err := loginTaken(tx, d.OrganizationID, u); err != nil || taken {
			if err != nil {
				return err
			}
			return ErrPhoneTaken
		}
	}
	if d.Email == "" {
		return nil
	}
	err = tx.Model(&user.User{}).Where("LOWER(email) = ? AND organization_id = ?", d.Email, d.OrganizationID).Count(&n).Error
	if err != nil {
		return fmt.Errorf("check email: %w", err)
	}
	if n > 0 {
		return ErrEmailTaken
	}
	if taken, err := loginTaken(tx, d.OrganizationID, d.Email); err != nil || taken {
		if err != nil {
			return err
		}
		return ErrEmailTaken
	}
	return nil
}

func (r *repository) Create(ctx context.Context, d NewDriver, now time.Time) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := database.LockOrganization(tx, d.OrganizationID); err != nil {
			return err
		}
		var roleIDs []string
		err := tx.Model(&access.Role{}).
			Where("organization_id = ? AND role = ? AND status = ?", d.OrganizationID, access.RoleDriver, access.StatusActive).
			Order("created_at ASC").Limit(1).Pluck("id", &roleIDs).Error
		if err != nil {
			return fmt.Errorf("find driver role: %w", err)
		}
		if len(roleIDs) == 0 {
			return ErrNoDriverRole
		}
		if err := ensureFree(tx, d); err != nil {
			return err
		}

		org := d.OrganizationID
		if err := tx.Create(&user.User{
			ID: d.UserID, OrganizationID: &org, FullName: d.FullName, Email: d.Email, PhoneNumber: d.PhoneNumber,
			Status: user.StatusActive, UserType: user.TypeCompany, CreatedAt: &now, UpdatedAt: &now,
		}).Error; err != nil {
			return fmt.Errorf("create user: %w", err)
		}
		logins := []user.Credential{{
			ID: d.PhoneLoginID, OrganizationID: &org, UserID: d.UserID, Provider: user.ProviderLocal,
			Username: user.PhoneUsername(d.PhoneNumber), PasswordHash: d.PasswordHash, CreatedAt: &now, UpdatedAt: &now,
		}}
		if d.Email != "" {
			logins = append(logins, user.Credential{
				ID: d.EmailLoginID, OrganizationID: &org, UserID: d.UserID, Provider: user.ProviderLocal,
				Username: d.Email, PasswordHash: d.PasswordHash, CreatedAt: &now, UpdatedAt: &now,
			})
		}
		if err := tx.Create(&logins).Error; err != nil {
			return fmt.Errorf("create credentials: %w", err)
		}
		grant := access.UserRole{
			ID: d.RoleGrantID, OrganizationID: &org, UserID: d.UserID, RoleID: roleIDs[0],
			CreatedAt: &now, UpdatedAt: &now,
		}
		if err := tx.Create(&grant).Error; err != nil {
			return fmt.Errorf("grant role: %w", err)
		}
		profile := Driver{
			ID: d.DriverID, OrganizationID: d.OrganizationID, UserID: d.UserID, QRToken: d.QRToken,
			QRRotatedAt: &now, DisplayName: d.DisplayName, IsActive: true, CreatedAt: &now, UpdatedAt: &now,
		}
		if err := tx.Create(&profile).Error; err != nil {
			return fmt.Errorf("create driver: %w", err)
		}
		return nil
	})
}
