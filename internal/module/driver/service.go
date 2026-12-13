package driver

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/raymondsugiarto/point-of-sale-api/internal/apperror"
	"github.com/raymondsugiarto/point-of-sale-api/internal/database"
	"github.com/raymondsugiarto/point-of-sale-api/internal/module/user"
	"github.com/raymondsugiarto/point-of-sale-api/internal/pagination"
	"github.com/raymondsugiarto/point-of-sale-api/internal/password"
)

// Service holds the driver-master rules.
type Service struct {
	repo   Repository
	hasher password.Hasher
	now    func() time.Time // injectable clock for tests
	token  func() (string, error)
}

// NewService builds the service with a UTC clock and a random QR token source.
func NewService(repo Repository, hasher password.Hasher) *Service {
	return &Service{repo: repo, hasher: hasher, now: func() time.Time { return time.Now().UTC() }, token: newQRToken}
}

// newQRToken is 24 random bytes in URL-safe base64 (32 characters): unguessable, fits a URL.
func newQRToken() (string, error) {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// List returns one page of the organization's drivers.
func (s *Service) List(ctx context.Context, organizationID string, in ListDriversInput) (pagination.ListOutput[DriverOutput], error) {
	in.Normalize()
	rows, total, err := s.repo.List(ctx, ListParams{
		OrganizationID: organizationID, Search: in.Search, IsActive: in.IsActive,
		Offset: in.Offset(), Limit: in.PageSize,
	})
	if err != nil {
		return pagination.ListOutput[DriverOutput]{}, mapRepoErr(err)
	}
	items := make([]DriverOutput, 0, len(rows))
	for _, r := range rows {
		items = append(items, toDriverOutput(r))
	}
	return pagination.NewList(items, in.Input, total), nil
}

// Get returns one driver.
func (s *Service) Get(ctx context.Context, organizationID, id string) (DriverOutput, error) {
	row, err := s.repo.Get(ctx, organizationID, id)
	if err != nil {
		return DriverOutput{}, mapRepoErr(err)
	}
	return toDriverOutput(row), nil
}

// ByQRToken finds the active driver a scanned QR token belongs to, or a 404 error. The token is
// the only secret, so a miss never says whether the driver exists but is inactive.
func (s *Service) ByQRToken(ctx context.Context, token string) (Located, error) {
	if token == "" {
		return Located{}, apperror.NotFound("driver not found")
	}
	l, err := s.repo.FindByQRToken(ctx, token)
	if err != nil {
		return Located{}, mapRepoErr(err)
	}
	return l, nil
}

// Create adds a driver account. The phone (and the email, when given) must be unused in the
// organization (409). The password is also the driver's first sign-in password.
func (s *Service) Create(ctx context.Context, organizationID string, in CreateDriverInput) (DriverOutput, error) {
	name, err := user.NormalizeName("full_name", in.FullName)
	if err != nil {
		return DriverOutput{}, err
	}
	phone, err := user.NormalizePhone(in.PhoneNumber)
	if err != nil {
		return DriverOutput{}, err
	}
	var email string
	if strings.TrimSpace(in.Email) != "" {
		if email, err = user.NormalizeEmail(in.Email); err != nil {
			return DriverOutput{}, err
		}
	}
	if err := user.ValidPassword("password", in.Password); err != nil {
		return DriverOutput{}, err
	}
	hash, err := s.hasher.Hash(in.Password)
	if err != nil {
		return DriverOutput{}, apperror.Internal(err)
	}
	token, err := s.token()
	if err != nil {
		return DriverOutput{}, apperror.Internal(err)
	}
	d := NewDriver{
		OrganizationID: organizationID, UserID: uuid.NewString(), DriverID: uuid.NewString(),
		RoleGrantID: uuid.NewString(), PhoneLoginID: uuid.NewString(), EmailLoginID: uuid.NewString(),
		FullName: name, Email: email, PhoneNumber: phone, PasswordHash: hash,
		DisplayName: strings.TrimSpace(in.DisplayName), QRToken: token,
	}
	if err := s.repo.Create(ctx, d, s.now()); err != nil {
		return DriverOutput{}, mapRepoErr(err)
	}
	return s.Get(ctx, organizationID, d.UserID)
}

// Update changes only the fields set in in (PATCH semantics).
func (s *Service) Update(ctx context.Context, organizationID, id string, in UpdateDriverInput) (DriverOutput, error) {
	c := Changes{IsActive: in.IsActive}
	if in.FullName != nil {
		name, err := user.NormalizeName("full_name", *in.FullName)
		if err != nil {
			return DriverOutput{}, err
		}
		c.FullName = &name
	}
	if in.DisplayName != nil {
		n := strings.TrimSpace(*in.DisplayName)
		c.DisplayName = &n
	}
	token, err := s.token()
	if err != nil {
		return DriverOutput{}, apperror.Internal(err)
	}
	c.NewProfileID, c.NewQRToken = uuid.NewString(), token
	if err := s.repo.Update(ctx, organizationID, id, c, s.now()); err != nil {
		return DriverOutput{}, mapRepoErr(err)
	}
	return s.Get(ctx, organizationID, id)
}

// SetPassword replaces the driver's password (no current password needed).
func (s *Service) SetPassword(ctx context.Context, organizationID, id string, in SetDriverPasswordInput) error {
	if err := user.ValidPassword("password", in.Password); err != nil {
		return err
	}
	hash, err := s.hasher.Hash(in.Password)
	if err != nil {
		return apperror.Internal(err)
	}
	return mapRepoErr(s.repo.SetPassword(ctx, organizationID, id, hash, s.now()))
}

// RotateQR gives the driver a new QR token; the old one stops working at once.
func (s *Service) RotateQR(ctx context.Context, organizationID, actorID, id string) (DriverOutput, error) {
	token, err := s.token()
	if err != nil {
		return DriverOutput{}, apperror.Internal(err)
	}
	if err := s.repo.RotateQR(ctx, organizationID, actorID, id, uuid.NewString(), token, s.now()); err != nil {
		return DriverOutput{}, mapRepoErr(err)
	}
	return s.Get(ctx, organizationID, id)
}

// Delete removes a driver (soft delete) unless a stock session of theirs is still open (409).
func (s *Service) Delete(ctx context.Context, organizationID, id string) error {
	return mapRepoErr(s.repo.Delete(ctx, organizationID, id, s.now()))
}

// mapRepoErr is the one place where storage errors become client-facing errors.
func mapRepoErr(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ErrNotFound):
		return apperror.NotFound("driver not found")
	case errors.Is(err, ErrPhoneTaken):
		return apperror.Conflict("phone number is already registered")
	case errors.Is(err, ErrEmailTaken):
		return apperror.Conflict("email is already registered")
	case errors.Is(err, ErrHasOpenSession):
		return apperror.Conflict("this driver has an open stock session; close it first")
	case errors.Is(err, ErrNoDriverRole):
		return apperror.Conflict("the organization has no DRIVER role; ask the platform admin")
	case errors.Is(err, database.ErrOrganizationNotFound):
		return apperror.NotFound("organization not found")
	default:
		return apperror.Internal(err)
	}
}
