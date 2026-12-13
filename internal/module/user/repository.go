package user

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/raymondsugiarto/point-of-sale-api/internal/module/access"
)

// Repository-level sentinel errors. The service translates these into apperror values.
var (
	ErrNotFound             = errors.New("user not found")
	ErrOrganizationNotFound = errors.New("organization not found")
	ErrEmailTaken           = errors.New("email already registered")
	ErrPhoneTaken           = errors.New("phone number already registered")
	ErrInvalidRole          = errors.New("role is not an active role of this organization")
	ErrLastStaff            = errors.New("cannot delete the organization's only staff user")
)

// NewStaff is what CreateStaff inserts: one staff user with an email login and a phone login
// (same password) and its roles.
type NewStaff struct {
	OrganizationID string
	UserID         string
	EmailLoginID   string // user_credential.id of the email login
	PhoneLoginID   string // user_credential.id of the phone login
	FullName       string
	Email          string // normalized
	PhoneNumber    string // normalized E.164
	PasswordHash   string
	// RoleIDs are roles of the organization to assign. Empty = the organization's ADMIN role.
	RoleIDs []string
}

// StaffRow is one staff user of an organization, for the Platform Console list.
type StaffRow struct {
	ID          string     `gorm:"column:id"`
	FullName    string     `gorm:"column:full_name"`
	Email       string     `gorm:"column:email"`
	PhoneNumber string     `gorm:"column:phone_number"`
	Status      string     `gorm:"column:status"`
	LastLoginAt *time.Time `gorm:"column:last_login_at"`
	CreatedAt   *time.Time `gorm:"column:created_at"`
	// Roles are the names of the roles the user holds (filled separately).
	Roles []string `gorm:"-"`
}

// Repository is defined where it is consumed (here, by Service, and by the auth module).
type Repository interface {
	// FindByUsername returns the local credential with the username plus its user. With a
	// non-empty organizationID only that organization's credentials are searched. ErrNotFound when
	// none matches, more than one does, or the user is gone.
	FindByUsername(ctx context.Context, username, organizationID string) (User, Credential, error)
	// FindByID returns the live user plus its local credential.
	FindByID(ctx context.Context, userID string) (User, Credential, error)
	// FindProfile returns the live user with its organization's name and time zone.
	FindProfile(ctx context.Context, userID string) (Profile, error)
	// TouchLogin stamps last_login_at and updated_at.
	TouchLogin(ctx context.Context, userID string, now time.Time) error
	// UpdatePassword replaces the hash of the credential and of the user's other local credentials.
	UpdatePassword(ctx context.Context, credentialID, hash string, now time.Time) error

	// CreateStaff adds a staff user with its logins and roles in one transaction.
	CreateStaff(ctx context.Context, s NewStaff, now time.Time) error
	// ListStaff returns the organization's staff users, oldest first, with their role names.
	ListStaff(ctx context.Context, organizationID string) ([]StaffRow, error)
	// DeleteStaff soft-deletes a staff user with its logins and role grants.
	DeleteStaff(ctx context.Context, organizationID, userID string, now time.Time) error
	// SetStaffPassword replaces the hash of every local login of a staff user of the organization.
	SetStaffPassword(ctx context.Context, organizationID, userID, hash string, now time.Time) error
}

type repository struct{ db *gorm.DB }

// NewRepository wires the GORM-backed Repository.
func NewRepository(db *gorm.DB) Repository { return &repository{db: db} }

// staffScope selects staff users: COMPANY users of the organization that hold a role. Customers
// are COMPANY users too, but have no role and no credential.
func staffScope(db *gorm.DB, organizationID string) *gorm.DB {
	return db.Where(`organization_id = ? AND user_type = ? AND EXISTS (
		SELECT 1 FROM user_role ur WHERE ur.user_id = "user".id AND ur.deleted_at IS NULL)`,
		organizationID, TypeCompany)
}

