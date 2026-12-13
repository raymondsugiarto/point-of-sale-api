package activitylog

import (
	"time"

	"github.com/raymondsugiarto/point-of-sale-api/internal/pagination"
)

// ViewUsers is the ?view= value of GET /activity-logs that lists the users in the log (filter options).
const ViewUsers = "users"

// ListActivityLogsInput is the query of GET /activity-logs:
// ?page=&page_size=&user_id=&action=&entity_id=&search=&date_from=&date_to=&view=
type ListActivityLogsInput struct {
	pagination.Input
	UserID   string `query:"user_id"   validate:"omitempty,uuid"`
	Action   string `query:"action"    validate:"omitempty,max=64"`
	EntityID string `query:"entity_id" validate:"omitempty,max=36"`
	Search   string `query:"search"    validate:"omitempty,max=100"`
	// DateFrom / DateTo are YYYY-MM-DD, both inclusive.
	DateFrom string `query:"date_from" validate:"omitempty,datetime=2006-01-02"`
	DateTo   string `query:"date_to"   validate:"omitempty,datetime=2006-01-02"`
	View     string `query:"view"      validate:"omitempty,oneof=users"`
}

// ActivityLogOutput is one row of the log.
type ActivityLogOutput struct {
	ID          string    `json:"id"`
	UserID      string    `json:"user_id"`
	UserName    string    `json:"user_name"` // "" when the user was deleted
	Action      string    `json:"action"`
	EntityType  string    `json:"entity_type"`
	EntityID    string    `json:"entity_id"`
	EntityLabel string    `json:"entity_label"`
	Changes     []Change  `json:"changes"`
	CreatedAt   time.Time `json:"created_at"`
}

// UserOutput is someone who appears in the organization's log.
type UserOutput struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}
