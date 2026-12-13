package organization

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/raymondsugiarto/point-of-sale-api/internal/apperror"
	"github.com/raymondsugiarto/point-of-sale-api/internal/module/access"
	"github.com/raymondsugiarto/point-of-sale-api/internal/pagination"
)

// Service holds the organization rules of the Platform Console.
type Service struct {
	repo Repository
	now  func() time.Time // injectable clock for tests
}

// NewService builds the service with a UTC clock.
func NewService(repo Repository) *Service {
	return &Service{repo: repo, now: func() time.Time { return time.Now().UTC() }}
}

func fieldError(field, msg string) error {
	return apperror.Validation([]apperror.ErrorDetail{{Field: field, Message: msg}})
}

func normalizeName(raw string) (string, error) {
	name := strings.Join(strings.Fields(raw), " ")
	if name == "" {
		return "", fieldError("name", "is required")
	}
	if len(name) > 255 {
		return "", fieldError("name", "must be at most 255 characters")
	}
	return name, nil
}

func normalizeTimezone(raw string) (string, error) {
	tz := strings.TrimSpace(raw)
	if tz == "" {
		return DefaultTimezone, nil
	}
	if _, err := time.LoadLocation(tz); err != nil {
		return "", fieldError("timezone", "must be an IANA time zone, e.g. Asia/Jakarta")
	}
	return tz, nil
}

// normalizeDomain returns the stored form of a domain; "" is allowed when allowEmpty (clears it).
func normalizeDomain(raw string, allowEmpty bool) (string, error) {
	if strings.TrimSpace(raw) == "" && allowEmpty {
		return "", nil
	}
	host, ok := NormalizeOrigin(raw)
	if !ok {
		return "", fieldError("domain", "must be a domain such as kopi.contoh.id")
	}
	return host, nil
}

// List returns one page of organizations, newest first.
func (s *Service) List(ctx context.Context, in ListOrganizationsInput) (pagination.ListOutput[OrganizationOutput], error) {
	in.Normalize()
	rows, total, err := s.repo.List(ctx, ListParams{
		Search: strings.TrimSpace(in.Search),
		Status: in.Status,
		Offset: in.Offset(),
		Limit:  in.PageSize,
	})
	if err != nil {
		return pagination.ListOutput[OrganizationOutput]{}, mapRepoErr(err)
	}
	return pagination.NewList(toOrganizationOutputs(rows), in.Input, total), nil
}

// Get returns one organization, or a 404 error.
func (s *Service) Get(ctx context.Context, id string) (OrganizationOutput, error) {
	row, err := s.repo.GetRow(ctx, id)
	if err != nil {
		return OrganizationOutput{}, mapRepoErr(err)
	}
	return toOrganizationOutput(row), nil
}

// Summary returns the monitoring numbers (GET /organizations?view=summary).
func (s *Service) Summary(ctx context.Context) (SummaryOutput, error) {
	sum, err := s.repo.Summary(ctx)
	if err != nil {
		return SummaryOutput{}, mapRepoErr(err)
	}
	return SummaryOutput{
		Organizations: sum.Organizations, ActiveOrganizations: sum.Active,
		InactiveOrganizations: sum.Inactive, StaffUsers: sum.StaffUsers,
	}, nil
}

// Create adds an active organization with its own domain (409 when taken) and its built-in ADMIN
// and DRIVER roles. It starts without users; the first one is added with POST
// /organizations/:id/users and gets the ADMIN role.
func (s *Service) Create(ctx context.Context, in CreateOrganizationInput) (OrganizationOutput, error) {
	name, err := normalizeName(in.Name)
	if err != nil {
		return OrganizationOutput{}, err
	}
	host, err := normalizeDomain(in.Domain, false)
	if err != nil {
		return OrganizationOutput{}, err
	}
	tz, err := normalizeTimezone(in.Timezone)
	if err != nil {
		return OrganizationOutput{}, err
	}

	id := uuid.NewString()
	now := s.now()
	org := Organization{
		ID: id, Code: "ORG-" + strings.ToUpper(id[:8]), Name: name, Origin: host,
		Timezone: tz, Status: StatusActive, CreatedAt: &now, UpdatedAt: &now,
	}
	if err := s.repo.Create(ctx, org); err != nil {
		return OrganizationOutput{}, mapRepoErr(err)
	}
	return s.Get(ctx, id)
}

// Update changes only the fields set in in (PATCH semantics). An empty origin clears the domain.
func (s *Service) Update(ctx context.Context, id string, in UpdateOrganizationInput) (OrganizationOutput, error) {
	org, err := s.repo.Get(ctx, id)
	if err != nil {
		return OrganizationOutput{}, mapRepoErr(err)
	}
	if in.Name != nil {
		if org.Name, err = normalizeName(*in.Name); err != nil {
			return OrganizationOutput{}, err
		}
	}
	if in.Timezone != nil {
		if org.Timezone, err = normalizeTimezone(*in.Timezone); err != nil {
			return OrganizationOutput{}, err
		}
	}
	if in.Status != nil {
		org.Status = *in.Status
	}
	if in.Origin != nil {
		if org.Origin, err = normalizeDomain(*in.Origin, true); err != nil {
			return OrganizationOutput{}, err
		}
	}
	now := s.now()
	org.UpdatedAt = &now
	if err := s.repo.Update(ctx, org); err != nil {
		return OrganizationOutput{}, mapRepoErr(err)
	}
	return s.Get(ctx, id)
}

// mapRepoErr is the one place where storage errors become client-facing errors.
func mapRepoErr(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ErrNotFound):
		return apperror.NotFound("organization not found")
	case errors.Is(err, ErrOriginTaken):
		return apperror.Conflict("domain is already used by another organization")
	case errors.Is(err, access.ErrRootMissing):
		return apperror.Internal(err) // the access catalogue was never seeded: run `server seed access`
	default:
		return apperror.Internal(err)
	}
}