func (r *repository) FindByUsername(ctx context.Context, username, organizationID string) (User, Credential, error) {
	q := r.db.WithContext(ctx).Where("username = ? AND provider = ?", username, ProviderLocal)
	if organizationID != "" {
		q = q.Where("organization_id = ?", organizationID)
	}
	var creds []Credential
	if err := q.Limit(2).Find(&creds).Error; err != nil {
		return User{}, Credential{}, fmt.Errorf("find credential: %w", err)
	}
	// A username shared by two credentials signs in as neither.
	if len(creds) != 1 {
		return User{}, Credential{}, ErrNotFound
	}
	var u User
	if err := r.db.WithContext(ctx).Where("id = ?", creds[0].UserID).Take(&u).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return User{}, Credential{}, ErrNotFound
		}
		return User{}, Credential{}, fmt.Errorf("find user: %w", err)
	}
	return u, creds[0], nil
}

func (r *repository) FindByID(ctx context.Context, userID string) (User, Credential, error) {
	var u User
	if err := r.db.WithContext(ctx).Where("id = ?", userID).Take(&u).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return User{}, Credential{}, ErrNotFound
		}
		return User{}, Credential{}, fmt.Errorf("find user: %w", err)
	}
	var c Credential
	if err := r.db.WithContext(ctx).Where("user_id = ? AND provider = ?", u.ID, ProviderLocal).Take(&c).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return User{}, Credential{}, ErrNotFound
		}
		return User{}, Credential{}, fmt.Errorf("find credential: %w", err)
	}
	return u, c, nil
}

func (r *repository) FindProfile(ctx context.Context, userID string) (Profile, error) {
	var rows []Profile
	err := r.db.WithContext(ctx).Raw(`SELECT u.id AS user_id, COALESCE(u.organization_id, '') AS organization_id,
			COALESCE(u.full_name, '') AS full_name, COALESCE(u.email, '') AS email,
			COALESCE(u.phone_number, '') AS phone_number, COALESCE(u.user_type, '') AS user_type,
			COALESCE(o.name, '') AS organization_name, COALESCE(o.timezone, '') AS organization_timezone
		FROM "user" u
		LEFT JOIN organization o ON o.id = u.organization_id AND o.deleted_at IS NULL
		WHERE u.id = ? AND u.deleted_at IS NULL
		LIMIT 1`, userID).Scan(&rows).Error
	if err != nil {
		return Profile{}, fmt.Errorf("find profile: %w", err)
	}
	if len(rows) == 0 {
		return Profile{}, ErrNotFound
	}
	return rows[0], nil
}

func (r *repository) TouchLogin(ctx context.Context, userID string, now time.Time) error {
	err := r.db.WithContext(ctx).Model(&User{}).Where("id = ?", userID).
		Updates(map[string]any{"last_login_at": now, "updated_at": now}).Error
	if err != nil {
		return fmt.Errorf("touch login: %w", err)
	}
	return nil
}

func (r *repository) UpdatePassword(ctx context.Context, credentialID, hash string, now time.Time) error {
	var c Credential
	if err := r.db.WithContext(ctx).Where("id = ?", credentialID).Take(&c).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrNotFound
		}
		return fmt.Errorf("find credential: %w", err)
	}
	err := r.db.WithContext(ctx).Model(&Credential{}).
		Where("user_id = ? AND provider = ?", c.UserID, ProviderLocal).
		Updates(map[string]any{"password_hash": hash, "updated_at": now}).Error
	if err != nil {
		return fmt.Errorf("update password: %w", err)
	}
	return nil
}

