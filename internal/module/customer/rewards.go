package customer

import (
	"context"

	"github.com/raymondsugiarto/point-of-sale-api/internal/module/reward"
	"github.com/raymondsugiarto/point-of-sale-api/internal/pagination"
)

// Rewards lists what the customer can still redeem, cheapest first.
func (s *Service) Rewards(ctx context.Context, organizationID string) ([]reward.CustomerRewardOutput, error) {
	return s.shop.Rewards.ListForCustomer(ctx, organizationID)
}

// Redeem spends the signed-in customer's points on a reward. The response carries the redemption
// code to show the driver and the points left.
func (s *Service) Redeem(ctx context.Context, organizationID, userID, rewardID string) (reward.RedemptionOutput, error) {
	p, err := s.repo.FindByUser(ctx, organizationID, userID)
	if err != nil {
		return reward.RedemptionOutput{}, mapRepoErr(err)
	}
	return s.shop.Rewards.Redeem(ctx, organizationID, p.CustomerID, rewardID)
}

// Redemptions lists the customer's own redemptions, newest first.
func (s *Service) Redemptions(ctx context.Context, organizationID, userID string, in reward.ListRedemptionsInput) (pagination.ListOutput[reward.RedemptionOutput], error) {
	p, err := s.repo.FindByUser(ctx, organizationID, userID)
	if err != nil {
		return pagination.ListOutput[reward.RedemptionOutput]{}, mapRepoErr(err)
	}
	return s.shop.Rewards.ListRedemptionsOf(ctx, organizationID, p.CustomerID, in)
}
