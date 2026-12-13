package organization

import (
	"time"

	"github.com/raymondsugiarto/point-of-sale-api/internal/pagination"
)

// ViewSummary is the ?view= value of GET /organizations that returns the monitoring numbers.
const ViewSummary = "summary"

// ListOrganizationsInput is the query of GET /organizations: ?page=&page_size=&search=&status=&view=
type ListOrganizationsInput struct {
	pagination.Input
	Search string `query:"search" validate:"omitempty,max=100"`
	Status string `query:"status" validate:"omitempty,oneof=active inactive"`
	View   string `query:"view"   validate:"omitempty,oneof=summary"`
}

// CreateOrganizationInput is the body of POST /organizations.
type CreateOrganizationInput struct {
	Name     string `json:"name"     validate:"required,max=255"`
	Domain   string `json:"domain"   validate:"required,max=255"`
	Timezone string `json:"timezone" validate:"omitempty,max=64"`
}

// UpdateOrganizationInput is the body of PATCH /organizations/:id. Pointers tell "not sent" from
// "sent empty"; an empty origin clears the organization's domain.
type UpdateOrganizationInput struct {
	Name     *string `json:"name"     validate:"omitempty,max=255"`
	Timezone *string `json:"timezone" validate:"omitempty,max=64"`
	Status   *string `json:"status"   validate:"omitempty,oneof=active inactive"`
	Origin   *string `json:"origin"   validate:"omitempty,max=255"`
}

// OrganizationOutput is one organization.
type OrganizationOutput struct {
	ID        string     `json:"id"`
	Code      string     `json:"code"`
	Name      string     `json:"name"`
	Origin    string     `json:"origin"`
	Timezone  string     `json:"timezone"`
	Status    string     `json:"status"`
	UserCount int64      `json:"user_count"`
	CreatedAt *time.Time `json:"created_at"`
}

func toOrganizationOutput(r Row) OrganizationOutput {
	return OrganizationOutput{
		ID: r.ID, Code: r.Code, Name: r.Name, Origin: r.Origin, Timezone: r.Timezone,
		Status: r.Status, UserCount: r.UserCount, CreatedAt: r.CreatedAt,
	}
}

func toOrganizationOutputs(rows []Row) []OrganizationOutput {
	out := make([]OrganizationOutput, 0, len(rows))
	for _, r := range rows {
		out = append(out, toOrganizationOutput(r))
	}
	return out
}

// SummaryOutput is GET /organizations?view=summary: the monitoring numbers across organizations.
type SummaryOutput struct {
	Organizations         int64 `json:"organizations"`
	ActiveOrganizations   int64 `json:"active_organizations"`
	InactiveOrganizations int64 `json:"inactive_organizations"`
	StaffUsers            int64 `json:"staff_users"`
}

// BrandingOutput is GET /branding: the organization of the domain the browser is on, shown on the
// login page before anyone signs in. Organization is null on a domain that belongs to none.
type BrandingOutput struct {
	Organization *BrandingOrganization `json:"organization"`
}

// BrandingOrganization is the public identity of one organization.
type BrandingOrganization struct {
	ID       string `json:"id"`
	Code     string `json:"code"`
	Name     string `json:"name"`
	Origin   string `json:"origin"`
	Timezone string `json:"timezone"`
}
