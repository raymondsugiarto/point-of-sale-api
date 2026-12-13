package reward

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

// Service holds the reward rules. Every method works inside one organization (the caller's).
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
		return "", fieldError("name", "must be at most 255")
	}
	return name, nil
}

// itemRule: a reward with an item hands over at least one of it; one without hands over none.
func itemRule(itemID string, qty int) (int, error) {
	switch {
	case itemID != "" && qty < 1:
		return 0, fieldError("item_qty", "must be at least 1 when the reward has an item")
	case itemID == "":
		return 0, nil
	}
	return qty, nil
}

// List returns one page of rewards for the Admin Console, cheapest first.
func (s *Service) List(ctx context.Context, organizationID string, in ListRewardsInput) (pagination.ListOutput[RewardOutput], error) {
	in.Normalize()
	rows, total, err := s.repo.List(ctx, ListParams{
		OrganizationID: organizationID, Search: strings.TrimSpace(in.Search), IsActive: in.IsActive,
		Offset: in.Offset(), Limit: in.PageSize,
	})
	if err != nil {
		return pagination.ListOutput[RewardOutput]{}, mapRepoErr(err)
	}
	items := make([]RewardOutput, 0, len(rows))
	for _, r := range rows {
		items = append(items, toRewardOutput(r))
	}
	return pagination.NewList(items, in.Input, total), nil
}

// Get returns one reward, or a 404 error.
func (s *Service) Get(ctx context.Context, organizationID, id string) (RewardOutput, error) {
	r, err := s.repo.Get(ctx, organizationID, id)
	if err != nil {
		return RewardOutput{}, mapRepoErr(err)
	}
	return toRewardOutput(r), nil
}

// Create adds a reward (active unless is_active is false). The name must be unused (409) and the item
// must exist (422).
func (s *Service) Create(ctx context.Context, organizationID string, in CreateRewardInput) (RewardOutput, error) {
	name, err := normalizeName(in.Name)
	if err != nil {
		return RewardOutput{}, err
	}
	qty, err := itemRule(in.ItemID, in.ItemQty)
	if err != nil {
		return RewardOutput{}, err
	}
	now := s.now()
	rw := Reward{
		ID: uuid.NewString(), OrganizationID: organizationID, Name: name, Description: strings.TrimSpace(in.Description),
		ItemID: in.ItemID, ItemQty: qty, PointsCost: in.PointsCost, Stock: in.Stock,
		IsActive: in.IsActive == nil || *in.IsActive, CreatedAt: &now, UpdatedAt: &now,
	}
	if err := s.repo.Create(ctx, rw); err != nil {
		return RewardOutput{}, mapRepoErr(err)
	}
	return s.Get(ctx, organizationID, rw.ID)
}

// Update changes only the fields set in in (PATCH semantics).
func (s *Service) Update(ctx context.Context, organizationID, id string, in UpdateRewardInput) (RewardOutput, error) {
	cur, err := s.repo.Get(ctx, organizationID, id)
	if err != nil {
		return RewardOutput{}, mapRepoErr(err)
	}
	rw := cur.Reward
	if in.Name != nil {
		if rw.Name, err = normalizeName(*in.Name); err != nil {
			return RewardOutput{}, err
		}
	}
	if in.Description != nil {
		rw.Description = strings.TrimSpace(*in.Description)
	}
	if in.ItemID != nil {
		rw.ItemID = *in.ItemID
	}
	if in.ItemQty != nil {
		rw.ItemQty = *in.ItemQty
	}
	if rw.ItemQty, err = itemRule(rw.ItemID, rw.ItemQty); err != nil {
		return RewardOutput{}, err
	}
	if in.PointsCost != nil {
		rw.PointsCost = *in.PointsCost
	}
	if in.Stock != nil {
		if *in.Stock == NoStockLimit {
			rw.Stock = nil
		} else {
			rw.Stock = in.Stock
		}
	}
	if in.IsActive != nil {
		rw.IsActive = *in.IsActive
	}
	now := s.now()
	rw.UpdatedAt = &now
	if err := s.repo.Update(ctx, rw); err != nil {
		return RewardOutput{}, mapRepoErr(err)
	}
	return s.Get(ctx, organizationID, id)
}

