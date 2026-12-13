package driver

import (
	"time"

	"github.com/raymondsugiarto/point-of-sale-api/internal/pagination"
)

// ListDriversInput is the query of GET /drivers.
type ListDriversInput struct {
	pagination.Input
	Search   string `query:"search"    validate:"omitempty,max=100"`
	IsActive *bool  `query:"is_active"`
}

// CreateDriverInput is the body of POST /drivers: a driver account (phone login, plus an email
// login when email is given) with the DRIVER role and a QR token.
type CreateDriverInput struct {
	FullName    string `json:"full_name"    validate:"required,max=255"`
	PhoneNumber string `json:"phone_number" validate:"required,max=32"`
	Email       string `json:"email"        validate:"omitempty,max=320"`
	Password    string `json:"password"     validate:"required,min=8,max=72"`
	DisplayName string `json:"display_name" validate:"omitempty,max=100"`
}

// UpdateDriverInput is the body of PATCH /drivers/:id (pointer = "not sent"). Setting is_active
// to false also stops the driver from signing in.
type UpdateDriverInput struct {
	FullName    *string `json:"full_name"    validate:"omitempty,max=255"`
	DisplayName *string `json:"display_name" validate:"omitempty,max=100"`
	IsActive    *bool   `json:"is_active"`
}

// SetDriverPasswordInput is the body of PUT /drivers/:id/password.
type SetDriverPasswordInput struct {
	Password string `json:"password" validate:"required,min=8,max=72"`
}

// DriverOutput is one driver as returned in "data". id is the user id: the key stock sessions,
// orders and payroll use for a driver. The QR link is /d/<qr_token> on the organization's domain.
type DriverOutput struct {
	ID          string     `json:"id"`
	FullName    string     `json:"full_name"`
	DisplayName string     `json:"display_name"`
	Email       string     `json:"email"`
	PhoneNumber string     `json:"phone_number"`
	Status      string     `json:"status"`
	IsActive    bool       `json:"is_active"`
	QRToken     string     `json:"qr_token"`
	QRRotatedAt *time.Time `json:"qr_rotated_at"`
	CreatedAt   *time.Time `json:"created_at"`
}

func toDriverOutput(r Row) DriverOutput {
	return DriverOutput{
		ID: r.UserID, FullName: r.FullName, DisplayName: r.DisplayName, Email: r.Email,
		PhoneNumber: r.PhoneNumber, Status: r.Status, IsActive: r.IsActive, QRToken: r.QRToken,
		QRRotatedAt: r.QRRotatedAt, CreatedAt: r.CreatedAt,
	}
}
