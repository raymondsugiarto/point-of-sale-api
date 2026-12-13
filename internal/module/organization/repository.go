package organization

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/raymondsugiarto/point-of-sale-api/internal/module/access"
)

// Repository-level sentinel errors. The service translates these into apperror values.
var (
	ErrNotFound    = errors.New("organization not found")
	ErrOriginTaken = errors.New("domain already used by another organization")
)

// ListParams is the repository-level list query. Offset/limit are derived from page/page size.
type ListParams struct {
	Search string
	Status string
	Offset int
	Limit  int
}

// Row is an organization with its staff user count.
type Row struct {
	Organization
	UserCount int64 `gorm:"column:user_count"`
}

// Summary is the monitoring numbers across every organization.
type Summary struct {
	Organizations int64
	Active        int64
	Inactive      int64
	StaffUsers    int64
}

// Repository is defined where it is consumed (here, by Service and Resolver).
type Repository interface {
	List(ctx context.Context, p ListParams) ([]Row, int64, error)
	GetRow(ctx context.Context, id string) (Row, error)
	Get(ctx context.Context, id string) (Organization, error)
	ByOrigin(ctx context.Context, origin string) (Organization, error)
	// Create inserts the organization and its built-in ADMIN and DRIVER roles in one transaction.
	// ErrOriginTaken when another organization has the domain; access.ErrRootMissing when the
	// access catalogue was never seeded.
	Create(ctx context.Context, o Organization) error
	// Update stores name, origin, timezone and status. ErrOriginTaken / ErrNotFound.
	Update(ctx context.Context, o Organization) error
	Summary(ctx context.Context) (Summary, error)
}

type repository struct{ db *gorm.DB }

// NewRepository wires the GORM-backed Repository.
func NewRepository(db *gorm.DB) Repository { return &repository{db: db} }

// staffCount counts the staff users (COMPANY users holding a role) of the row's organization.
const staffCount = `(SELECT count(*) FROM "user" u
	WHERE u.organization_id = o.id AND u.deleted_at IS NULL AND u.user_type = 'COMPANY'
	  AND EXISTS (SELECT 1 FROM user_role ur WHERE ur.user_id = u.id AND ur.deleted_at IS NULL))`

const rowColumns = `o.id, o.code, o.name, COALESCE(o.origin, '') AS origin, COALESCE(o.timezone, '') AS timezone,
	COALESCE(o.status, '') AS status, o.created_at, o.updated_at, ` + staffCount + ` AS user_count`

func (r *repository) List(ctx context.Context, p ListParams) ([]Row, int64, error) {
	where := []string{"o.deleted_at IS NULL"}
	var args []any
	if s := strings.ToLower(p.Search); s != "" {
		like := "%" + s + "%"
		where = append(where, "(LOWER(o.name) LIKE ? OR LOWER(o.code) LIKE ? OR LOWER(COALESCE(o.origin, '')) LIKE ?)")
		args = append(args, like, like, like)
	}
	if p.Status != "" {
		where = append(where, "o.status = ?")
		args = append(args, p.Status)
	}
	cond := strings.Join(where, " AND ")

	var total int64
	if err := r.db.WithContext(ctx).Raw(`SELECT count(*) FROM organization o WHERE `+cond, args...).Scan(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("count organizations: %w", err)
	}
	var rows []Row
	err := r.db.WithContext(ctx).Raw(`SELECT `+rowColumns+` FROM organization o WHERE `+cond+`
		ORDER BY o.created_at DESC, o.id ASC LIMIT ? OFFSET ?`, append(args, p.Limit, p.Offset)...).Scan(&rows).Error
	if err != nil {
		return nil, 0, fmt.Errorf("list organizations: %w", err)
	}
	return rows, total, nil
}

func (r *repository) GetRow(ctx context.Context, id string) (Row, error) {
	var rows []Row
	err := r.db.WithContext(ctx).Raw(`SELECT `+rowColumns+` FROM organization o
		WHERE o.id = ? AND o.deleted_at IS NULL`, id).Scan(&rows).Error
	if err != nil {
		return Row{}, fmt.Errorf("get organization: %w", err)
	}
	if len(rows) == 0 {
		return Row{}, ErrNotFound
	}
	return rows[0], nil
}

