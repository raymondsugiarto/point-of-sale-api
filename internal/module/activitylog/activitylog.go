// Package activitylog records what organization users change (the audit trail) in the
// `activity_log` table and lists it for the Admin Console.
//
//	activitylog.go  entity, actions, Insert / Recorder used by the modules that write entries
//	dto.go          list input and response data
//	repository.go   storage interface + GORM implementation
//	service.go      list rules
//	handler.go      HTTP
//	router.go       routes
//
// Writers either call Insert inside their own transaction (so the log row
// commits together with the change) or use Recorder.Record after the
// change succeeded.
package activitylog

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Actions recorded ("<entity>.<verb>"). Writers are added with the modules
// that own the entity; the list is what the log can be filtered by.
const (
	ActionItemCreate        = "item.create"
	ActionItemUpdate        = "item.update"
	ActionPointConfigUpdate = "point_config.update"
	ActionPointAdjust       = "point_mutation.adjust"
	ActionRewardCreate      = "reward.create"
	ActionRewardUpdate      = "reward.update"
	ActionRewardDelete      = "reward.delete"
	ActionRedemptionCreate  = "redemption.create"
	ActionRedemptionVoid    = "redemption.void"
	ActionDriverQRRotate    = "driver_qr.rotate"
)

// Actions is every known action, in display order.
var Actions = []string{
	ActionItemCreate, ActionItemUpdate,
	ActionPointConfigUpdate, ActionPointAdjust,
	ActionRewardCreate, ActionRewardUpdate, ActionRewardDelete,
	ActionRedemptionCreate, ActionRedemptionVoid,
	ActionDriverQRRotate,
}

// IsAction reports whether a is a known action.
func IsAction(a string) bool {
	for _, x := range Actions {
		if x == a {
			return true
		}
	}
	return false
}

// Entity types.
const (
	EntityItem        = "item"
	EntityPointConfig = "point_config"
	EntityCustomer    = "customer"
	EntityReward      = "reward"
	EntityRedemption  = "redemption"
	EntityDriver      = "driver"
)

// Change is one field's before → after, as display values (category
// name, not its id). Empty string means "empty".
type Change struct {
	Field  string `json:"field"`
	Before string `json:"before"`
	After  string `json:"after"`
}

// Entry mirrors `activity_log`.
type Entry struct {
	ID             string         `gorm:"column:id;primaryKey;type:varchar(36)"`
	OrganizationID string         `gorm:"column:organization_id;type:varchar(36)"`
	UserID         string         `gorm:"column:user_id;type:varchar(36)"`
	Action         string         `gorm:"column:action;type:varchar(64)"`
	EntityType     string         `gorm:"column:entity_type;type:varchar(64)"`
	EntityID       string         `gorm:"column:entity_id;type:varchar(36)"`
	EntityLabel    string         `gorm:"column:entity_label;type:varchar(255)"`
	ChangesJSON    string         `gorm:"column:changes;type:text"`
	CreatedAt      *time.Time     `gorm:"column:created_at;type:timestamptz"`
	UpdatedAt      *time.Time     `gorm:"column:updated_at;type:timestamptz"`
	DeletedAt      gorm.DeletedAt `gorm:"column:deleted_at;type:timestamptz;index"`

	// Changes is encoded into ChangesJSON by Insert and decoded by List.
	Changes []Change `gorm:"-"`
}

// TableName pins the table to the singular `activity_log` per §1.1.
func (Entry) TableName() string { return "activity_log" }

// Insert writes e with db (pass a transaction to commit it together with
// the change it describes). ID and timestamps are minted here.
func Insert(db *gorm.DB, e *Entry) error {
	now := time.Now().UTC()
	if e.ID == "" {
		e.ID = uuid.NewString()
	}
	e.CreatedAt, e.UpdatedAt = &now, &now
	if e.Changes == nil {
		e.Changes = []Change{}
	}
	b, err := json.Marshal(e.Changes)
	if err != nil {
		return err
	}
	e.ChangesJSON = string(b)
	return db.Create(e).Error
}

// Recorder writes entries outside a caller's transaction.
type Recorder struct{ db *gorm.DB }

// NewRecorder wires a Recorder.
func NewRecorder(db *gorm.DB) *Recorder { return &Recorder{db: db} }

// Record inserts e. A nil Recorder does nothing (tests, optional wiring).
func (r *Recorder) Record(ctx context.Context, e *Entry) error {
	if r == nil {
		return nil
	}
	return Insert(r.db.WithContext(ctx), e)
}
