package itemcategory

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

// Service holds the item-category rules. Every method works inside one organization (the caller's).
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

// List returns one page of categories by name.
func (s *Service) List(ctx context.Context, organizationID string, in ListItemCategoriesInput) (pagination.ListOutput[ItemCategoryOutput], error) {
	in.Normalize()
	rows, total, err := s.repo.List(ctx, ListParams{
		OrganizationID: organizationID, Search: strings.TrimSpace(in.Search), Offset: in.Offset(), Limit: in.PageSize,
	})
	if err != nil {
		return pagination.ListOutput[ItemCategoryOutput]{}, mapRepoErr(err)
	}
	return pagination.NewList(toItemCategoryOutputs(rows), in.Input, total), nil
}

// Get returns one category, or a 404 error.
func (s *Service) Get(ctx context.Context, organizationID, id string) (ItemCategoryOutput, error) {
	c, err := s.repo.Get(ctx, organizationID, id)
	if err != nil {
		return ItemCategoryOutput{}, mapRepoErr(err)
	}
	return toItemCategoryOutput(c), nil
}

// Create adds a category; the name must be unused in the organization (409).
func (s *Service) Create(ctx context.Context, organizationID string, in CreateItemCategoryInput) (ItemCategoryOutput, error) {
	name, err := normalizeName(in.Name)
	if err != nil {
		return ItemCategoryOutput{}, err
	}
	now := s.now()
	c := ItemCategory{ID: uuid.NewString(), OrganizationID: organizationID, Name: name, CreatedAt: &now, UpdatedAt: &now}
	if err := s.repo.Create(ctx, c); err != nil {
		return ItemCategoryOutput{}, mapRepoErr(err)
	}
	return toItemCategoryOutput(c), nil
}

// Update changes only the fields set in in (PATCH semantics).
func (s *Service) Update(ctx context.Context, organizationID, id string, in UpdateItemCategoryInput) (ItemCategoryOutput, error) {
	c, err := s.repo.Get(ctx, organizationID, id)
	if err != nil {
		return ItemCategoryOutput{}, mapRepoErr(err)
	}
	if in.Name != nil {
		if c.Name, err = normalizeName(*in.Name); err != nil {
			return ItemCategoryOutput{}, err
		}
	}
	now := s.now()
	c.UpdatedAt = &now
	if err := s.repo.Update(ctx, c); err != nil {
		return ItemCategoryOutput{}, mapRepoErr(err)
	}
	return toItemCategoryOutput(c), nil
}

// Delete removes a category (soft). A category that still has items cannot be deleted (409).
func (s *Service) Delete(ctx context.Context, organizationID, id string) error {
	return mapRepoErr(s.repo.Delete(ctx, organizationID, id, s.now()))
}

// mapRepoErr is the one place where storage errors become client-facing errors.
func mapRepoErr(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ErrNotFound):
		return apperror.NotFound("item category not found")
	case errors.Is(err, ErrNameTaken):
		return apperror.Conflict("a category with this name already exists")
	case errors.Is(err, ErrInUse):
		return apperror.Conflict("category still has items; move or delete them first")
	case errors.Is(err, database.ErrOrganizationNotFound):
		return apperror.NotFound("organization not found")
	default:
		return apperror.Internal(err)
	}
}
