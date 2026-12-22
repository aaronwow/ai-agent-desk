package cmd

import (
	"context"
	"fmt"

	"gandi.icu/agent-desk/internal/bootstrap"
	"gandi.icu/agent-desk/internal/migration"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/os/gcmd"
)

var (
	migrateCommand = gcmd.Command{
		Name:        "migrate",
		Usage:       "migrate COMMAND [OPTION]",
		Brief:       "manage versioned PostgreSQL schema migrations",
		Description: "Apply, inspect, roll back, or repair the AgentDesk database schema version.",
		Strict:      true,
	}
	migrateUpCommand = gcmd.Command{
		Name:   "up",
		Usage:  "migrate up",
		Brief:  "apply all pending migrations",
		Strict: true,
		Func:   migrateUpFunc,
	}
	migrateDownCommand = gcmd.Command{
		Name:   "down",
		Usage:  "migrate down [OPTION]",
		Brief:  "roll back the most recent migrations",
		Strict: true,
		Arguments: []gcmd.Argument{{
			Name:    "steps",
			Short:   "s",
			Default: "1",
			Brief:   "number of migration versions to roll back",
		}},
		Func: migrateDownFunc,
	}
	migrateStatusCommand = gcmd.Command{
		Name:   "status",
		Usage:  "migrate status",
		Brief:  "show database and executable schema versions",
		Strict: true,
		Func:   migrateStatusFunc,
	}
	migrateVersionCommand = gcmd.Command{
		Name:   "version",
		Usage:  "migrate version",
		Brief:  "print the current database schema version",
		Strict: true,
		Func:   migrateVersionFunc,
	}
	migrateForceCommand = gcmd.Command{
		Name:        "force",
		Usage:       "migrate force --version=VERSION",
		Brief:       "set schema version without executing migration SQL",
		Description: "Use only after manually verifying or repairing the database schema.",
		Strict:      true,
		Arguments: []gcmd.Argument{{
			Name:  "version",
			Short: "v",
			Brief: "schema version to record",
		}},
		Func: migrateForceFunc,
	}
)

func init() {
	if err := migrateCommand.AddCommand(
		&migrateUpCommand,
		&migrateDownCommand,
		&migrateStatusCommand,
		&migrateVersionCommand,
		&migrateForceCommand,
	); err != nil {
		panic(err)
	}
	if err := Main.AddCommand(&migrateCommand); err != nil {
		panic(err)
	}
}

func migrateUpFunc(ctx context.Context, _ *gcmd.Parser) error {
	if err := bootstrap.ConfigureDatabase(ctx); err != nil {
		return err
	}
	if err := migration.Up(ctx); err != nil {
		return err
	}
	status, err := migration.GetStatus(ctx)
	if err != nil {
		return err
	}
	fmt.Printf("migrate up: ok, current version = %d\n", status.CurrentVersion)
	return nil
}

func migrateDownFunc(ctx context.Context, parser *gcmd.Parser) error {
	if err := bootstrap.ConfigureDatabase(ctx); err != nil {
		return err
	}
	steps := parser.GetOpt("steps", 1).Int()
	if steps < 1 {
		return gerror.New("migration rollback steps must be greater than zero")
	}
	if err := migration.Down(ctx, steps); err != nil {
		return err
	}
	status, err := migration.GetStatus(ctx)
	if err != nil {
		return err
	}
	fmt.Printf("migrate down: ok, current version = %d\n", status.CurrentVersion)
	return nil
}

func migrateStatusFunc(ctx context.Context, _ *gcmd.Parser) error {
	if err := bootstrap.ConfigureDatabase(ctx); err != nil {
		return err
	}
	status, err := migration.GetStatus(ctx)
	if err != nil {
		return err
	}
	fmt.Printf("database version: %d\n", status.CurrentVersion)
	fmt.Printf("dirty:            %t\n", status.Dirty)
	fmt.Printf("latest available: %d\n", status.LatestVersion)
	fmt.Printf("binary requires:  %d\n", status.RequiredVersion)
	return nil
}

func migrateVersionFunc(ctx context.Context, _ *gcmd.Parser) error {
	if err := bootstrap.ConfigureDatabase(ctx); err != nil {
		return err
	}
	version, dirty, err := migration.CurrentVersion(ctx)
	if err != nil {
		return err
	}
	if dirty {
		fmt.Printf("%d (dirty)\n", version)
		return nil
	}
	fmt.Printf("%d\n", version)
	return nil
}

func migrateForceFunc(ctx context.Context, parser *gcmd.Parser) error {
	option := parser.GetOpt("version")
	if option == nil || option.String() == "" {
		return gerror.New("migration force requires --version")
	}
	version := option.Int()
	if version < 0 {
		return gerror.New("forced migration version must not be negative")
	}
	if err := bootstrap.ConfigureDatabase(ctx); err != nil {
		return err
	}
	if err := migration.Force(ctx, version); err != nil {
		return err
	}
	fmt.Printf("migrate force: ok, version set to %d\n", version)
	return nil
}
