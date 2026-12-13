package user

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/raymondsugiarto/point-of-sale-api/internal/apperror"
	"github.com/raymondsugiarto/point-of-sale-api/internal/pagination"
	"github.com/raymondsugiarto/point-of-sale-api/internal/password"
)

// Service holds the staff-management rules of the Platform Console.
type Service struct {
	repo   Repository
	hasher password.Hasher
	now    func() time.Time // injectable clock for tests
}

// NewService builds the service with a UTC clock.
func NewService(repo Repository, hasher password.Hasher) *Service {
	return &Service{repo: repo, hasher: hasher, now: func() time.Time { return time.Now().UTC() }}
}

// ListStaff returns the organization's staff users, oldest first (one page holding all of them).
func (s *Service) ListStaff(ctx context.Context, organizationID string) (pagination.ListOutput[StaffOutput], error) {
	rows, err := s.repo.ListStaff(ctx, organizationID)
	if err != nil {
		return pagination.ListOutput[StaffOutput]{}, mapRepoErr(err)
	}
	return pagination.NewAll(toStaffOutputs(rows)), nil
}

// CreateStaff adds a staff user with an email login and a phone login sharing one password.
// Email and phone must be unused inside the organization (409). No role ids = the ADMIN role.
func (s *Service) CreateStaff(ctx context.Context, organizationID string, in CreateStaffInput) (StaffOutput, error) {
	name, err := NormalizeName("full_name", in.FullName)
	if err != nil {
		return StaffOutput{}, err
	}
	email, err := NormalizeEmail(in.Email)
	if err != nil {
		return StaffOutput{}, err
	}
	phone, err := NormalizePhone(in.PhoneNumber)
	if err != nil {
		return StaffOutput{}, err
	}
	if err := ValidPassword("password", in.Password); err != nil {
		return StaffOutput{}, err
	}
	hash, err := s.hasher.Hash(in.Password)
	if err != nil {
		return StaffOutput{}, apperror.Internal(err)
	}

	staff := NewStaff{
		OrganizationID: organizationID,
		UserID:         uuid.NewString(),
		EmailLoginID:   uuid.NewString(),
		PhoneLoginID:   uuid.NewString(),
		FullName:       name,
		Email:          email,
		PhoneNumber:    phone,
		PasswordHash:   hash,
		RoleIDs:        in.RoleIDs,
	}
	if err := s.repo.CreateStaff(ctx, staff, s.now()); err != nil {
		return StaffOutput{}, mapRepoErr(err)
	}

	rows, err := s.repo.ListStaff(ctx, organizationID)
	if err != nil {
		return StaffOutput{}, mapRepoErr(err)
	}
	for _, r := range rows {
		if r.ID == staff.UserID {
			return toStaffOutput(r), nil
		}
	}
	return StaffOutput{}, apperror.Internal(errors.New("created staff user not found"))
}

// SetPassword replaces the password of both logins of a staff user (no current password needed).
func (s *Service) SetPassword(ctx context.Context, organizationID, userID string, in UpdateStaffInput) error {
	if err := ValidPassword("password", in.Password); err != nil {
		return err
	}
	hash, err := s.hasher.Hash(in.Password)
	if err != nil {
		return apperror.Internal(err)
	}
	return mapRepoErr(s.repo.SetStaffPassword(ctx, organizationID, userID, hash, s.now()))
}

// DeleteStaff removes a staff user (soft delete). The organization's only staff user cannot be
// removed: it would lock the organization out of its console (409).
func (s *Service) DeleteStaff(ctx context.Context, organizationID, userID string) error {
	return mapRepoErr(s.repo.DeleteStaff(ctx, organizationID, userID, s.now()))
}

// mapRepoErr is the one place where storage errors become client-facing errors.
func mapRepoErr(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ErrNotFound):
		return apperror.NotFound("user not found")
	case errors.Is(err, ErrOrganizationNotFound):
		return apperror.NotFound("organization not found")
	case errors.Is(err, ErrEmailTaken):
		return apperror.Conflict("email is already registered")
	case errors.Is(err, ErrPhoneTaken):
		return apperror.Conflict("phone number is already registered")
	case errors.Is(err, ErrInvalidRole):
		return apperror.Validation([]apperror.ErrorDetail{{Field: "role_ids", Message: "must be active roles of this organization"}})
	case errors.Is(err, ErrLastStaff):
		return apperror.Conflict("cannot delete the organization's only staff user")
	default:
		return apperror.Internal(err)
	}
}
