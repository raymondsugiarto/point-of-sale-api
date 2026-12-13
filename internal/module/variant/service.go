package variant

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/raymondsugiarto/point-of-sale-api/internal/apperror"
	"github.com/raymondsugiarto/point-of-sale-api/internal/database"
	"github.com/raymondsugiarto/point-of-sale-api/internal/pagination"
)

// Service holds the variant rules. Every method works inside one organization (the caller's).
type Service struct {
	repo Repository
	now  func() time.Time // injectable clock for tests
}

// NewService builds the service with a UTC clock.
func NewService(repo Repository) *Service {
	return &Service{repo: repo, now: func() time.Time { return time.Now().UTC() }}
}

func normalizeName(raw string) (string, error) {
	name := strings.Join(strings.Fields(raw), " ")
	if name == "" {
		return "", apperror.Validation([]apperror.ErrorDetail{{Field: "name", Message: "is required"}})
	}
	if len(name) > 255 {
		return "", apperror.Validation([]apperror.ErrorDetail{{Field: "name", Message: "must be at most 255"}})
	}
	return name, nil
}

// List returns one page of variants by name.
func (s *Service) List(ctx context.Context, organizationID string, in ListVariantsInput) (pagination.ListOutput[VariantOutput], error) {
	in.Normalize()
	rows, total, err := s.repo.List(ctx, ListParams{
		OrganizationID: organizationID, Search: strings.TrimSpace(in.Search), IsActive: in.IsActive,
		Offset: in.Offset(), Limit: in.PageSize,
	})
	if err != nil {
		return pagination.ListOutput[VariantOutput]{}, mapRepoErr(err)
	}
	return pagination.NewList(toVariantOutputs(rows), in.Input, total), nil
}

// Get returns one variant, or a 404 error.
func (s *Service) Get(ctx context.Context, organizationID, id string) (VariantOutput, error) {
	v, err := s.repo.Get(ctx, organizationID, id)
	if err != nil {
		return VariantOutput{}, mapRepoErr(err)
	}
	return toVariantOutput(v), nil
}

// Create adds a variant (active unless is_active is false); the name must be unused (409).
func (s *Service) Create(ctx context.Context, organizationID string, in CreateVariantInput) (VariantOutput, error) {
	name, err := normalizeName(in.Name)
	if err != nil {
		return VariantOutput{}, err
	}
	now := s.now()
	v := Variant{
		ID: uuid.NewString(), OrganizationID: organizationID, Name: name,
		IsActive: in.IsActive == nil || *in.IsActive, CreatedAt: &now, UpdatedAt: &now,
	}
	if err := s.repo.Create(ctx, v); err != nil {
		return VariantOutput{}, mapRepoErr(err)
	}
	return toVariantOutput(v), nil
}

// Update changes only the fields set in in (PATCH semantics).
func (s *Service) Update(ctx context.Context, organizationID, id string, in UpdateVariantInput) (VariantOutput, error) {
	v, err := s.repo.Get(ctx, organizationID, id)
	if err != nil {
		return VariantOutput{}, mapRepoErr(err)
	}
	if in.Name != nil {
		if v.Name, err = normalizeName(*in.Name); err != nil {
			return VariantOutput{}, err
		}
	}
	if in.IsActive != nil {
		v.IsActive = *in.IsActive
	}
	now := s.now()
	v.UpdatedAt = &now
	if err := s.repo.Update(ctx, v); err != nil {
		return VariantOutput{}, mapRepoErr(err)
	}
	return toVariantOutput(v), nil
}

// Delete removes a variant (soft). A variant still offered by an item cannot be deleted (409).
func (s *Service) Delete(ctx context.Context, organizationID, id string) error {
	return mapRepoErr(s.repo.Delete(ctx, organizationID, id, s.now()))
}

// mapRepoErr is the one place where storage errors become client-facing errors.
func mapRepoErr(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ErrNotFound):
		return apperror.NotFound("variant not found")
	case errors.Is(err, ErrNameTaken):
		return apperror.Conflict("a variant with this name already exists")
	case errors.Is(err, ErrInUse):
		return apperror.Conflict("variant is still offered by items; remove it from them first")
	case errors.Is(err, database.ErrOrganizationNotFound):
		return apperror.NotFound("organization not found")
	default:
		return apperror.Internal(err)
	}
}
