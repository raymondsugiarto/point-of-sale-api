package customer

import (
	"context"

	"github.com/raymondsugiarto/point-of-sale-api/internal/pagination"
)

// List returns one page of the organization's registered customers, newest first, with their points
// and order totals (Admin Console).
func (s *Service) List(ctx context.Context, organizationID string, in ListCustomersInput) (pagination.ListOutput[CustomerDetailOutput], error) {
	in.Normalize()
	rows, total, err := s.repo.List(ctx, ListParams{
		OrganizationID: organizationID, Search: in.Search, Offset: in.Offset(), Limit: in.PageSize,
	})
	if err != nil {
		return pagination.ListOutput[CustomerDetailOutput]{}, mapRepoErr(err)
	}
	items := make([]CustomerDetailOutput, 0, len(rows))
	for _, r := range rows {
		items = append(items, toDetailOutput(r))
	}
	return pagination.NewList(items, in.Input, total), nil
}

// Get returns one customer of the organization with their points and order totals.
func (s *Service) Get(ctx context.Context, organizationID, id string) (CustomerDetailOutput, error) {
	r, err := s.repo.Get(ctx, organizationID, id)
	if err != nil {
		return CustomerDetailOutput{}, mapRepoErr(err)
	}
	return toDetailOutput(r), nil
}
