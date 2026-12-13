package reward

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/raymondsugiarto/point-of-sale-api/internal/apperror"
)

// fakeRepo is an in-memory store with the same rules as the GORM repository.
type fakeRepo struct {
	rewards     map[string]Reward
	items       map[string]string
	balance     map[string]int64
	redemptions []RedemptionRow
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{
		rewards:     map[string]Reward{},
		items:       map[string]string{"latte": "Es Latte"},
		balance:     map[string]int64{"c1": 100},
		redemptions: nil,
	}
}

func (r *fakeRepo) row(rw Reward) Row { return Row{Reward: rw, ItemName: r.items[rw.ItemID]} }

func (r *fakeRepo) List(_ context.Context, p ListParams) ([]Row, int64, error) {
	var out []Row
	for _, rw := range r.rewards {
		if p.Redeemable && (!rw.IsActive || (rw.Stock != nil && *rw.Stock <= 0)) {
			continue
		}
		out = append(out, r.row(rw))
	}
	return out, int64(len(out)), nil
}

func (r *fakeRepo) Get(_ context.Context, _, id string) (Row, error) {
	rw, ok := r.rewards[id]
	if !ok {
		return Row{}, ErrNotFound
	}
	return r.row(rw), nil
}

func (r *fakeRepo) check(rw Reward) error {
	for _, o := range r.rewards {
		if o.ID != rw.ID && strings.EqualFold(o.Name, rw.Name) {
			return ErrNameTaken
		}
	}
	if _, ok := r.items[rw.ItemID]; rw.ItemID != "" && !ok {
		return ErrItemNotFound
	}
	return nil
}

func (r *fakeRepo) Create(_ context.Context, rw Reward) error {
	if err := r.check(rw); err != nil {
		return err
	}
	r.rewards[rw.ID] = rw
	return nil
}

func (r *fakeRepo) Update(_ context.Context, rw Reward) error {
	if _, ok := r.rewards[rw.ID]; !ok {
		return ErrNotFound
	}
	if err := r.check(rw); err != nil {
		return err
	}
	r.rewards[rw.ID] = rw
	return nil
}

func (r *fakeRepo) Delete(_ context.Context, _, id string, _ time.Time) error {
	if _, ok := r.rewards[id]; !ok {
		return ErrNotFound
	}
	delete(r.rewards, id)
	return nil
}

func (r *fakeRepo) Redeem(_ context.Context, in RedeemInput) (RedemptionRow, error) {
	rw, ok := r.rewards[in.RewardID]
	switch {
	case !ok:
		return RedemptionRow{}, ErrNotFound
	case !rw.IsActive:
		return RedemptionRow{}, ErrInactive
	case rw.Stock != nil && *rw.Stock <= 0:
		return RedemptionRow{}, ErrOutOfStock
	case r.balance[in.CustomerID] < rw.PointsCost:
		return RedemptionRow{}, ErrInsufficientPoints
	}
	r.balance[in.CustomerID] -= rw.PointsCost
	if rw.Stock != nil {
		left := *rw.Stock - 1
		rw.Stock = &left
		r.rewards[rw.ID] = rw
	}
	after := r.balance[in.CustomerID]
	row := RedemptionRow{Redemption: Redemption{
		ID: in.RedemptionID, Code: "RDM-1", CustomerID: in.CustomerID, RewardID: rw.ID, RewardName: rw.Name,
		PointsSpent: rw.PointsCost, Status: StatusRedeemed, RedeemedAt: &in.Now,
	}, BalanceAfter: &after}
	r.redemptions = append(r.redemptions, row)
	return row, nil
}

func (r *fakeRepo) ListRedemptions(_ context.Context, p RedemptionParams) ([]RedemptionRow, int64, error) {
	var out []RedemptionRow
	for _, red := range r.redemptions {
		if p.CustomerID == "" || red.CustomerID == p.CustomerID {
			out = append(out, red)
		}
	}
	return out, int64(len(out)), nil
}

func codeOf(err error) apperror.Code {
	var appErr *apperror.Error
	if errors.As(err, &appErr) {
		return appErr.Code
	}
	return ""
}

func TestService_CreateRules(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc := NewService(newFakeRepo())

	free, err := svc.Create(ctx, "org-1", CreateRewardInput{Name: "  Es   Latte Gratis ", ItemID: "latte", ItemQty: 1, PointsCost: 50})
	if err != nil || free.Name != "Es Latte Gratis" || !free.IsActive || free.ItemName != "Es Latte" || free.Stock != nil {
		t.Fatalf("create: %+v, %v", free, err)
	}

	tests := []struct {
		name string
		in   CreateRewardInput
		want apperror.Code
	}{
		{"empty name", CreateRewardInput{Name: " ", PointsCost: 10}, apperror.CodeValidation},
		{"name taken, case-insensitive", CreateRewardInput{Name: "es latte gratis", PointsCost: 10}, apperror.CodeConflict},
		{"unknown item", CreateRewardInput{Name: "A", ItemID: "ghost", ItemQty: 1, PointsCost: 10}, apperror.CodeValidation},
		{"item without a quantity", CreateRewardInput{Name: "B", ItemID: "latte", PointsCost: 10}, apperror.CodeValidation},
		{"no item is fine", CreateRewardInput{Name: "Diskon", ItemQty: 5, PointsCost: 10}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := svc.Create(ctx, "org-1", tt.in); codeOf(err) != tt.want {
				t.Fatalf("code = %q (err %v), want %q", codeOf(err), err, tt.want)
			}
		})
	}
}

