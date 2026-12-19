package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"

	"github.com/raymondsugiarto/point-of-sale-api/config"
	"github.com/raymondsugiarto/point-of-sale-api/internal/app"
	"github.com/raymondsugiarto/point-of-sale-api/internal/authn"
	"github.com/raymondsugiarto/point-of-sale-api/internal/database"
	"github.com/raymondsugiarto/point-of-sale-api/internal/logger"
	"github.com/raymondsugiarto/point-of-sale-api/internal/module/access"
	"github.com/raymondsugiarto/point-of-sale-api/internal/module/activitylog"
	"github.com/raymondsugiarto/point-of-sale-api/internal/module/auth"
	"github.com/raymondsugiarto/point-of-sale-api/internal/module/customer"
	"github.com/raymondsugiarto/point-of-sale-api/internal/module/driver"
	"github.com/raymondsugiarto/point-of-sale-api/internal/module/item"
	"github.com/raymondsugiarto/point-of-sale-api/internal/module/itemcategory"
	"github.com/raymondsugiarto/point-of-sale-api/internal/module/order"
	"github.com/raymondsugiarto/point-of-sale-api/internal/module/organization"
	"github.com/raymondsugiarto/point-of-sale-api/internal/module/payroll"
	"github.com/raymondsugiarto/point-of-sale-api/internal/module/reward"
	"github.com/raymondsugiarto/point-of-sale-api/internal/module/signup"
	"github.com/raymondsugiarto/point-of-sale-api/internal/module/stocksession"
	"github.com/raymondsugiarto/point-of-sale-api/internal/module/user"
	"github.com/raymondsugiarto/point-of-sale-api/internal/module/variant"
	"github.com/raymondsugiarto/point-of-sale-api/internal/password"
	"github.com/raymondsugiarto/point-of-sale-api/internal/sentryx"
)

func newServeCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "serve",
		Short: "Start the HTTP API",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return serve(cmd.Context())
		},
	}
}

// serve runs config → logger → database → modules → app → listen; on SIGINT/SIGTERM it shuts down gracefully.
func serve(ctx context.Context) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	log := logger.New(cfg.Logger.Level, cfg.Logger.Format)

	flushSentry, err := sentryx.Init(cfg.Server.Sentry, cfg.Server.Rest.Env)
	if err != nil {
		return err
	}
	defer flushSentry()
	log.Info("sentry", "enabled", cfg.Server.Sentry.DSN != "", "env", cfg.Server.Rest.Env)

	db, err := database.Open(cfg.Database.Main)
	if err != nil {
		return fmt.Errorf("database: %w", err)
	}
	defer func() {
		if cerr := database.Close(db); cerr != nil {
			log.Warn("database close", "error", cerr)
		}
	}()
	if cfg.Database.Main.AutoMigrate {
		if err := database.Migrate(cfg.Database.Main, log); err != nil {
			return err
		}
	}

	// ---- Modules (manual DI: explicit and greppable) ----
	hasher := password.New(passwordParams(cfg))
	issuer := authn.NewIssuer(cfg.Server.JWT.SecretKey, cfg.Server.JWT.TTL)

	accessSvc := access.NewService(access.NewRepository(db))
	guard := access.NewGuard(accessSvc, issuer)

	orgRepo := organization.NewRepository(db)
	resolver := organization.NewResolver(orgRepo)
	userRepo := user.NewRepository(db)

	itemSvc := item.NewService(item.NewRepository(db))
	orderSvc := order.NewService(order.NewRepository(db))
	driverSvc := driver.NewService(driver.NewRepository(db), hasher)
	rewardSvc := reward.NewService(reward.NewRepository(db))
	customerSvc := customer.NewService(customer.NewRepository(db), resolver, issuer).
		WithShop(customer.Shop{Catalogue: itemSvc, Orders: orderSvc, Drivers: driverSvc, Rewards: rewardSvc})

	srv := app.New(cfg, log, app.NewHealth(database.NewChecker(db)),
		auth.NewHandler(auth.NewService(userRepo, hasher, issuer, accessSvc), issuer, resolver),
		organization.NewHandler(organization.NewService(orgRepo), resolver, guard),
		user.NewHandler(user.NewService(userRepo, hasher), guard),
		customer.NewHandler(customerSvc, issuer, guard),
		signup.NewHandler(signup.NewService(signup.NewRepository(db), hasher)),
		access.NewHandler(accessSvc, guard),
		activitylog.NewHandler(activitylog.NewService(activitylog.NewRepository(db)), guard),
		itemcategory.NewHandler(itemcategory.NewService(itemcategory.NewRepository(db)), guard),
		variant.NewHandler(variant.NewService(variant.NewRepository(db)), guard),
		item.NewHandler(itemSvc, guard),
		stocksession.NewHandler(stocksession.NewService(stocksession.NewRepository(db)), guard),
		order.NewHandler(orderSvc, guard),
		driver.NewHandler(driverSvc, guard),
		reward.NewHandler(rewardSvc, guard),
		payroll.NewHandler(payroll.NewService(payroll.NewRepository(db)), guard),
	)

	// ---- Lifecycle ----
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() { errCh <- srv.Listen() }()

	select {
	case err := <-errCh:
		return fmt.Errorf("server stopped: %w", err)
	case <-ctx.Done():
		log.Info("shutdown signal received")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.Server.Rest.ShutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil && !errors.Is(err, context.Canceled) {
		return fmt.Errorf("graceful shutdown: %w", err)
	}
	log.Info("server stopped cleanly")
	return nil
}

// passwordParams reads the argon2id cost from config, falling back to OWASP's 2024 baseline when a
// value is zero so a missing key never silently downgrades hashing.
func passwordParams(cfg config.Config) password.Params {
	a := cfg.Server.Argon2
	p := password.Params{MemoryKiB: a.MemoryKiB, Iterations: a.Iterations, Parallelism: a.Parallelism, SaltBytes: 16, HashBytes: 32}
	if p.MemoryKiB == 0 {
		p.MemoryKiB = 64 * 1024
	}
	if p.Iterations == 0 {
		p.Iterations = 2
	}
	if p.Parallelism == 0 {
		p.Parallelism = 1
	}
	return p
}
