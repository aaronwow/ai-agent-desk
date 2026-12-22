// Package migration manages the versioned PostgreSQL schema used by AgentDesk.
package migration

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"strconv"
	"strings"

	sqlassets "gandi.icu/agent-desk/manifest/sql"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/database/postgres"
	"github.com/golang-migrate/migrate/v4/source/iofs"
)

const (
	migrationLedgerSchema = "public"
	migrationLedgerTable  = "agentdesk_schema_migrations"

	// RequiredSchemaVersion is the minimum schema version this executable can
	// safely use. Application startup checks it but never runs migrations.
	RequiredSchemaVersion uint = 1
)

var (
	schemaIdentifierPattern  = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	migrationFilenamePattern = regexp.MustCompile(`^([0-9]+)_[a-z0-9_]+\.(up|down)\.sql$`)
)

type Status struct {
	CurrentVersion  uint
	LatestVersion   uint
	RequiredVersion uint
	Dirty           bool
}

func Up(ctx context.Context) error {
	return run(ctx, true, func(runner *migrate.Migrate) error {
		if err := runner.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
			return gerror.Wrap(err, "apply database migrations")
		}
		return nil
	})
}

func Down(ctx context.Context, steps int) error {
	if steps < 1 {
		return gerror.New("migration rollback steps must be greater than zero")
	}
	return run(ctx, false, func(runner *migrate.Migrate) error {
		if err := runner.Steps(-steps); err != nil && !errors.Is(err, migrate.ErrNoChange) {
			return gerror.Wrap(err, "roll back database migrations")
		}
		return nil
	})
}

// Force changes only the migration ledger. It is a recovery command and must
// be used only after the schema has been inspected and repaired manually.
func Force(ctx context.Context, version int) error {
	if version < 0 {
		return gerror.New("forced migration version must not be negative")
	}
	return run(ctx, false, func(runner *migrate.Migrate) error {
		if err := runner.Force(version); err != nil {
			return gerror.Wrap(err, "force database migration version")
		}
		return nil
	})
}

func GetStatus(ctx context.Context) (Status, error) {
	current, dirty, err := CurrentVersion(ctx)
	if err != nil {
		return Status{}, err
	}
	latest, err := LatestVersion()
	if err != nil {
		return Status{}, err
	}
	return Status{
		CurrentVersion:  current,
		LatestVersion:   latest,
		RequiredVersion: RequiredSchemaVersion,
		Dirty:           dirty,
	}, nil
}

// CurrentVersion reads the ledger directly so application startup stays
// read-only and cannot create migration state as a side effect.
func CurrentVersion(ctx context.Context) (version uint, dirty bool, err error) {
	database, err := g.DB().Master()
	if err != nil {
		return 0, false, gerror.Wrap(err, "get migration database connection")
	}

	var ledgerExists bool
	ledgerRelation := migrationLedgerSchema + "." + migrationLedgerTable
	if err = database.QueryRowContext(
		ctx,
		`SELECT to_regclass($1) IS NOT NULL`,
		ledgerRelation,
	).Scan(&ledgerExists); err != nil {
		return 0, false, gerror.Wrap(err, "check migration ledger")
	}
	if !ledgerExists {
		return 0, false, nil
	}

	var storedVersion int64
	err = database.QueryRowContext(
		ctx,
		fmt.Sprintf(
			`SELECT version, dirty FROM "%s"."%s" LIMIT 1`,
			migrationLedgerSchema,
			migrationLedgerTable,
		),
	).Scan(&storedVersion, &dirty)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, gerror.Wrap(err, "read migration ledger")
	}
	if storedVersion < 0 {
		return 0, dirty, nil
	}
	return uint(storedVersion), dirty, nil
}