func (r *repository) CreateStaff(ctx context.Context, s NewStaff, now time.Time) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Lock the organization row: it proves the organization exists and serializes every
		// staff write of one organization, so the uniqueness checks below cannot race (no UNIQUE
		// in the database).
		var org struct{ ID string }
		err := tx.Table("organization").Select("id").Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND deleted_at IS NULL", s.OrganizationID).Take(&org).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrOrganizationNotFound
		}
		if err != nil {
			return fmt.Errorf("lock organization: %w", err)
		}

		roleIDs, err := organizationRoleIDs(tx, s.OrganizationID, s.RoleIDs)
		if err != nil {
			return err
		}
		if err := ensureLoginsFree(tx, s.OrganizationID, s.Email, s.PhoneNumber); err != nil {
			return err
		}

		orgID := s.OrganizationID
		if err := tx.Create(&User{
			ID: s.UserID, OrganizationID: &orgID, FullName: s.FullName, Email: s.Email,
			PhoneNumber: s.PhoneNumber, Status: StatusActive, UserType: TypeCompany,
			CreatedAt: &now, UpdatedAt: &now,
		}).Error; err != nil {
			return fmt.Errorf("create user: %w", err)
		}
		logins := []Credential{
			{ID: s.EmailLoginID, OrganizationID: &orgID, UserID: s.UserID, Provider: ProviderLocal,
				Username: s.Email, PasswordHash: s.PasswordHash, CreatedAt: &now, UpdatedAt: &now},
			{ID: s.PhoneLoginID, OrganizationID: &orgID, UserID: s.UserID, Provider: ProviderLocal,
				Username: PhoneUsername(s.PhoneNumber), PasswordHash: s.PasswordHash, CreatedAt: &now, UpdatedAt: &now},
		}
		if err := tx.Create(&logins).Error; err != nil {
			return fmt.Errorf("create credentials: %w", err)
		}
		grants := make([]access.UserRole, 0, len(roleIDs))
		for _, id := range roleIDs {
			grants = append(grants, access.UserRole{
				ID: uuid.NewString(), OrganizationID: &orgID, UserID: s.UserID, RoleID: id,
				CreatedAt: &now, UpdatedAt: &now,
			})
		}
		if err := tx.Create(&grants).Error; err != nil {
			return fmt.Errorf("grant roles: %w", err)
		}
		return nil
	})
}

// organizationRoleIDs resolves the roles to assign. With no requested ids it returns the
// organization's ADMIN role. Requested ids must all be active roles of the organization.
func organizationRoleIDs(tx *gorm.DB, organizationID string, requested []string) ([]string, error) {
	if len(requested) == 0 {
		var ids []string
		err := tx.Model(&access.Role{}).
			Where("organization_id = ? AND role = ? AND status = ?", organizationID, access.RoleAdmin, access.StatusActive).
			Order("created_at ASC").Limit(1).Pluck("id", &ids).Error
		if err != nil {
			return nil, fmt.Errorf("find admin role: %w", err)
		}
		if len(ids) == 0 {
			return nil, ErrInvalidRole
		}
		return ids, nil
	}
	seen := make(map[string]bool, len(requested))
	ids := make([]string, 0, len(requested))
	for _, id := range requested {
		if id != "" && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	var n int64
	err := tx.Model(&access.Role{}).
		Where("id IN ? AND organization_id = ? AND status = ?", ids, organizationID, access.StatusActive).
		Count(&n).Error
	if err != nil {
		return nil, fmt.Errorf("check roles: %w", err)
	}
	if len(ids) == 0 || n != int64(len(ids)) {
		return nil, ErrInvalidRole
	}
	return ids, nil
}

// ensureLoginsFree checks, inside the caller's transaction, that the email and phone are unused
// in the organization: no live user has the email and no live local credential has either as its
// username. Other organizations may use the same values.
func ensureLoginsFree(tx *gorm.DB, organizationID, email, phone string) error {
	var n int64
	if err := tx.Model(&User{}).Where("LOWER(email) = ? AND organization_id = ?", email, organizationID).
		Count(&n).Error; err != nil {
		return fmt.Errorf("check email: %w", err)
	}
	if n > 0 {
		return ErrEmailTaken
	}
	// The phone is checked in both forms: logins use 08… while older rows may hold +62….
	for _, c := range []struct {
		username string
		taken    error
	}{{email, ErrEmailTaken}, {PhoneUsername(phone), ErrPhoneTaken}, {phone, ErrPhoneTaken}} {
		if err := tx.Model(&Credential{}).
			Where("LOWER(username) = LOWER(?) AND provider = ? AND organization_id = ?", c.username, ProviderLocal, organizationID).
			Count(&n).Error; err != nil {
			return fmt.Errorf("check login: %w", err)
		}
		if n > 0 {
			return c.taken
		}
	}
	return nil
}

func (r *repository) ListStaff(ctx context.Context, organizationID string) ([]StaffRow, error) {
	db := r.db.WithContext(ctx)
	var org int64
	if err := db.Table("organization").Where("id = ? AND deleted_at IS NULL", organizationID).Count(&org).Error; err != nil {
		return nil, fmt.Errorf("check organization: %w", err)
	}
	if org == 0 {
		return nil, ErrOrganizationNotFound
	}

	var rows []StaffRow
	err := staffScope(db.Table(`"user"`), organizationID).Where("deleted_at IS NULL").
		Select(`id, full_name, email, COALESCE(phone_number, '') AS phone_number,
			COALESCE(status, '') AS status, last_login_at, created_at`).
		Order("created_at ASC, id ASC").Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("list staff: %w", err)
	}
	if len(rows) == 0 {
		return rows, nil
	}

	ids := make([]string, 0, len(rows))
	index := make(map[string]int, len(rows))
	for i := range rows {
		ids = append(ids, rows[i].ID)
		index[rows[i].ID] = i
		rows[i].Roles = []string{}
	}
	var grants []struct {
		UserID string
		Role   string
	}
	err = db.Raw(`SELECT ur.user_id, r.role FROM user_role ur
		JOIN "role" r ON r.id = ur.role_id AND r.deleted_at IS NULL
		WHERE ur.user_id IN ? AND ur.deleted_at IS NULL
		ORDER BY r.role ASC`, ids).Scan(&grants).Error
	if err != nil {
		return nil, fmt.Errorf("list staff roles: %w", err)
	}
	for _, g := range grants {
		i := index[g.UserID]
		rows[i].Roles = append(rows[i].Roles, g.Role)
	}
	return rows, nil
}

