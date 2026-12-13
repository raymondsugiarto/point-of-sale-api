// Package driver is the driver master of an organization: the staff users holding the DRIVER role
// and their driver profile (QR token, display name, active flag).
//
//	driver.go      entity (driver) and the read row
//	dto.go         handler payloads and response data
//	repository.go  storage interface + GORM implementation
//	service.go     rules
//	handler.go     HTTP
//	router.go      routes
package driver

import (
	"time"

	"gorm.io/gorm"
)

// Driver mirrors the `driver` table. A driver is identified everywhere else (stock sessions,
// orders, payroll) by the id of its user.
type Driver struct {
	ID             string         `gorm:"column:id;primaryKey;type:varchar(36)"`
	OrganizationID string         `gorm:"column:organization_id;type:varchar(36)"`
	UserID         string         `gorm:"column:user_id;type:varchar(36)"`
	QRToken        string         `gorm:"column:qr_token;type:varchar(64)"`
	QRRotatedAt    *time.Time     `gorm:"column:qr_rotated_at;type:timestamptz"`
	DisplayName    string         `gorm:"column:display_name;type:varchar(100)"`
	IsActive       bool           `gorm:"column:is_active"`
	CreatedAt      *time.Time     `gorm:"column:created_at;type:timestamptz"`
	UpdatedAt      *time.Time     `gorm:"column:updated_at;type:timestamptz"`
	DeletedAt      gorm.DeletedAt `gorm:"column:deleted_at;type:timestamptz;index"`
}

// TableName pins the table to the singular `driver`.
func (Driver) TableName() string { return "driver" }

// Row is one driver as read: the user joined with its profile (defaults apply while the profile
// row does not exist yet).
type Row struct {
	UserID      string     `gorm:"column:user_id"`
	FullName    string     `gorm:"column:full_name"`
	Email       string     `gorm:"column:email"`
	PhoneNumber string     `gorm:"column:phone_number"`
	Status      string     `gorm:"column:status"`
	DisplayName string     `gorm:"column:display_name"`
	IsActive    bool       `gorm:"column:is_active"`
	QRToken     string     `gorm:"column:qr_token"`
	QRRotatedAt *time.Time `gorm:"column:qr_rotated_at"`
	CreatedAt   *time.Time `gorm:"column:created_at"`
}
