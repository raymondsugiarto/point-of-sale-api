package customer

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/raymondsugiarto/point-of-sale-api/internal/module/user"
)

// Repository-level sentinel errors. The service translates these into apperror values.
var (
	ErrOrganizationNotFound = errors.New("organization not found")
	ErrPhoneTaken           = errors.New("phone number already registered")
	ErrNotFound             = errors.New("customer not found")
)

// NewCustomer is everything Create stores: the user, then the customer profile.
type NewCustomer struct {
	OrganizationID string
	UserID         string
	CustomerID     string
	FullName       string
	PhoneNumber    string // E.164
}

// Repository is defined where it is consumed (here, by Service).
type Repository interface {
	// Create adds the user and the customer profile in one transaction. ErrPhoneTaken when a live
	// user of the organization already has the phone number; ErrOrganizationNotFound otherwise
	// when the organization is gone.
	Create(ctx context.Context, n NewCustomer, now time.Time) error
	// FindByPhone returns the live customer of the organization with the phone number (E.164);
	// ErrNotFound when there is none.
	FindByPhone(ctx context.Context, organizationID, phone string) (Profile, error)
	// FindByUser returns the live customer whose user is userID in the organization.
	FindByUser(ctx context.Context, organizationID, userID string) (Profile, error)
	// List returns one page of the organization's customers, newest first, with their order totals.
	List(ctx context.Context, p ListParams) ([]Row, int64, error)
	// Get returns one customer with their order totals; ErrNotFound when missing.
	Get(ctx context.Context, organizationID, id string) (Row, error)
}

// Profile is a customer as read: the loyalty profile joined with the user's identity.
type Profile struct {
	CustomerID    string `gorm:"column:customer_id"`
	UserID        string `gorm:"column:user_id"`
	FullName      string `gorm:"column:full_name"`
	PhoneNumber   string `gorm:"column:phone_number"`
	PointsBalance int64  `gorm:"column:points_balance"`
}

type repository struct{ db *gorm.DB }

// NewRepository wires the GORM-backed Repository.
func NewRepository(db *gorm.DB) Repository { return &repository{db: db} }

func (r *repository) Create(ctx context.Context, n NewCustomer, now time.Time) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Lock the organization row: it serializes every sign-up of one organization, so the phone
		// check below cannot race (there is no UNIQUE in the database).
		var org struct{ ID string }
		err := tx.Table("organization").Select("id").Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND deleted_at IS NULL", n.OrganizationID).Take(&org).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrOrganizationNotFound
		}
		if err != nil {
			return fmt.Errorf("lock organization: %w", err)
		}

		var taken int64
		// Both forms: staff logins write 08… while the user row keeps +62….
		if err := tx.Model(&user.User{}).
			Where("organization_id = ? AND phone_number IN ?", n.OrganizationID, []string{n.PhoneNumber, user.PhoneUsername(n.PhoneNumber)}).
			Count(&taken).Error; err != nil {
			return fmt.Errorf("check phone: %w", err)
		}
		if taken > 0 {
			return ErrPhoneTaken
		}

		orgID := n.OrganizationID
		if err := tx.Create(&user.User{
			ID: n.UserID, OrganizationID: &orgID, FullName: n.FullName, PhoneNumber: n.PhoneNumber,
			Status: user.StatusActive, UserType: user.TypeCompany, CreatedAt: &now, UpdatedAt: &now,
		}).Error; err != nil {
			return fmt.Errorf("create user: %w", err)
		}
		if err := tx.Create(&Customer{
			ID: n.CustomerID, OrganizationID: n.OrganizationID, UserID: n.UserID,
			CreatedAt: &now, UpdatedAt: &now,
		}).Error; err != nil {
			return fmt.Errorf("create customer: %w", err)
		}
		return nil
	})
}

// profiles selects the organization's live customers joined with their user.
func profiles(tx *gorm.DB, organizationID string) *gorm.DB {
	return tx.Table("customer c").
		Joins(`JOIN "user" u ON u.id = c.user_id AND u.deleted_at IS NULL`).
		Select(`c.id AS customer_id, c.user_id, COALESCE(u.full_name, '') AS full_name,
			COALESCE(u.phone_number, '') AS phone_number, COALESCE(c.points_balance, 0) AS points_balance`).
		Where("c.organization_id = ? AND c.deleted_at IS NULL", organizationID)
}

