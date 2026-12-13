package activitylog

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
)

// ListParams is the repository-level list query. Zero values mean "no filter".
type ListParams struct {
	OrganizationID string
	UserID         string
	Action         string
	EntityID       string
	Search         string // entity_label, case-insensitive
	From           *time.Time
	To             *time.Time // exclusive upper bound
	Offset         int
	Limit          int
}

// Row is one entry with the acting user's name ("" when the user was deleted).
type Row struct {
	Entry
	UserName string
}

// User is someone who appears in an organization's log.
type User struct {
	ID   string
	Name string
}

// Repository is defined where it is consumed (here, by Service).
type Repository interface {
	List(ctx context.Context, p ListParams) ([]Row, int64, error)
	Users(ctx context.Context, organizationID string) ([]User, error)
}

type repository struct{ db *gorm.DB }

// NewRepository wires the GORM-backed Repository.
func NewRepository(db *gorm.DB) Repository { return &repository{db: db} }

func (r *repository) List(ctx context.Context, p ListParams) ([]Row, int64, error) {
	q := r.db.WithContext(ctx).
		Table(`activity_log AS l`).
		Joins(`LEFT JOIN "user" AS u ON u.id = l.user_id AND u.deleted_at IS NULL`).
		Where("l.organization_id = ? AND l.deleted_at IS NULL", p.OrganizationID)
	if p.UserID != "" {
		q = q.Where("l.user_id = ?", p.UserID)
	}
	if p.Action != "" {
		q = q.Where("l.action = ?", p.Action)
	}
	if p.EntityID != "" {
		q = q.Where("l.entity_id = ?", p.EntityID)
	}
	if term := strings.ToLower(p.Search); term != "" {
		q = q.Where("LOWER(l.entity_label) LIKE ?", "%"+term+"%")
	}
	if p.From != nil {
		q = q.Where("l.created_at >= ?", *p.From)
	}
	if p.To != nil {
		q = q.Where("l.created_at < ?", *p.To)
	}

	var total int64
	if err := q.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("count activity log: %w", err)
	}
	type scanned struct {
		Entry    `gorm:"embedded"`
		UserName *string `gorm:"column:user_name"`
	}
	var rows []scanned
	err := q.Select("l.*, u.full_name AS user_name").
		Order("l.created_at DESC, l.id DESC").Limit(p.Limit).Offset(p.Offset).Scan(&rows).Error
	if err != nil {
		return nil, 0, fmt.Errorf("list activity log: %w", err)
	}
	out := make([]Row, 0, len(rows))
	for _, s := range rows {
		row := Row{Entry: s.Entry}
		if s.UserName != nil {
			row.UserName = *s.UserName
		}
		row.Changes = []Change{}
		if s.ChangesJSON != "" {
			_ = json.Unmarshal([]byte(s.ChangesJSON), &row.Changes)
		}
		out = append(out, row)
	}
	return out, total, nil
}

func (r *repository) Users(ctx context.Context, organizationID string) ([]User, error) {
	var rows []struct {
		UserID string
		Name   *string
	}
	err := r.db.WithContext(ctx).Raw(`SELECT DISTINCT l.user_id, u.full_name AS name
		FROM activity_log AS l
		LEFT JOIN "user" AS u ON u.id = l.user_id AND u.deleted_at IS NULL
		WHERE l.organization_id = ? AND l.deleted_at IS NULL AND l.user_id <> ''
		ORDER BY name`, organizationID).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("list activity log users: %w", err)
	}
	out := make([]User, 0, len(rows))
	for _, row := range rows {
		u := User{ID: row.UserID}
		if row.Name != nil {
			u.Name = *row.Name
		}
		out = append(out, u)
	}
	return out, nil
}
