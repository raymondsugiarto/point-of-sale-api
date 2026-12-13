package cli

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/spf13/cobra"
	"gorm.io/gorm"

	"github.com/raymondsugiarto/point-of-sale-api/config"
	"github.com/raymondsugiarto/point-of-sale-api/internal/apperror"
	"github.com/raymondsugiarto/point-of-sale-api/internal/authn"
	"github.com/raymondsugiarto/point-of-sale-api/internal/database"
	"github.com/raymondsugiarto/point-of-sale-api/internal/module/access"
	"github.com/raymondsugiarto/point-of-sale-api/internal/module/organization"
	"github.com/raymondsugiarto/point-of-sale-api/internal/module/user"
	"github.com/raymondsugiarto/point-of-sale-api/internal/password"
)

// newSeedCmd groups the seeders. They only add: nothing is overwritten or removed, and running one
// twice changes nothing (data, not schema, so these are not migrations — database-standards §4.2).
func newSeedCmd() *cobra.Command {
	root := &cobra.Command{Use: "seed", Short: "Seed access control, the first user and the first organization"}
	root.AddCommand(newSeedAccessCmd(), newSeedUserCmd(), newSeedOrganizationCmd())
	return root
}

func newSeedAccessCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "access",
		Short: "Create the permission catalogue, ROOT, and the grants of every ADMIN and DRIVER role",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := config.Load()
			if err != nil {
				return err
			}
			db, err := database.Open(cfg.Database.Main)
			if err != nil {
				return err
			}
			defer func() { _ = database.Close(db) }()
			err = db.WithContext(cmd.Context()).Transaction(func(tx *gorm.DB) error {
				return access.SeedAccess(tx, time.Now().UTC())
			})
			if err != nil {
				return fmt.Errorf("seed access: %w", err)
			}
			cmd.Printf("access control is up to date (%d permissions in the catalogue)\n", len(access.Catalogue()))
			return nil
		},
	}
}

func newSeedUserCmd() *cobra.Command {
	var (
		email, name, pass, userType, organizationID string
	)
	cmd := &cobra.Command{
		Use:   "user",
		Short: "Create one user with a local login: the first platform ADMIN, or a COMPANY user of an organization",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := config.Load()
			if err != nil {
				return err
			}
			db, err := database.Open(cfg.Database.Main)
			if err != nil {
				return err
			}
			defer func() { _ = database.Close(db) }()
			id, err := seedUser(cmd, db, password.New(passwordParams(cfg)), seedUserInput{
				Email: email, Name: name, Password: pass, UserType: strings.ToUpper(userType), OrganizationID: organizationID,
			})
			if err != nil {
				return err
			}
			if id == "" {
				cmd.Printf("user %s already exists — no changes made\n", email)
				return nil
			}
			cmd.Printf("created %s user %s (%s)\n", strings.ToUpper(userType), email, id)
			return nil
		},
	}
	f := cmd.Flags()
	f.StringVar(&email, "email", "admin@brewflow.test", "login email")
	f.StringVar(&name, "name", "Platform Admin", "display name")
	f.StringVar(&pass, "password", "", "plaintext password (required, 8-72 characters)")
	f.StringVar(&userType, "type", authn.TypeAdmin, "ADMIN (platform, gets ROOT) or COMPANY (organization, gets ADMIN)")
	f.StringVar(&organizationID, "organization-id", "", "organization id; required for COMPANY, forbidden for ADMIN")
	_ = cmd.MarkFlagRequired("password")
	return cmd
}

type seedUserInput struct {
	Email, Name, Password, UserType, OrganizationID string
}

