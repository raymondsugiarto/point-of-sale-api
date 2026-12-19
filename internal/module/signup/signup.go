// Package signup is the public registration of a new business owner: one request creates the
// organization (no domain), its built-in ADMIN and DRIVER roles and the first admin user.
//
//	signup.go      payloads, errors and the rules around them
//	repository.go  storage interface + GORM implementation (one transaction)
//	service.go     validation and hashing
//	handler.go     HTTP (public, rate limited)
package signup

import (
	"errors"
	"regexp"
	"strings"

	"github.com/raymondsugiarto/point-of-sale-api/internal/apperror"
)

// Repository-level sentinel errors. The service translates these into apperror values.
var (
	ErrUsernameTaken = errors.New("username already registered")
	ErrPhoneTaken    = errors.New("phone number already registered")
)

// Input is the body of POST /auth/sign-up.
type Input struct {
	BusinessName string `json:"business_name" validate:"required,max=255"`
	FullName     string `json:"full_name"     validate:"required,max=255"`
	Phone        string `json:"phone"         validate:"required,max=32"`
	Username     string `json:"username"      validate:"required,max=32"`
	Password     string `json:"password"      validate:"required,min=8,max=72"`
}

// OrganizationOutput is the new business.
type OrganizationOutput struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Timezone string `json:"timezone"`
	Status   string `json:"status"`
}

// UserOutput is the new admin user.
type UserOutput struct {
	ID       string   `json:"id"`
	FullName string   `json:"full_name"`
	Phone    string   `json:"phone"` // E.164, e.g. +6281234567890
	Username string   `json:"username"`
	Roles    []string `json:"roles"`
}

// Output is the "data" of a successful sign-up. There is no token: the user signs in next.
type Output struct {
	Organization OrganizationOutput `json:"organization"`
	User         UserOutput         `json:"user"`
}

// New is everything Repository.Create stores.
type New struct {
	OrganizationID string
	Code           string
	BusinessName   string
	Timezone       string
	UserID         string
	FullName       string
	Phone          string // E.164
	PhoneLogin     string // local 08… form used as a username
	Username       string
	UsernameLogin  string // credential id of the username login
	PhoneLoginID   string // credential id
	PasswordHash   string
}

var usernamePattern = regexp.MustCompile(`^[a-z][a-z0-9._-]{2,31}$`)

// normalizeUsername lower-cases the username and checks it: 3–32 characters, starting with a
// letter (so it can never collide with a phone number or an email login).
func normalizeUsername(raw string) (string, error) {
	u := strings.ToLower(strings.TrimSpace(raw))
	if !usernamePattern.MatchString(u) {
		return "", apperror.Validation([]apperror.ErrorDetail{{
			Field: "username", Message: "must be 3-32 characters: letters, digits, '.', '_' or '-', starting with a letter",
		}})
	}
	return u, nil
}