func (r *repository) Get(ctx context.Context, id string) (Organization, error) {
	var o Organization
	if err := r.db.WithContext(ctx).Where("id = ?", id).Take(&o).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return Organization{}, ErrNotFound
		}
		return Organization{}, fmt.Errorf("get organization: %w", err)
	}
	return o, nil
}

func (r *repository) ByOrigin(ctx context.Context, origin string) (Organization, error) {
	var o Organization
	err := r.db.WithContext(ctx).Where("LOWER(origin) = ?", origin).Order("created_at ASC").Limit(1).Take(&o).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return Organization{}, ErrNotFound
	}
	if err != nil {
		return Organization{}, fmt.Errorf("find organization by origin: %w", err)
	}
	return o, nil
}

// lockOrigin fails with ErrOriginTaken when another live organization already has the domain. The
// rows holding the domain are read FOR UPDATE, so two writers moving onto the same domain queue
// behind each other (there is no UNIQUE in the database).
func lockOrigin(tx *gorm.DB, origin, exceptID string) error {
	if origin == "" {
		return nil
	}
	q := tx.Model(&Organization{}).Clauses(clause.Locking{Strength: "UPDATE"}).Where("LOWER(origin) = ?", origin)
	if exceptID != "" {
		q = q.Where("id <> ?", exceptID)
	}
	var ids []string
	if err := q.Pluck("id", &ids).Error; err != nil {
		return fmt.Errorf("check origin: %w", err)
	}
	if len(ids) > 0 {
		return ErrOriginTaken
	}
	return nil
}

func (r *repository) Create(ctx context.Context, o Organization) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockOrigin(tx, o.Origin, ""); err != nil {
			return err
		}
		if err := tx.Create(&o).Error; err != nil {
			return fmt.Errorf("create organization: %w", err)
		}
		if _, err := access.ProvisionOrganizationRoles(tx, o.ID, *o.CreatedAt); err != nil {
			return fmt.Errorf("provision roles: %w", err)
		}
		return nil
	})
}

func (r *repository) Update(ctx context.Context, o Organization) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockOrigin(tx, o.Origin, o.ID); err != nil {
			return err
		}
		var origin any // NULL clears the domain
		if o.Origin != "" {
			origin = o.Origin
		}
		res := tx.Model(&Organization{}).Where("id = ?", o.ID).Updates(map[string]any{
			"name": o.Name, "origin": origin, "timezone": o.Timezone, "status": o.Status, "updated_at": o.UpdatedAt,
		})
		if res.Error != nil {
			return fmt.Errorf("update organization: %w", res.Error)
		}
		if res.RowsAffected == 0 {
			return ErrNotFound
		}
		return nil
	})
}

func (r *repository) Summary(ctx context.Context) (Summary, error) {
	var s Summary
	err := r.db.WithContext(ctx).Raw(`SELECT
			count(*) AS organizations,
			count(*) FILTER (WHERE status = 'active') AS active,
			count(*) FILTER (WHERE status <> 'active' OR status IS NULL) AS inactive
		FROM organization WHERE deleted_at IS NULL`).Row().Scan(&s.Organizations, &s.Active, &s.Inactive)
	if err != nil {
		return Summary{}, fmt.Errorf("summarize organizations: %w", err)
	}
	err = r.db.WithContext(ctx).Raw(`SELECT count(*) FROM "user" u
		WHERE u.deleted_at IS NULL AND u.user_type = 'COMPANY'
		  AND EXISTS (SELECT 1 FROM user_role ur WHERE ur.user_id = u.id AND ur.deleted_at IS NULL)`).Scan(&s.StaffUsers).Error
	if err != nil {
		return Summary{}, fmt.Errorf("count staff users: %w", err)
	}
	return s, nil
}