// seedUser creates the user, its email login and its role in one transaction. It returns "" when
// the email already exists (nothing is touched).
func seedUser(cmd *cobra.Command, db *gorm.DB, hasher password.Hasher, in seedUserInput) (string, error) {
	email, err := user.NormalizeEmail(in.Email)
	if err != nil {
		return "", fmt.Errorf("email: %w", err)
	}
	if err := user.ValidPassword("password", in.Password); err != nil {
		return "", fmt.Errorf("password: %w", err)
	}
	switch {
	case in.UserType != authn.TypeAdmin && in.UserType != authn.TypeCompany:
		return "", errors.New("type must be ADMIN or COMPANY")
	case in.UserType == authn.TypeAdmin && in.OrganizationID != "":
		return "", errors.New("a platform ADMIN user has no organization")
	case in.UserType == authn.TypeCompany && in.OrganizationID == "":
		return "", errors.New("a COMPANY user needs --organization-id")
	}
	hash, err := hasher.Hash(in.Password)
	if err != nil {
		return "", fmt.Errorf("hash password: %w", err)
	}

	var orgID *string
	if in.OrganizationID != "" {
		orgID = &in.OrganizationID
	}
	now := time.Now().UTC()
	userID := uuid.NewString()
	created := false
	err = db.WithContext(cmd.Context()).Transaction(func(tx *gorm.DB) error {
		var n int64
		if err := tx.Model(&user.User{}).Where("LOWER(email) = ?", email).Count(&n).Error; err != nil {
			return fmt.Errorf("check existing user: %w", err)
		}
		if n > 0 {
			return nil
		}
		if err := tx.Create(&user.User{
			ID: userID, OrganizationID: orgID, FullName: strings.TrimSpace(in.Name), Email: email,
			Status: user.StatusActive, UserType: in.UserType, CreatedAt: &now, UpdatedAt: &now,
		}).Error; err != nil {
			return fmt.Errorf("create user: %w", err)
		}
		if err := tx.Create(&user.Credential{
			ID: uuid.NewString(), OrganizationID: orgID, UserID: userID, Provider: user.ProviderLocal,
			Username: email, PasswordHash: hash, CreatedAt: &now, UpdatedAt: &now,
		}).Error; err != nil {
			return fmt.Errorf("create credential: %w", err)
		}
		created = true
		if in.UserType == authn.TypeAdmin {
			return access.AssignRoot(tx, userID, now)
		}
		return access.AssignOrganizationRole(tx, in.OrganizationID, userID, access.RoleAdmin, now)
	})
	if err != nil {
		return "", fmt.Errorf("seed user: %w", err)
	}
	if !created {
		return "", nil
	}
	return userID, nil
}

func newSeedOrganizationCmd() *cobra.Command {
	var name, domain, timezone string
	cmd := &cobra.Command{
		Use:   "organization",
		Short: "Create one organization (merchant) with its own domain and its ADMIN and DRIVER roles",
		Long: "Creates the organization through the same rules as the Platform Console. Run `seed access` first " +
			"(the roles need the ROOT role). Nothing happens when the domain already belongs to an organization.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := config.Load()
			if err != nil {
				return err
			}
			db, err := database.Open(cfg.Database.Main)
			if err != nil {
				return err
			}
			defer func() { _ = database.Close(db) }()
			svc := organization.NewService(organization.NewRepository(db))
			out, err := svc.Create(cmd.Context(), organization.CreateOrganizationInput{Name: name, Domain: domain, Timezone: timezone})
			if err != nil {
				var appErr *apperror.Error
				if errors.As(err, &appErr) && appErr.Code == apperror.CodeConflict {
					cmd.Printf("domain %s already belongs to an organization — no changes made\n", domain)
					return nil
				}
				return fmt.Errorf("seed organization: %w", err)
			}
			cmd.Printf("created organization %s (%s) on %s\n", out.Name, out.ID, out.Origin)
			return nil
		},
	}
	f := cmd.Flags()
	f.StringVar(&name, "name", "Brewstory", "organization name")
	f.StringVar(&domain, "domain", "localhost:3060", "own domain the UI is served from; localhost:3060 is the local dev UI")
	f.StringVar(&timezone, "timezone", organization.DefaultTimezone, "IANA time zone")
	return cmd
}
