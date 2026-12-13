package customer

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/raymondsugiarto/point-of-sale-api/internal/apperror"
	"github.com/raymondsugiarto/point-of-sale-api/internal/authn"
	"github.com/raymondsugiarto/point-of-sale-api/internal/module/organization"
	"github.com/raymondsugiarto/point-of-sale-api/internal/module/user"
)

// DomainLookup maps the domain a request comes from to its organization (nil when none).
// *organization.Resolver satisfies it.
type DomainLookup interface {
	Resolve(ctx context.Context, host string) (*organization.Organization, error)
}

// Service holds the customer sign-up rules.
type Service struct {
	repo   Repository
	domain DomainLookup
	issuer *authn.Issuer
	shop   Shop
	now    func() time.Time // injectable clock for tests
}

// NewService builds the service with a UTC clock.
func NewService(repo Repository, domain DomainLookup, issuer *authn.Issuer) *Service {
	return &Service{repo: repo, domain: domain, issuer: issuer, now: func() time.Time { return time.Now().UTC() }}
}

// SignUp registers a customer of the organization whose own domain host is, and opens their
// session. A phone number already registered there is a 409: sign-up has no password or code, so
// it must never hand out the session of an existing customer.
func (s *Service) SignUp(ctx context.Context, host string, in SignUpCustomerInput) (SignUpCustomerOutput, error) {
	name, err := user.NormalizeName("full_name", in.FullName)
	if err != nil {
		return SignUpCustomerOutput{}, err
	}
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

	n := NewCustomer{
		OrganizationID: org.ID, UserID: uuid.NewString(), CustomerID: uuid.NewString(),
		FullName: name, PhoneNumber: phone,
	}
	if err := s.repo.Create(ctx, n, s.now()); err != nil {
		return SignUpCustomerOutput{}, mapRepoErr(err)
	}
	token, exp, err := s.issuer.IssueActor(n.UserID, org.ID, user.TypeCompany, authn.ActorCustomer)
	if err != nil {
		return SignUpCustomerOutput{}, apperror.Internal(err)
	}
	return SignUpCustomerOutput{
		Token: token, ExpiresAt: exp,
		Customer: CustomerOutput{ID: n.CustomerID, FullName: name, PhoneNumber: phone},
	}, nil
}

// mapRepoErr is the one place where storage errors become client-facing errors.
func mapRepoErr(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ErrOrganizationNotFound):
		return apperror.NotFound("organization not found for this domain")
	case errors.Is(err, ErrNotFound):
		return apperror.NotFound("phone number is not registered")
	case errors.Is(err, ErrPhoneTaken):
		return apperror.Conflict("phone number is already registered")
	default:
		return apperror.Internal(err)
	}
}
