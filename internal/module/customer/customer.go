// Package customer is the customer area of an organization's own domain. A customer is a COMPANY
// user without credential or role plus a loyalty profile (migration 000008); their session is a
// token with actor CUSTOMER that no console route accepts.
//
//	customer.go    entity
//	dto.go         payloads and response data
//	repository.go  storage interface + GORM implementation
//	service.go     sign-up rules
//	handler.go     HTTP
//	router.go      routes
package customer

import (
	"time"

	"gorm.io/gorm"
)

// Customer mirrors the `customer` table.
type Customer struct {
	ID             string         `gorm:"column:id;primaryKey;type:varchar(36)"`
	OrganizationID string         `gorm:"column:organization_id;type:varchar(36)"`
	UserID         string         `gorm:"column:user_id;type:varchar(36)"`
	PointsBalance  int64          `gorm:"column:points_balance;type:bigint"`
	CreatedAt      *time.Time     `gorm:"column:created_at;type:timestamptz"`
	UpdatedAt      *time.Time     `gorm:"column:updated_at;type:timestamptz"`
	DeletedAt      gorm.DeletedAt `gorm:"column:deleted_at;type:timestamptz;index"`
}

// TableName pins the table to the singular `customer`.
func (Customer) TableName() string { return "customer" }
