// Package user holds the people with an account: the user and user_credential tables, their
// lookups for sign-in, and the staff-management endpoints of the Platform Console.
//
//	user.go        entities (user, user_credential) and constants
//	normalize.go   email / phone / name normalization shared with sign-in
//	dto.go         handler payloads and response data
//	repository.go  storage interface + GORM implementation
//	service.go     staff-management rules
//	handler.go     HTTP
//	router.go      routes
//
// Customers and drivers are users too (type COMPANY); their own profile tables live in their
// modules. Staff = a COMPANY user that holds a role (Admin Organisasi, Driver).
package user

import (
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/raymondsugiarto/point-of-sale-api/internal/authn"
)

// User types (user.user_type); see internal/authn.
const (
	TypeAdmin   = authn.TypeAdmin
	TypeCompany = authn.TypeCompany
)

// Statuses (user.status).
const (
	StatusActive    = "active"
	StatusSuspended = "suspended"
)

// ProviderLocal is the only credential provider so far (user_credential.provider).
const ProviderLocal = "local"

// User mirrors the `user` table. A platform user has no organization (OrganizationID nil).
type User struct {
	ID              string         `gorm:"column:id;primaryKey;type:varchar(36)"`
	OrganizationID  *string        `gorm:"column:organization_id;type:varchar(36)"`
	FullName        string         `gorm:"column:full_name;type:varchar(255)"`
	Email           string         `gorm:"column:email;type:varchar(320)"`
	PhoneNumber     string         `gorm:"column:phone_number;type:varchar(32)"`
	PhoneVerifiedAt *time.Time     `gorm:"column:phone_verified_at;type:timestamptz"`
	Status          string         `gorm:"column:status;type:varchar(32)"`
	UserType        string         `gorm:"column:user_type;type:varchar(32)"`
	LastLoginAt     *time.Time     `gorm:"column:last_login_at;type:timestamptz"`
	CreatedAt       *time.Time     `gorm:"column:created_at;type:timestamptz"`
	UpdatedAt       *time.Time     `gorm:"column:updated_at;type:timestamptz"`
	DeletedAt       gorm.DeletedAt `gorm:"column:deleted_at;type:timestamptz;index"`
}

// TableName pins the table to the singular `user`.
func (User) TableName() string { return "user" }

// Org is the organization id, "" for a platform user.
func (u User) Org() string {
	if u.OrganizationID == nil {
		return ""
	}
	return *u.OrganizationID
}

// Credential mirrors the `user_credential` table. Sign-in only uses rows with provider "local".
type Credential struct {
	ID              string         `gorm:"column:id;primaryKey;type:varchar(36)"`
	OrganizationID  *string        `gorm:"column:organization_id;type:varchar(36)"`
	UserID          string         `gorm:"column:user_id;type:varchar(36)"`
	Provider        string         `gorm:"column:provider;type:varchar(64)"`
	ProviderSubject string         `gorm:"column:provider_subject;type:varchar(255)"`
	Username        string         `gorm:"column:username;type:varchar(255)"`
	PasswordHash    string         `gorm:"column:password_hash;type:varchar(255)"`
	CreatedAt       *time.Time     `gorm:"column:created_at;type:timestamptz"`
	UpdatedAt       *time.Time     `gorm:"column:updated_at;type:timestamptz"`
	DeletedAt       gorm.DeletedAt `gorm:"column:deleted_at;type:timestamptz;index"`
}

// TableName pins the table to the singular `user_credential`.
func (Credential) TableName() string { return "user_credential" }

// Profile is the signed-in user's display data: the user plus the organization's name and zone
// (empty for a platform user).
type Profile struct {
	UserID               string `gorm:"column:user_id"`
	OrganizationID       string `gorm:"column:organization_id"`
	FullName             string `gorm:"column:full_name"`
	Email                string `gorm:"column:email"`
	PhoneNumber          string `gorm:"column:phone_number"`
	UserType             string `gorm:"column:user_type"`
	OrganizationName     string `gorm:"column:organization_name"`
	OrganizationTimezone string `gorm:"column:organization_timezone"`
}

// PhoneUsername is the user_credential.username of a phone login: the national form starting
// with 0 (08…), e.g. +6281234567890 → 081234567890. user.phone_number keeps the E.164 form.
// Input not in +62… form is returned unchanged.
func PhoneUsername(e164 string) string {
	if strings.HasPrefix(e164, "+62") {
		return "0" + e164[3:]
	}
	return e164
}
