package customer

import (
	"context"
	"testing"

	"github.com/raymondsugiarto/point-of-sale-api/internal/apperror"
	"github.com/raymondsugiarto/point-of-sale-api/internal/module/driver"
	"github.com/raymondsugiarto/point-of-sale-api/internal/module/item"
	"github.com/raymondsugiarto/point-of-sale-api/internal/module/order"
	"github.com/raymondsugiarto/point-of-sale-api/internal/module/reward"
	"github.com/raymondsugiarto/point-of-sale-api/internal/pagination"
)

type fakeCatalogue struct{ got item.ListItemsInput }

func (f *fakeCatalogue) List(_ context.Context, _ string, in item.ListItemsInput) (pagination.ListOutput[item.ItemOutput], error) {
	f.got = in
	return pagination.ListOutput[item.ItemOutput]{Items: []item.ItemOutput{{
		ID: "matcha", Name: "Matcha", CategoryName: "Non-kopi", Price: 25000, CostPrice: 10000, Commission: 1000,
		Variants: []item.ItemVariantOutput{{ID: "straw", Name: "Strawberry", IsActive: true, ExtraPrice: 3000}, {ID: "old", Name: "Lama", IsActive: false}},
	}}}, nil
}

type fakeOrders struct {
	customerID, driverID string
	in                   order.CreateCustomerOrderInput
}

func (f *fakeOrders) CreateForCustomer(_ context.Context, _, customerID, driverID string, in order.CreateCustomerOrderInput) (order.OrderOutput, error) {
	f.customerID, f.driverID, f.in = customerID, driverID, in
	return order.OrderOutput{ID: "o1", Status: order.StatusPending}, nil
}

func (f *fakeOrders) ListForCustomer(_ context.Context, _, customerID string, _ order.ListOrdersInput) (pagination.ListOutput[order.OrderOutput], error) {
	f.customerID = customerID
	return pagination.ListOutput[order.OrderOutput]{}, nil
}

type fakeDrivers struct{ byToken map[string]driver.Located }

func (f fakeDrivers) ByQRToken(_ context.Context, token string) (driver.Located, error) {
	if l, ok := f.byToken[token]; ok {
		return l, nil
	}
	return driver.Located{}, apperror.NotFound("driver not found")
}

func shopSvc() (*Service, *fakeRepo, *fakeOrders, *fakeCatalogue) {
	repo := &fakeRepo{profiles: map[string]Profile{
		"+6281234567890": {CustomerID: "c1", UserID: "u1", FullName: "Budi", PhoneNumber: "+6281234567890", PointsBalance: 120},
	}}
	svc, _ := newSvc(repo, fakeDomain{org: activeOrg()})
	orders, cat := &fakeOrders{}, &fakeCatalogue{}
	svc.WithShop(Shop{
		Catalogue: cat, Orders: orders,
		Drivers: fakeDrivers{byToken: map[string]driver.Located{
			"tok":   {OrganizationID: "org-1", UserID: "d1", Name: "Kang Budi"},
			"other": {OrganizationID: "org-2", UserID: "d2", Name: "Lain"},
		}},
	})
	return svc, repo, orders, cat
}

func TestService_SignIn(t *testing.T) {
	t.Parallel()
	svc, _, _, _ := shopSvc()
	out, err := svc.SignIn(context.Background(), "localhost", SignInCustomerInput{PhoneNumber: "0812-3456-7890"})
	if err != nil || out.Customer.PointsBalance != 120 || out.Token == "" {
		t.Fatalf("sign in: %+v, %v", out, err)
	}
	if _, err := svc.SignIn(context.Background(), "localhost", SignInCustomerInput{PhoneNumber: "081999999999"}); codeOf(err) != apperror.CodeNotFound {
		t.Fatalf("unknown number: %v", err)
	}
	if _, err := svc.SignIn(context.Background(), "localhost", SignInCustomerInput{PhoneNumber: "12"}); codeOf(err) != apperror.CodeValidation {
		t.Fatalf("bad number: %v", err)
	}
	noOrg, _ := newSvc(&fakeRepo{}, fakeDomain{})
	if _, err := noOrg.SignIn(context.Background(), "unknown", SignInCustomerInput{PhoneNumber: "081234567890"}); codeOf(err) != apperror.CodeNotFound {
		t.Fatalf("unknown domain: %v", err)
	}

}

func TestService_MeAndItems(t *testing.T) {
	t.Parallel()
	svc, _, _, cat := shopSvc()
	me, err := svc.Me(context.Background(), "org-1", "u1")
	if err != nil || me.FullName != "Budi" || me.PointsBalance != 120 {
		t.Fatalf("me: %+v, %v", me, err)
	}
	items, err := svc.Items(context.Background(), "org-1")
	if err != nil || len(items) != 1 {
		t.Fatalf("items: %+v, %v", items, err)
	}
	if cat.got.IsActive == nil || !*cat.got.IsActive {
		t.Fatal("the catalogue must be asked for active items only")
	}
	if len(items[0].Variants) != 1 || items[0].Variants[0].Name != "Strawberry" || items[0].Variants[0].ExtraPrice != 3000 {
		t.Fatalf("inactive variants must be hidden: %+v", items[0].Variants)
	}
}