func TestService_UpdateStockAndItem(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc := NewService(newFakeRepo())
	stock := 3
	rw, err := svc.Create(ctx, "org-1", CreateRewardInput{Name: "Mug", PointsCost: 80, Stock: &stock})
	if err != nil || rw.Stock == nil || *rw.Stock != 3 {
		t.Fatalf("create: %+v, %v", rw, err)
	}

	unlimited, cost := NoStockLimit, int64(90)
	out, err := svc.Update(ctx, "org-1", rw.ID, UpdateRewardInput{Stock: &unlimited, PointsCost: &cost})
	if err != nil || out.Stock != nil || out.PointsCost != 90 {
		t.Fatalf("unlimited: %+v, %v", out, err)
	}
	// An item needs a quantity; clearing the item resets the quantity.
	item := "latte"
	if _, err := svc.Update(ctx, "org-1", rw.ID, UpdateRewardInput{ItemID: &item}); codeOf(err) != apperror.CodeValidation {
		t.Fatalf("item without quantity: %v", err)
	}
	qty, none := 2, ""
	if out, err = svc.Update(ctx, "org-1", rw.ID, UpdateRewardInput{ItemID: &item, ItemQty: &qty}); err != nil || out.ItemQty != 2 {
		t.Fatalf("with item: %+v, %v", out, err)
	}
	if out, err = svc.Update(ctx, "org-1", rw.ID, UpdateRewardInput{ItemID: &none}); err != nil || out.ItemID != "" || out.ItemQty != 0 {
		t.Fatalf("clear item: %+v, %v", out, err)
	}
	if _, err := svc.Update(ctx, "org-1", "missing", UpdateRewardInput{PointsCost: &cost}); codeOf(err) != apperror.CodeNotFound {
		t.Fatalf("missing: %v", err)
	}
}

func TestService_Redeem(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := newFakeRepo()
	svc := NewService(repo)
	one := 1
	mug, _ := svc.Create(ctx, "org-1", CreateRewardInput{Name: "Mug", PointsCost: 60, Stock: &one})
	coffee, _ := svc.Create(ctx, "org-1", CreateRewardInput{Name: "Kopi", PointsCost: 500})
	off := false
	hidden, _ := svc.Create(ctx, "org-1", CreateRewardInput{Name: "Rahasia", PointsCost: 10, IsActive: &off})

	out, err := svc.Redeem(ctx, "org-1", "c1", mug.ID)
	if err != nil || out.PointsSpent != 60 || out.BalanceAfter == nil || *out.BalanceAfter != 40 || out.Status != StatusRedeemed {
		t.Fatalf("redeem: %+v, %v", out, err)
	}
	if _, err := svc.Redeem(ctx, "org-1", "c1", mug.ID); codeOf(err) != apperror.CodeValidation {
		t.Fatalf("out of stock: %v", err)
	}
	if _, err := svc.Redeem(ctx, "org-1", "c1", coffee.ID); codeOf(err) != apperror.CodeConflict {
		t.Fatalf("not enough points: %v", err)
	}
	if _, err := svc.Redeem(ctx, "org-1", "c1", hidden.ID); codeOf(err) != apperror.CodeValidation {
		t.Fatalf("inactive: %v", err)
	}
	if _, err := svc.Redeem(ctx, "org-1", "c1", "ghost"); codeOf(err) != apperror.CodeNotFound {
		t.Fatalf("unknown reward: %v", err)
	}
	if repo.balance["c1"] != 40 {
		t.Fatalf("balance = %d, want 40 (failed redemptions must not spend points)", repo.balance["c1"])
	}

	// Customers only see what they can still redeem; the lists keep each customer's own history.
	visible, err := svc.ListForCustomer(ctx, "org-1")
	if err != nil || len(visible) != 1 || visible[0].Name != "Kopi" {
		t.Fatalf("customer list: %+v, %v", visible, err)
	}
	mine, _ := svc.ListRedemptionsOf(ctx, "org-1", "c1", ListRedemptionsInput{})
	others, _ := svc.ListRedemptionsOf(ctx, "org-1", "c2", ListRedemptionsInput{})
	all, _ := svc.ListRedemptions(ctx, "org-1", ListRedemptionsInput{})
	if len(mine.Items) != 1 || len(others.Items) != 0 || len(all.Items) != 1 {
		t.Fatalf("redemptions: mine %d, others %d, all %d", len(mine.Items), len(others.Items), len(all.Items))
	}
}
