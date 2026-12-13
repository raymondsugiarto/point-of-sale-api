package user

import "time"

// Naming convention:
//   - <Action><Entity>Input  = payload the handler receives (body, query, path)
//   - <Entity>Output         = what the handler returns inside "data"

// CreateStaffInput is the body of POST /organizations/:organization_id/users.
type CreateStaffInput struct {
	FullName    string   `json:"full_name"    validate:"required,max=255"`
	Email       string   `json:"email"        validate:"required,max=320"`
	PhoneNumber string   `json:"phone_number" validate:"required,max=32"`
	Password    string   `json:"password"     validate:"required,min=8,max=72"`
	RoleIDs     []string `json:"role_ids"     validate:"omitempty,dive,uuid"`
}

// UpdateStaffInput is the body of PATCH /organizations/:organization_id/users/:id.
// Only the password can change here (set by a platform user, no current password needed).
type UpdateStaffInput struct {
	Password string `json:"password" validate:"required,min=8,max=72"`
}

// StaffOutput is one staff user of an organization.
type StaffOutput struct {
	ID          string     `json:"id"`
	FullName    string     `json:"full_name"`
	Email       string     `json:"email"`
	PhoneNumber string     `json:"phone_number"` // local form, e.g. 081234567890
	Status      string     `json:"status"`
	Roles       []string   `json:"roles"`
	LastLoginAt *time.Time `json:"last_login_at"`
	CreatedAt   *time.Time `json:"created_at"`
}

func toStaffOutput(r StaffRow) StaffOutput {
	roles := r.Roles
	if roles == nil {
		roles = []string{}
	}
	return StaffOutput{
		ID: r.ID, FullName: r.FullName, Email: r.Email, PhoneNumber: r.PhoneNumber,
		Status: r.Status, Roles: roles, LastLoginAt: r.LastLoginAt, CreatedAt: r.CreatedAt,
	}
}

func toStaffOutputs(rows []StaffRow) []StaffOutput {
	out := make([]StaffOutput, 0, len(rows))
	for _, r := range rows {
		out = append(out, toStaffOutput(r))
	}
	return out
}