func (r *repository) DeleteStaff(ctx context.Context, organizationID, userID string, now time.Time) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Same org-row lock as CreateStaff: two concurrent deletes cannot both leave zero staff.
		var org struct{ ID string }
		err := tx.Table("organization").Select("id").Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND deleted_at IS NULL", organizationID).Take(&org).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("lock organization: %w", err)
		}

		var target int64
		if err := staffScope(tx.Model(&User{}), organizationID).Where("id = ?", userID).Count(&target).Error; err != nil {
			return fmt.Errorf("find staff: %w", err)
		}
		if target == 0 {
			return ErrNotFound
		}
		var staff int64
		if err := staffScope(tx.Model(&User{}), organizationID).Count(&staff).Error; err != nil {
			return fmt.Errorf("count staff: %w", err)
		}
		if staff <= 1 {
			return ErrLastStaff
		}

		gone := map[string]any{"deleted_at": now, "updated_at": now}
		if err := tx.Model(&Credential{}).Where("user_id = ?", userID).Updates(gone).Error; err != nil {
			return fmt.Errorf("delete credentials: %w", err)
		}
		if err := tx.Model(&access.UserRole{}).Where("user_id = ?", userID).Updates(gone).Error; err != nil {
			return fmt.Errorf("delete role grants: %w", err)
		}
		if err := tx.Model(&User{}).Where("id = ?", userID).Updates(gone).Error; err != nil {
			return fmt.Errorf("delete user: %w", err)
		}
		return nil
	})
}

func (r *repository) SetStaffPassword(ctx context.Context, organizationID, userID, hash string, now time.Time) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var target int64
		if err := staffScope(tx.Model(&User{}), organizationID).Where("id = ?", userID).Count(&target).Error; err != nil {
			return fmt.Errorf("find staff: %w", err)
		}
		if target == 0 {
			return ErrNotFound
		}
		err := tx.Model(&Credential{}).Where("user_id = ? AND provider = ?", userID, ProviderLocal).
			Updates(map[string]any{"password_hash": hash, "updated_at": now}).Error
		if err != nil {
			return fmt.Errorf("set password: %w", err)
		}
		return nil
	})
}
