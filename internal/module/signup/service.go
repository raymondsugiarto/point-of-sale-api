package signup

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/raymondsugiarto/point-of-sale-api/internal/apperror"
	"github.com/raymondsugiarto/point-of-sale-api/internal/module/access"
	"github.com/raymondsugiarto/point-of-sale-api/internal/module/organization"
	"github.com/raymondsugiarto/point-of-sale-api/internal/module/user"
	"github.com/raymondsugiarto/point-of-sale-api/internal/password"
)

// Service holds the business sign-up rules.
type Service struct {
	repo   Repository
	hasher password.Hasher
	now    func() time.Time // injectable clock for tests
}

// NewService builds the service with a UTC clock.
func NewService(repo Repository, hasher password.Hasher) *Service {
	return &Service{repo: repo, hasher: hasher, now: func() time.Time { return time.Now().UTC() }}
}

// SignUp creates an active organization without a domain, its ADMIN and DRIVER roles and its first
// admin user, who can sign in with the username or the phone number. A username or phone number
// already used by any account is a 409.
func (s *Service) SignUp(ctx context.Context, in Input) (Output, error) {
	business := strings.Join(strings.Fields(in.BusinessName), " ")
	if business == "" {
		return Output{}, apperror.Validation([]apperror.ErrorDetail{{Field: "business_name", Message: "is required"}})
	}
	if len(business) > 255 {
		return Output{}, apperror.Validation([]apperror.ErrorDetail{{Field: "business_name", Message: "must be at most 255 characters"}})
	}
	name, err := user.NormalizeName("full_name", in.FullName)
	if err != nil {
		return Output{}, err
	}
	phone, err := user.NormalizePhone(in.Phone)
	if err != nil {
		return Output{}, fieldRenamed(err, "phone")
	}
	username, err := normalizeUsername(in.Username)
	if err != nil {
		return Output{}, err
	}
	if err := user.ValidPassword("password", in.Password); err != nil {
		return Output{}, err
	}
	hash, err := s.hasher.Hash(in.Password)
	if err != nil {
		return Output{}, apperror.Internal(err)
	}

	orgID := uuid.NewString()
	n := New{
		OrganizationID: orgID, Code: "ORG-" + strings.ToUpper(orgID[:8]), BusinessName: business,
		Timezone: organization.DefaultTimezone,
		UserID:   uuid.NewString(), FullName: name, Phone: phone, PhoneLogin: user.PhoneUsername(phone),
		Username: username, UsernameLogin: uuid.NewString(), PhoneLoginID: uuid.NewString(), PasswordHash: hash,
	}
	if err := s.repo.Create(ctx, n, s.now()); err != nil {
		return Output{}, mapRepoErr(err)
	}
	return Output{
		Organization: OrganizationOutput{ID: orgID, Name: business, Timezone: n.Timezone, Status: organization.StatusActive},
		User:         UserOutput{ID: n.UserID, FullName: name, Phone: phone, Username: username, Roles: []string{access.RoleAdmin}},
	}, nil
}

// fieldRenamed re-labels a validation error raised by a shared normalizer for this endpoint's field.
func fieldRenamed(err error, field string) error {
	var ae *apperror.Error
	if errors.As(err, &ae) && len(ae.Details) > 0 {
		d := make([]apperror.ErrorDetail, len(ae.Details))
		for i, x := range ae.Details {
			d[i] = apperror.ErrorDetail{Field: field, Message: x.Message}
		}
		return apperror.Validation(d)
	}
	return err
}

// mapRepoErr is the one place where storage errors become client-facing errors.
func mapRepoErr(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ErrUsernameTaken):
		return apperror.Conflict("username is already registered")
	case errors.Is(err, ErrPhoneTaken):
		return apperror.Conflict("phone number is already registered")
	default:
		return apperror.Internal(err)
	}
}
