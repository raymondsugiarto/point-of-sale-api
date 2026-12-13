package customer

import (
	"context"
	"errors"

	"github.com/raymondsugiarto/point-of-sale-api/internal/apperror"
	"github.com/raymondsugiarto/point-of-sale-api/internal/authn"
	"github.com/raymondsugiarto/point-of-sale-api/internal/module/driver"
	"github.com/raymondsugiarto/point-of-sale-api/internal/module/item"
	"github.com/raymondsugiarto/point-of-sale-api/internal/module/order"
	"github.com/raymondsugiarto/point-of-sale-api/internal/module/organization"
	"github.com/raymondsugiarto/point-of-sale-api/internal/module/reward"
	"github.com/raymondsugiarto/point-of-sale-api/internal/module/user"
	"github.com/raymondsugiarto/point-of-sale-api/internal/pagination"
)

// Catalogue lists the items of an organization. *item.Service satisfies it.
type Catalogue interface {
	List(ctx context.Context, organizationID string, in item.ListItemsInput) (pagination.ListOutput[item.ItemOutput], error)
}

// Orders records and lists customer orders. *order.Service satisfies it.
type Orders interface {
	CreateForCustomer(ctx context.Context, organizationID, customerID, driverID string, in order.CreateCustomerOrderInput) (order.OrderOutput, error)
	ListForCustomer(ctx context.Context, organizationID, customerID string, in order.ListOrdersInput) (pagination.ListOutput[order.OrderOutput], error)
}

// Drivers finds the driver a QR token points to. *driver.Service satisfies it.
type Drivers interface {
	ByQRToken(ctx context.Context, token string) (driver.Located, error)
}

// Rewards lists and redeems rewards. *reward.Service satisfies it.
type Rewards interface {
	ListForCustomer(ctx context.Context, organizationID string) ([]reward.CustomerRewardOutput, error)
	Redeem(ctx context.Context, organizationID, customerID, rewardID string) (reward.RedemptionOutput, error)
	ListRedemptionsOf(ctx context.Context, organizationID, customerID string, in reward.ListRedemptionsInput) (pagination.ListOutput[reward.RedemptionOutput], error)
}

// Shop is what the customer area reads and writes beyond sign-up: the catalogue, the orders and
// the driver behind a QR.
type Shop struct {
	Catalogue Catalogue
	Orders    Orders
	Drivers   Drivers
	Rewards   Rewards
}

// WithShop attaches the shop services to the service.
func (s *Service) WithShop(shop Shop) *Service {
	s.shop = shop
	return s
}

func output(p Profile) CustomerOutput {
	return CustomerOutput{ID: p.CustomerID, FullName: p.FullName, PhoneNumber: p.PhoneNumber, PointsBalance: p.PointsBalance}
}

// SignIn opens the session of the customer of the organization whose domain host is. The phone
// number is the only credential for now (PRD asks for a code later): anyone who knows a number can
// open that customer's session, which can order and see points but nothing else.
func (s *Service) SignIn(ctx context.Context, host string, in SignInCustomerInput) (SignUpCustomerOutput, error) {
	phone, err := user.NormalizePhone(in.PhoneNumber)
	if err != nil {
		return SignUpCustomerOutput{}, err
	}
	org, err := s.domain.Resolve(ctx, host)
	if err != nil {
		return SignUpCustomerOutput{}, apperror.Internal(err)
	}
	if org == nil || org.Status != organization.StatusActive {
		return SignUpCustomerOutput{}, apperror.NotFound("organization not found for this domain")
	}
	p, err := s.repo.FindByPhone(ctx, org.ID, phone)
	if err != nil {
		return SignUpCustomerOutput{}, mapRepoErr(err)
	}
	token, exp, err := s.issuer.IssueActor(p.UserID, org.ID, user.TypeCompany, authn.ActorCustomer)
	if err != nil {
		return SignUpCustomerOutput{}, apperror.Internal(err)
	}
	return SignUpCustomerOutput{Token: token, ExpiresAt: exp, Customer: output(p)}, nil
}

