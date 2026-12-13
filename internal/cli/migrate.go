package cli

import (
	"fmt"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/raymondsugiarto/point-of-sale-api/config"
	"github.com/raymondsugiarto/point-of-sale-api/internal/database"
	"github.com/raymondsugiarto/point-of-sale-api/internal/logger"
)

// newDBCmd groups database tooling: `server db migrate up|down|version|force`. The make targets
// (make migrate-up step=1 schema=x) are thin wrappers around these.
func newDBCmd() *cobra.Command {
	root := &cobra.Command{Use: "db", Short: "Database tooling"}
	root.AddCommand(newMigrateCmd())
	return root
}

func newMigrateCmd() *cobra.Command {
	var schema string
	root := &cobra.Command{Use: "migrate", Short: "Run database migrations (db/migrations/postgres)"}
	root.PersistentFlags().StringVar(&schema, "schema", "", "Postgres schema to migrate (default: database.main.schema)")

	// run opens the migrator for the configured (or --schema) schema and hands it to fn.
	run := func(fn func(*database.Migrator, *cobra.Command) error) func(*cobra.Command, []string) error {
		return func(cmd *cobra.Command, _ []string) error {
			cfg, err := config.Load()
			if err != nil {
				return err
			}
			dbCfg := cfg.Database.Main
			if schema != "" {
				dbCfg.Schema = schema
			}
			mg, err := database.NewMigrator(dbCfg, logger.New(cfg.Logger.Level, cfg.Logger.Format))
			if err != nil {
				return err
			}
			defer mg.Close()
			return fn(mg, cmd)
		}
	}

	root.AddCommand(
		&cobra.Command{
			Use:   "up [step]",
			Short: "Apply pending migrations (all, or the next [step])",
			Args:  cobra.MaximumNArgs(1),
			RunE: func(cmd *cobra.Command, args []string) error {
				steps, err := stepArg(args, 0)
				if err != nil {
					return err
				}
				return run(func(mg *database.Migrator, _ *cobra.Command) error { return mg.Up(steps) })(cmd, args)
			},
		},
		&cobra.Command{
			Use:   "down [step]",
			Short: "Roll back [step] migrations (default 1)",
			Args:  cobra.MaximumNArgs(1),
			RunE: func(cmd *cobra.Command, args []string) error {
				steps, err := stepArg(args, 1)
				if err != nil {
					return err
				}
				return run(func(mg *database.Migrator, _ *cobra.Command) error { return mg.Down(steps) })(cmd, args)
			},
		},
		&cobra.Command{
			Use:   "version",
			Short: "Print the current migration version",
			Args:  cobra.NoArgs,
			RunE: run(func(mg *database.Migrator, cmd *cobra.Command) error {
				v, dirty, err := mg.Version()
				if err != nil {
					return err
				}
				cmd.Printf("version %d (dirty: %t)\n", v, dirty)
				return nil
			}),
		},
		&cobra.Command{
			Use:   "force <version>",
			Short: "Set the version without running migrations; only to recover from a dirty state",
			Args:  cobra.ExactArgs(1),
			RunE: func(cmd *cobra.Command, args []string) error {
				v, err := strconv.Atoi(args[0])
				if err != nil || v < 0 {
					return fmt.Errorf("version must be a non-negative integer, got %q", args[0])
				}
				return run(func(mg *database.Migrator, _ *cobra.Command) error { return mg.Force(v) })(cmd, args)
			},
		},
	)
	return root
}

// stepArg parses the optional [step] argument; def is used when it is omitted.
func stepArg(args []string, def int) (int, error) {
	if len(args) == 0 {
		return def, nil
	}
	n, err := strconv.Atoi(args[0])
	if err != nil || n < 1 {
		return 0, fmt.Errorf("step must be a positive integer, got %q", args[0])
	}
	return n, nil
}
