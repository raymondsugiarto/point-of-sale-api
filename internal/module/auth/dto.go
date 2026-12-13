package auth

import "time"

// LoginInput is the body of POST /auth/login and /auth/platform/login. Username is an email or an
// Indonesian phone number.
type LoginInput struct {
	Username string `json:"username" validate:"required,max=320"`
	Password string `json:"password" validate:"required,max=72"`
}

// ChangePasswordInput is the body of POST /auth/password.
type ChangePasswordInput struct {
	CurrentPassword string `json:"current_password" validate:"required,max=72"`
	NewPassword     string `json:"new_password"     validate:"required,min=8,max=72"`
}

// SessionUserOutput is the signed-in user as returned with a new token.
type SessionUserOutput struct {
	ID             string `json:"id"`
	FullName       string `json:"full_name"`
	Email          string `json:"email"`
	UserType       string `json:"user_type"`
	OrganizationID string `json:"organization_id"`
}

// LoginOutput is the "data" of a successful sign-in.
type LoginOutput struct {
	Token     string            `json:"token"`
	ExpiresAt time.Time         `json:"expires_at"`
	User      SessionUserOutput `json:"user"`
}

// MeOutput is GET /auth/me: the signed-in user's profile with roles and permissions. The UI hides
// what the caller cannot use; the API stays the source of truth and answers 403.
type MeOutput struct {
	UserID               string   `json:"user_id"`
	OrganizationID       string   `json:"organization_id"`
	UserType             string   `json:"user_type"`
	FullName             string   `json:"full_name"`
	Email                string   `json:"email"`
	PhoneNumber          string   `json:"phone_number"`
	OrganizationName     string   `json:"organization_name"`
	OrganizationTimezone string   `json:"organization_timezone"`
	Roles                []string `json:"roles"`
	Permissions          []string `json:"permissions"`
}