func TestService_PlaceOrder(t *testing.T) {
	t.Parallel()
	svc, _, orders, _ := shopSvc()
	lines := []order.OrderLineInput{{ItemID: "matcha", VariantID: "straw", Qty: 2}}

	out, err := svc.PlaceOrder(context.Background(), "org-1", "u1", PlaceOrderInput{QRToken: "tok", Notes: "dingin", Items: lines})
	if err != nil || out.Status != order.StatusPending {
		t.Fatalf("place order: %+v, %v", out, err)
	}
	if orders.customerID != "c1" || orders.driverID != "d1" || orders.in.Notes != "dingin" || len(orders.in.Items) != 1 {
		t.Fatalf("order passed on = %+v / %s / %s", orders.in, orders.customerID, orders.driverID)
	}

	for name, token := range map[string]string{"unknown token": "nope", "driver of another organization": "other"} {
		_, err := svc.PlaceOrder(context.Background(), "org-1", "u1", PlaceOrderInput{QRToken: token, Items: lines})
		if codeOf(err) != apperror.CodeValidation {
			t.Errorf("%s: got %v, want a validation error", name, err)
		}
	}
	if _, err := svc.PlaceOrder(context.Background(), "org-1", "ghost", PlaceOrderInput{QRToken: "tok", Items: lines}); codeOf(err) != apperror.CodeNotFound {
		t.Fatalf("customer gone: %v", err)
	}
}

func TestService_DriverInfo(t *testing.T) {
	t.Parallel()
	svc, _, _, _ := shopSvc()
	info, err := svc.DriverInfo(context.Background(), "localhost", "tok")
	if err != nil || info.DriverName != "Kang Budi" || info.OrganizationName != "Brewstory" {
		t.Fatalf("info: %+v, %v", info, err)
	}
	// A token of another organization is not revealed on this domain.
	if _, err := svc.DriverInfo(context.Background(), "localhost", "other"); codeOf(err) != apperror.CodeNotFound {
		t.Fatalf("other organization's token: %v", err)
	}
	if _, err := svc.DriverInfo(context.Background(), "localhost", "nope"); codeOf(err) != apperror.CodeNotFound {
		t.Fatalf("unknown token: %v", err)
	}
}

func TestService_AdminListAndGet(t *testing.T) {
	t.Parallel()
	svc, _, _, _ := shopSvc()
	out, err := svc.List(context.Background(), "org-1", ListCustomersInput{})
	if err != nil || len(out.Items) != 1 || out.Items[0].PointsBalance != 120 || out.Items[0].OrdersCount != 2 {
		t.Fatalf("list: %+v, %v", out, err)
	}
	if out, _ = svc.List(context.Background(), "org-1", ListCustomersInput{Search: "zzz"}); len(out.Items) != 0 {
		t.Fatalf("search: %+v", out.Items)
	}
	one, err := svc.Get(context.Background(), "org-1", "c1")
	if err != nil || one.FullName != "Budi" || one.TotalSpent != 50000 {
		t.Fatalf("get: %+v, %v", one, err)
	}
	if _, err := svc.Get(context.Background(), "org-1", "ghost"); codeOf(err) != apperror.CodeNotFound {
		t.Fatalf("missing: %v", err)
	}
}

type fakeRewards struct{ customerID, rewardID string }

func (f *fakeRewards) ListForCustomer(context.Context, string) ([]reward.CustomerRewardOutput, error) {
	return []reward.CustomerRewardOutput{{ID: "r1", Name: "Mug", PointsCost: 60}}, nil
}

func (f *fakeRewards) Redeem(_ context.Context, _, customerID, rewardID string) (reward.RedemptionOutput, error) {
	f.customerID, f.rewardID = customerID, rewardID
	return reward.RedemptionOutput{Code: "RDM-1"}, nil
}

func (f *fakeRewards) ListRedemptionsOf(_ context.Context, _, customerID string, _ reward.ListRedemptionsInput) (pagination.ListOutput[reward.RedemptionOutput], error) {
	f.customerID = customerID
	return pagination.ListOutput[reward.RedemptionOutput]{}, nil
}

func TestService_Rewards(t *testing.T) {
	t.Parallel()
	svc, _, _, _ := shopSvc()
	rewards := &fakeRewards{}
	svc.shop.Rewards = rewards

	list, err := svc.Rewards(context.Background(), "org-1")
	if err != nil || len(list) != 1 {
		t.Fatalf("rewards: %+v, %v", list, err)
	}
	// The redemption is made for the signed-in customer's profile, not for an id sent by the caller.
	out, err := svc.Redeem(context.Background(), "org-1", "u1", "r1")
	if err != nil || out.Code != "RDM-1" || rewards.customerID != "c1" || rewards.rewardID != "r1" {
		t.Fatalf("redeem: %+v, %v (%+v)", out, err, rewards)
	}
	if _, err := svc.Redeem(context.Background(), "org-1", "ghost", "r1"); codeOf(err) != apperror.CodeNotFound {
		t.Fatalf("customer gone: %v", err)
	}
	if _, err := svc.Redemptions(context.Background(), "org-1", "u1", reward.ListRedemptionsInput{}); err != nil {
		t.Fatalf("redemptions: %v", err)
	}
}