func LatestVersion() (uint, error) {
	entries, err := fs.ReadDir(sqlassets.Migrations, "migrations")
	if err != nil {
		return 0, gerror.Wrap(err, "read embedded migrations")
	}

	var latest uint64
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		matches := migrationFilenamePattern.FindStringSubmatch(entry.Name())
		if len(matches) == 0 {
			continue
		}
		version, parseErr := strconv.ParseUint(matches[1], 10, 64)
		if parseErr != nil {
			return 0, gerror.Wrapf(parseErr, "parse migration version from %s", entry.Name())
		}
		if version > latest {
			latest = version
		}
	}
	return uint(latest), nil
}

func CheckRequiredVersion(ctx context.Context) error {
	status, err := GetStatus(ctx)
	if err != nil {
		return err
	}
	return validateRequiredVersion(status)
}

func validateRequiredVersion(status Status) error {
	if status.Dirty {
		return gerror.Newf(
			"database schema is dirty at version %d; repair it and run migrate force",
			status.CurrentVersion,
		)
	}
	if status.CurrentVersion < status.RequiredVersion {
		return gerror.Newf(
			"database schema is at version %d but this executable requires at least %d; run migrate up",
			status.CurrentVersion,
			status.RequiredVersion,
		)
	}
	return nil
}

func run(
	ctx context.Context,
	createApplicationSchema bool,
	action func(*migrate.Migrate) error,
) (err error) {
	runner, err := newRunner(ctx, createApplicationSchema)
	if err != nil {
		return err
	}
	defer func() {
		sourceErr, databaseErr := runner.Close()
		closeErr := errors.Join(sourceErr, databaseErr)
		if closeErr == nil {
			return
		}
		if err == nil {
			err = gerror.Wrap(closeErr, "close migration runner")
			return
		}
		err = errors.Join(err, gerror.Wrap(closeErr, "close migration runner"))
	}()
	return action(runner)
}

func newRunner(
	ctx context.Context,
	createApplicationSchema bool,
) (*migrate.Migrate, error) {
	database := g.DB()
	schemaName := strings.TrimSpace(database.GetConfig().Namespace)
	if !schemaIdentifierPattern.MatchString(schemaName) || schemaName == migrationLedgerSchema {
		return nil, gerror.Newf(
			"database namespace must be a non-public PostgreSQL identifier, got %q",
			schemaName,
		)
	}

	sqlDatabase, err := database.Master()
	if err != nil {
		return nil, gerror.Wrap(err, "get migration database connection")
	}
	connection, err := sqlDatabase.Conn(ctx)
	if err != nil {
		return nil, gerror.Wrap(err, "reserve migration database connection")
	}
	closeConnection := true
	defer func() {
		if closeConnection {
			_ = connection.Close()
		}
	}()

	quotedSchema := `"` + schemaName + `"`
	if createApplicationSchema {
		if _, err = connection.ExecContext(
			ctx,
			`CREATE SCHEMA IF NOT EXISTS `+quotedSchema,
		); err != nil {
			return nil, gerror.Wrapf(err, "create application schema %s", schemaName)
		}
	}
	if _, err = connection.ExecContext(
		ctx,
		fmt.Sprintf(`SET search_path TO %s, public`, quotedSchema),
	); err != nil {
		return nil, gerror.Wrapf(err, "set migration search path to %s", schemaName)
	}

	sourceDriver, err := iofs.New(sqlassets.Migrations, "migrations")
	if err != nil {
		return nil, gerror.Wrap(err, "create embedded migration source")
	}
	databaseDriver, err := postgres.WithConnection(
		ctx,
		connection,
		&postgres.Config{
			SchemaName:      migrationLedgerSchema,
			MigrationsTable: migrationLedgerTable,
		},
	)
	if err != nil {
		_ = sourceDriver.Close()
		return nil, gerror.Wrap(err, "create PostgreSQL migration driver")
	}
	runner, err := migrate.NewWithInstance("iofs", sourceDriver, "postgres", databaseDriver)
	if err != nil {
		_ = sourceDriver.Close()
		_ = databaseDriver.Close()
		return nil, gerror.Wrap(err, "create migration runner")
	}
	closeConnection = false
	return runner, nil
}