// Me returns the signed-in customer with their current points.
func (s *Service) Me(ctx context.Context, organizationID, userID string) (CustomerOutput, error) {
	p, err := s.repo.FindByUser(ctx, organizationID, userID)
	if err != nil {
		return CustomerOutput{}, mapRepoErr(err)
	}
	return output(p), nil
}

// DriverInfo says whose QR a token is, so the page can greet the customer before they sign in. The
// token must belong to the organization of the domain the request comes from.
func (s *Service) DriverInfo(ctx context.Context, host, token string) (DriverInfoOutput, error) {
	org, err := s.domain.Resolve(ctx, host)
	if err != nil {
		return DriverInfoOutput{}, apperror.Internal(err)
	}
	if org == nil || org.Status != organization.StatusActive {
		return DriverInfoOutput{}, apperror.NotFound("organization not found for this domain")
	}
	d, err := s.shop.Drivers.ByQRToken(ctx, token)
	if err != nil {
		return DriverInfoOutput{}, err
	}
	if d.OrganizationID != org.ID {
		return DriverInfoOutput{}, apperror.NotFound("driver not found")
	}
	return DriverInfoOutput{DriverName: d.Name, OrganizationName: org.Name}, nil
}

// Items lists what the customer can order: the organization's active items with their active
// variants, by name.
func (s *Service) Items(ctx context.Context, organizationID string) ([]CatalogueItemOutput, error) {
	active := true
	out, err := s.shop.Catalogue.List(ctx, organizationID, item.ListItemsInput{
		Input: pagination.Input{Page: 1, PageSize: pagination.MaxPageSize}, IsActive: &active,
	})
	if err != nil {
		return nil, err
	}
	items := make([]CatalogueItemOutput, 0, len(out.Items))
	for _, it := range out.Items {
		variants := make([]VariantOutput, 0, len(it.Variants))
		for _, v := range it.Variants {
			if v.IsActive {
				variants = append(variants, VariantOutput{ID: v.ID, Name: v.Name, ExtraPrice: v.ExtraPrice})
			}
		}
		items = append(items, CatalogueItemOutput{
			ID: it.ID, Name: it.Name, CategoryName: it.CategoryName, Price: it.Price,
			PointsEarned: it.PointsEarned, Variants: variants,
		})
	}
	return items, nil
}

// PlaceOrder records the customer's order for the driver the QR token points to. The driver must be
// active and of the customer's own organization.
func (s *Service) PlaceOrder(ctx context.Context, organizationID, userID string, in PlaceOrderInput) (order.OrderOutput, error) {
	p, err := s.repo.FindByUser(ctx, organizationID, userID)
	if err != nil {
		return order.OrderOutput{}, mapRepoErr(err)
	}
	d, err := s.shop.Drivers.ByQRToken(ctx, in.QRToken)
	if err != nil {
		var ae *apperror.Error
		if errors.As(err, &ae) && ae.Code == apperror.CodeNotFound {
			return order.OrderOutput{}, apperror.Validation([]apperror.ErrorDetail{{Field: "qr_token", Message: "the driver's QR is no longer valid; scan it again"}})
		}
		return order.OrderOutput{}, err
	}
	if d.OrganizationID != organizationID {
		return order.OrderOutput{}, apperror.Validation([]apperror.ErrorDetail{{Field: "qr_token", Message: "the driver's QR is no longer valid; scan it again"}})
	}
	return s.shop.Orders.CreateForCustomer(ctx, organizationID, p.CustomerID, d.UserID, order.CreateCustomerOrderInput{
		Notes: in.Notes, Items: in.Items,
	})
}

// Orders lists the customer's own orders, newest first.
func (s *Service) Orders(ctx context.Context, organizationID, userID string, in order.ListOrdersInput) (pagination.ListOutput[order.OrderOutput], error) {
	p, err := s.repo.FindByUser(ctx, organizationID, userID)
	if err != nil {
		return pagination.ListOutput[order.OrderOutput]{}, mapRepoErr(err)
	}
	return s.shop.Orders.ListForCustomer(ctx, organizationID, p.CustomerID, in)
}