func firstProfile(q *gorm.DB) (Profile, error) {
	var out []Profile
	if err := q.Limit(1).Scan(&out).Error; err != nil {
		return Profile{}, fmt.Errorf("find customer: %w", err)
	}
	if len(out) == 0 {
		return Profile{}, ErrNotFound
	}
	return out[0], nil
}

func (r *repository) FindByPhone(ctx context.Context, organizationID, phone string) (Profile, error) {
	// Both forms: staff logins write 08… while the user row keeps +62….
	q := profiles(r.db.WithContext(ctx), organizationID).
		Where("u.phone_number IN ?", []string{phone, user.PhoneUsername(phone)})
	return firstProfile(q)
}

func (r *repository) FindByUser(ctx context.Context, organizationID, userID string) (Profile, error) {
	return firstProfile(profiles(r.db.WithContext(ctx), organizationID).Where("c.user_id = ?", userID))
}

// ListParams filters Repository.List.
type ListParams struct {
	OrganizationID string
	Search         string // name or phone, case-insensitive
	Offset, Limit  int
}

// Row is a customer for the Admin Console: the profile plus what they bought.
type Row struct {
	Profile
	CreatedAt   *time.Time `gorm:"column:created_at"`
	OrdersCount int        `gorm:"column:orders_count"`
	// TotalSpent is the sum of the customer's COMPLETED orders (whole rupiah).
	TotalSpent  int64      `gorm:"column:total_spent"`
	LastOrderAt *time.Time `gorm:"column:last_order_at"`
}

// rows selects the organization's live customers with their order totals (read-only).
func rows(tx *gorm.DB, organizationID string) *gorm.DB {
	return profiles(tx, organizationID).
		Joins(`LEFT JOIN (
			SELECT customer_id, COUNT(*) AS orders_count,
				COALESCE(SUM(CASE WHEN status = 'COMPLETED' THEN total_amount ELSE 0 END), 0) AS total_spent,
				MAX(ordered_at) AS last_order_at
			FROM "order" WHERE deleted_at IS NULL AND organization_id = ? AND customer_id IS NOT NULL
			GROUP BY customer_id) t ON t.customer_id = c.id`, organizationID).
		Select(`c.id AS customer_id, c.user_id, COALESCE(u.full_name, '') AS full_name,
			COALESCE(u.phone_number, '') AS phone_number, COALESCE(c.points_balance, 0) AS points_balance,
			c.created_at, COALESCE(t.orders_count, 0) AS orders_count, COALESCE(t.total_spent, 0) AS total_spent,
			t.last_order_at`)
}

// searched narrows a customer query to a name or phone fragment; an empty search keeps everyone.
func searched(q *gorm.DB, search string) *gorm.DB {
	s := strings.ToLower(strings.TrimSpace(search))
	if s == "" {
		return q
	}
	return q.Where("(LOWER(u.full_name) LIKE ? OR u.phone_number LIKE ?)", "%"+s+"%", "%"+s+"%")
}

func (r *repository) List(ctx context.Context, p ListParams) ([]Row, int64, error) {
	var total int64
	if err := searched(profiles(r.db.WithContext(ctx), p.OrganizationID), p.Search).Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("count customers: %w", err)
	}
	var out []Row
	q := searched(rows(r.db.WithContext(ctx), p.OrganizationID), p.Search)
	if err := q.Order("c.created_at DESC, c.id DESC").Limit(p.Limit).Offset(p.Offset).Scan(&out).Error; err != nil {
		return nil, 0, fmt.Errorf("list customers: %w", err)
	}
	return out, total, nil
}

func (r *repository) Get(ctx context.Context, organizationID, id string) (Row, error) {
	var out []Row
	if err := rows(r.db.WithContext(ctx), organizationID).Where("c.id = ?", id).Limit(1).Scan(&out).Error; err != nil {
		return Row{}, fmt.Errorf("get customer: %w", err)
	}
	if len(out) == 0 {
		return Row{}, ErrNotFound
	}
	return out[0], nil
}
