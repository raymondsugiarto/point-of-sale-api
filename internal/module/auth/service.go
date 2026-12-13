package auth

import (
	"context"
	"errors"
	"time"

	"github.com/raymondsugiarto/point-of-sale-api/internal/apperror"
	"github.com/raymondsugiarto/point-of-sale-api/internal/authn"
	"github.com/raymondsugiarto/point-of-sale-api/internal/module/user"
	"github.com/raymondsugiarto/point-of-sale-api/internal/password"
)

// errInvalidCredentials is the single failure for every wrong-credential case. It never says
// whether the username exists, so sign-in cannot be used to enumerate users.
var errInvalidCredentials = apperror.Unauthorized("invalid credentials")

// dummyHash keeps timing roughly constant between "no such user" and "wrong password".
const dummyHash = "$argon2id$v=19$m=65536,t=2,p=1$AAAAAAAAAAAAAAAAAAAAAA$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"

// Service holds the sign-in rules.
type Service struct {
	repo   user.Repository
	hasher password.Hasher
	issuer *authn.Issuer
	roles  RoleLookup
	now    func() time.Time // injectable clock for tests
}

// NewService builds the service with a UTC clock.
func NewService(repo user.Repository, hasher password.Hasher, issuer *authn.Issuer, roles RoleLookup) *Service {
	return &Service{repo: repo, hasher: hasher, issuer: issuer, roles: roles, now: func() time.Time { return time.Now().UTC() }}
}

// Login signs in a user of userType (authn.TypeCompany for the Admin Console, authn.TypeAdmin for
// the Platform Console). organizationID, when set, is the organization of the domain the request
// came from: only its users can sign in there. Every failure is the same 401.
func (s *Service) Login(ctx context.Context, in LoginInput, userType, organizationID string) (LoginOutput, error) {
	var (
		u   user.User
		c   user.Credential
		err error
	)
	for _, name := range user.LoginUsernames(in.Username) {
		if u, c, err = s.repo.FindByUsername(ctx, name, organizationID); !errors.Is(err, user.ErrNotFound) {
			break
		}
	}
	if err != nil {
		if errors.Is(err, user.ErrNotFound) {
			_ = s.hasher.Verify(in.Password, dummyHash)
			return LoginOutput{}, errInvalidCredentials
		}
		return LoginOutput{}, apperror.Internal(err)
	}

	belongs := organizationID == "" || u.Org() == organizationID
	if u.Status != user.StatusActive || u.UserType != userType || !belongs {
		_ = s.hasher.Verify(in.Password, c.PasswordHash) // do not reveal the mismatch by timing
		return LoginOutput{}, errInvalidCredentials
	}
	if err := s.hasher.Verify(in.Password, c.PasswordHash); err != nil {
		return LoginOutput{}, errInvalidCredentials
	}

	token, exp, err := s.issuer.Issue(u.ID, u.Org(), userType)
	if err != nil {
		return LoginOutput{}, apperror.Internal(err)
	}
	// Non-fatal: the token is valid; the timestamp catches up on the next sign-in.
	_ = s.repo.TouchLogin(ctx, u.ID, s.now())

	return LoginOutput{
		Token:     token,
		ExpiresAt: exp,
		User: SessionUserOutput{
			ID: u.ID, FullName: u.FullName, Email: u.Email, UserType: userType, OrganizationID: u.Org(),
		},
	}, nil
}

// Me returns the signed-in user's profile with roles and permissions of the console they use.
func (s *Service) Me(ctx context.Context, userID, userType string) (MeOutput, error) {
	p, err := s.repo.FindProfile(ctx, userID)
	if err != nil {
		if errors.Is(err, user.ErrNotFound) {
			return MeOutput{}, apperror.Unauthorized("user not found")
		}
		return MeOutput{}, apperror.Internal(err)
	}
	scope := "organization"
	if userType == authn.TypeAdmin {
		scope = "platform"
	}
	roles, codes, err := s.roles.Effective(ctx, p.UserID, scope)
	if err != nil {
		return MeOutput{}, apperror.Internal(err)
	}
	if roles == nil {
		roles = []string{}
	}
	if codes == nil {
		codes = []string{}
	}
	return MeOutput{
		UserID: p.UserID, OrganizationID: p.OrganizationID, UserType: userType, FullName: p.FullName,
		Email: p.Email, PhoneNumber: p.PhoneNumber, OrganizationName: p.OrganizationName,
		OrganizationTimezone: p.OrganizationTimezone, Roles: roles, Permissions: codes,
	}, nil
}

// ChangePassword lets a signed-in user replace their own password after proving the current one.
// Tokens already issued stay valid until they expire (the token is stateless).
func (s *Service) ChangePassword(ctx context.Context, userID string, in ChangePasswordInput) error {
	if err := user.ValidPassword("new_password", in.NewPassword); err != nil {
		return err
	}
	u, c, err := s.repo.FindByID(ctx, userID)
	if err != nil {
		if errors.Is(err, user.ErrNotFound) {
			return apperror.Unauthorized("user not found")
		}
		return apperror.Internal(err)
	}
	if u.Status != user.StatusActive {
		return apperror.Unauthorized("user not found")
	}
	if err := s.hasher.Verify(in.CurrentPassword, c.PasswordHash); err != nil {
		return apperror.BadRequest("current password is incorrect")
	}
	if in.NewPassword == in.CurrentPassword {
		return apperror.BadRequest("new password must differ from the current one")
	}
	hash, err := s.hasher.Hash(in.NewPassword)
	if err != nil {
		return apperror.Internal(err)
	}
	if err := s.repo.UpdatePassword(ctx, c.ID, hash, s.now()); err != nil {
		return apperror.Internal(err)
	}
	return nil
}
