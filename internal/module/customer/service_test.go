package customer

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/raymondsugiarto/point-of-sale-api/internal/apperror"
	"github.com/raymondsugiarto/point-of-sale-api/internal/authn"
	"github.com/raymondsugiarto/point-of-sale-api/internal/module/organization"
)

type fakeRepo struct {
	err      error
	got      NewCustomer
	profiles map[string]Profile // keyed by E.164 phone
}

func (f *fakeRepo) List(_ context.Context, p ListParams) ([]Row, int64, error) {
	var out []Row
	for _, pr := range f.profiles {
		if p.Search == "" || strings.Contains(strings.ToLower(pr.FullName), strings.ToLower(p.Search)) {
			out = append(out, Row{Profile: pr, OrdersCount: 2, TotalSpent: 50000})
		}
	}
	return out, int64(len(out)), nil
}

func (f *fakeRepo) Get(_ context.Context, _, id string) (Row, error) {
	for _, pr := range f.profiles {
		if pr.CustomerID == id {
			return Row{Profile: pr, OrdersCount: 2, TotalSpent: 50000}, nil
		}
	}
	return Row{}, ErrNotFound
}

func (f *fakeRepo) FindByPhone(_ context.Context, _, phone string) (Profile, error) {
	if p, ok := f.profiles[phone]; ok {
		return p, nil
	}
	return Profile{}, ErrNotFound
}

func (f *fakeRepo) FindByUser(_ context.Context, _, userID string) (Profile, error) {
	for _, p := range f.profiles {
		if p.UserID == userID {
			return p, nil
		}
	}
	return Profile{}, ErrNotFound
}

func (f *fakeRepo) Create(_ context.Context, n NewCustomer, _ time.Time) error {
	f.got = n
	return f.err
}

type fakeDomain struct {
	org *organization.Organization
	err error
}

func (f fakeDomain) Resolve(context.Context, string) (*organization.Organization, error) {
	return f.org, f.err
}

func activeOrg() *organization.Organization {
	return &organization.Organization{ID: "org-1", Name: "Brewstory", Status: organization.StatusActive}
}

func newSvc(repo Repository, d DomainLookup) (*Service, *authn.Issuer) {
	issuer := authn.NewIssuer("test-secret-test-secret-test-secret", time.Hour)
	return NewService(repo, d, issuer), issuer
}

func codeOf(err error) apperror.Code {
	var appErr *apperror.Error
	if errors.As(err, &appErr) {
		return appErr.Code
	}
	return ""
}

func TestService_SignUp(t *testing.T) {
	t.Parallel()
	repo := &fakeRepo{}
	svc, issuer := newSvc(repo, fakeDomain{org: activeOrg()})

	out, err := svc.SignUp(context.Background(), "localhost:3000", SignUpCustomerInput{
		FullName: "  Budi   Santoso ", PhoneNumber: "0812-3456-7890",
	})
	if err != nil {
		t.Fatalf("SignUp: %v", err)
	}
	if out.Customer.FullName != "Budi Santoso" || out.Customer.PhoneNumber != "+6281234567890" {
		t.Fatalf("customer = %+v", out.Customer)
	}
	if repo.got.OrganizationID != "org-1" || repo.got.PhoneNumber != "+6281234567890" {
		t.Fatalf("stored = %+v", repo.got)
	}
	claims, err := issuer.Verify(out.Token)
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if claims.Actor != authn.ActorCustomer || claims.OrganizationID != "org-1" || claims.Subject != repo.got.UserID {
		t.Fatalf("claims = %+v", claims)
	}
}

func TestService_SignUpRejects(t *testing.T) {
	t.Parallel()
	valid := SignUpCustomerInput{FullName: "Budi", PhoneNumber: "081234567890"}
	inactive := activeOrg()
	inactive.Status = organization.StatusInactive
	cases := []struct {
		name string
		in   SignUpCustomerInput
		dom  fakeDomain
		repo error
		want apperror.Code
	}{
		{"blank name", SignUpCustomerInput{FullName: " ", PhoneNumber: "081234567890"}, fakeDomain{org: activeOrg()}, nil, apperror.CodeValidation},
		{"bad phone", SignUpCustomerInput{FullName: "Budi", PhoneNumber: "123"}, fakeDomain{org: activeOrg()}, nil, apperror.CodeValidation},
		{"unknown domain", valid, fakeDomain{}, nil, apperror.CodeNotFound},
		{"inactive organization", valid, fakeDomain{org: inactive}, nil, apperror.CodeNotFound},
		{"phone taken", valid, fakeDomain{org: activeOrg()}, ErrPhoneTaken, apperror.CodeConflict},
		{"storage error", valid, fakeDomain{org: activeOrg()}, errors.New("db down"), apperror.CodeInternal},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			svc, _ := newSvc(&fakeRepo{err: tc.repo}, tc.dom)
			_, err := svc.SignUp(context.Background(), "localhost:3000", tc.in)
			if got := codeOf(err); got != tc.want {
				t.Fatalf("code = %q, want %q (err %v)", got, tc.want, err)
			}
		})
	}
}