// Delete removes a reward (soft). Redemptions already made keep their snapshot.
func (s *Service) Delete(ctx context.Context, organizationID, id string) error {
	return mapRepoErr(s.repo.Delete(ctx, organizationID, id, s.now()))
}

// ListForCustomer returns the rewards a customer can still redeem, cheapest first.
func (s *Service) ListForCustomer(ctx context.Context, organizationID string) ([]CustomerRewardOutput, error) {
	rows, _, err := s.repo.List(ctx, ListParams{
		OrganizationID: organizationID, Redeemable: true, Limit: pagination.MaxPageSize,
	})
	if err != nil {
		return nil, mapRepoErr(err)
	}
	out := make([]CustomerRewardOutput, 0, len(rows))
	for _, r := range rows {
		out = append(out, toCustomerOutput(r))
	}
	return out, nil
}

// Redeem spends the customer's points on a reward: 422 when the reward is gone, inactive or out of
// stock, 409 when the points are not enough.
func (s *Service) Redeem(ctx context.Context, organizationID, customerID, rewardID string) (RedemptionOutput, error) {
	row, err := s.repo.Redeem(ctx, RedeemInput{
		OrganizationID: organizationID, CustomerID: customerID, RewardID: rewardID,
		RedemptionID: uuid.NewString(), MutationID: uuid.NewString(), Now: s.now(),
	})
	if err != nil {
		return RedemptionOutput{}, mapRepoErr(err)
	}
	return toRedemptionOutput(row), nil
}

// ListRedemptions returns one page of the organization's redemptions, newest first (Admin Console).
func (s *Service) ListRedemptions(ctx context.Context, organizationID string, in ListRedemptionsInput) (pagination.ListOutput[RedemptionOutput], error) {
	return s.redemptions(ctx, RedemptionParams{OrganizationID: organizationID}, in)
}

// ListRedemptionsOf returns one page of a customer's own redemptions, newest first.
func (s *Service) ListRedemptionsOf(ctx context.Context, organizationID, customerID string, in ListRedemptionsInput) (pagination.ListOutput[RedemptionOutput], error) {
	return s.redemptions(ctx, RedemptionParams{OrganizationID: organizationID, CustomerID: customerID}, in)
}

func (s *Service) redemptions(ctx context.Context, p RedemptionParams, in ListRedemptionsInput) (pagination.ListOutput[RedemptionOutput], error) {
	in.Normalize()
	p.Offset, p.Limit = in.Offset(), in.PageSize
	rows, total, err := s.repo.ListRedemptions(ctx, p)
	if err != nil {
		return pagination.ListOutput[RedemptionOutput]{}, mapRepoErr(err)
	}
	items := make([]RedemptionOutput, 0, len(rows))
	for _, r := range rows {
		items = append(items, toRedemptionOutput(r))
	}
	return pagination.NewList(items, in.Input, total), nil
}

// mapRepoErr is the one place where storage errors become client-facing errors.
func mapRepoErr(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ErrNotFound):
		return apperror.NotFound("reward not found")
	case errors.Is(err, ErrNameTaken):
		return apperror.Conflict("a reward with this name already exists")
	case errors.Is(err, ErrItemNotFound):
		return fieldError("item_id", "must be an item of this organization")
	case errors.Is(err, ErrInactive):
		return fieldError("reward_id", "this reward is not available")
	case errors.Is(err, ErrOutOfStock):
		return fieldError("reward_id", "this reward is out of stock")
	case errors.Is(err, ErrInsufficientPoints):
		return apperror.Conflict("not enough points for this reward")
	case errors.Is(err, ErrCustomerNotFound):
		return apperror.NotFound("customer not found")
	case errors.Is(err, database.ErrOrganizationNotFound):
		return apperror.NotFound("organization not found")
	default:
		return apperror.Internal(err)
	}
}
