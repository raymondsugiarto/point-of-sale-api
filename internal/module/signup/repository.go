package signup

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/raymondsugiarto/point-of-sale-api/internal/module/access"
	"github.com/raymondsugiarto/point-of-sale-api/internal/module/organization"
	"github.com/raymondsugiarto/point-of-sale-api/internal/module/user"
)

// Repository is defined where it is consumed (here, by Service).
type Repository interface {
	// Create adds the organization, its ADMIN/DRIVER roles, the admin user, its two logins and the
	// ADMIN grant in one transaction. ErrUsernameTaken / ErrPhoneTaken when a live login already
	// uses the value (logins are unique across organizations, since there is no domain to scope
	// them); access.ErrRootMissing when the access catalogue was never seeded.
	Create(ctx context.Context, n New, now time.Time) error
}

type repository struct{ db *gorm.DB }

// NewRepository wires the GORM-backed Repository.
func NewRepository(db *gorm.DB) Repository { return &repository{db: db} }

func (r *repository) Create(ctx context.Context, n New, now time.Time) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// There is no UNIQUE in the database: serialize sign-ups with a transaction-scoped advisory
		// lock so the uniqueness checks below cannot race. Released at commit/rollback.
		var locked any
		if err := tx.Raw("SELECT pg_advisory_xact_lock(hashtext('signup'))").Row().Scan(&locked); err != nil {
			return fmt.Errorf("lock sign-up: %w", err)
		}
		if err := loginFree(tx, n.Username, ErrUsernameTaken); err != nil {
			return err
		}
		for _, name := range []string{n.PhoneLogin, n.Phone} {
			if err := loginFree(tx, name, ErrPhoneTaken); err != nil {
				return err
			}
		}

		org := organization.Organization{
			ID: n.OrganizationID, Code: n.Code, Name: n.BusinessName, Timezone: n.Timezone,
			Status: organization.StatusActive, CreatedAt: &now, UpdatedAt: &now,
		}
		if err := tx.Create(&org).Error; err != nil {
			return fmt.Errorf("create organization: %w", err)
		}
		adminRoleID, err := access.ProvisionOrganizationRoles(tx, n.OrganizationID, now)
		if err != nil {
			return fmt.Errorf("provision roles: %w", err)
		}

		orgID := n.OrganizationID
		if err := tx.Create(&user.User{
			ID: n.UserID, OrganizationID: &orgID, FullName: n.FullName, PhoneNumber: n.Phone,
			Status: user.StatusActive, UserType: user.TypeCompany, CreatedAt: &now, UpdatedAt: &now,
		}).Error; err != nil {
			return fmt.Errorf("create user: %w", err)
		}
		logins := []user.Credential{
			{ID: n.UsernameLogin, OrganizationID: &orgID, UserID: n.UserID, Provider: user.ProviderLocal,
				Username: n.Username, PasswordHash: n.PasswordHash, CreatedAt: &now, UpdatedAt: &now},
			{ID: n.PhoneLoginID, OrganizationID: &orgID, UserID: n.UserID, Provider: user.ProviderLocal,
				Username: n.PhoneLogin, PasswordHash: n.PasswordHash, CreatedAt: &now, UpdatedAt: &now},
		}
		if err := tx.Create(&logins).Error; err != nil {
			return fmt.Errorf("create credentials: %w", err)
		}
		if err := tx.Create(&access.UserRole{
			ID: uuid.NewString(), OrganizationID: &orgID, UserID: n.UserID, RoleID: adminRoleID,
			CreatedAt: &now, UpdatedAt: &now,
		}).Error; err != nil {
			return fmt.Errorf("grant admin role: %w", err)
		}
		return nil
	})
}

// loginFree returns taken when a live local credential already has the username.
func loginFree(tx *gorm.DB, username string, taken error) error {
	var n int64
	err := tx.Model(&user.Credential{}).
		Where("LOWER(username) = LOWER(?) AND provider = ?", username, user.ProviderLocal).Count(&n).Error
	if err != nil {
		return fmt.Errorf("check login: %w", err)
	}
	if n > 0 {
		return taken
	}
	return nil
}
