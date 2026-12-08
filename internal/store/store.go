package store

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"github.com/KurobaneShin/akashi/internal/filelock"
)

var (
	//go:embed schema_capture.sql
	captureSchema string
	//go:embed schema_claims.sql
	claimsSchema string
	//go:embed migrate_v2.sql
	migrateV2 string
)

const schemaVersion = 2

var (
	errNewerSchema    = errors.New("database schema is newer than this binary")
	errClaimsNotEmpty = errors.New("schema v1 claims tables hold rows; move the database aside and start a new one")
	errForeignKeys    = errors.New("migration left foreign key violations")
	errOpenBusy       = errors.New("another akashi process held the database open lock for too long")
)

const (
	openLockWait  = 10 * time.Second
	openLockRetry = 20 * time.Millisecond
)

const connParams = "_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)&_txlock=immediate"

func Open(ctx context.Context, path string) (*sql.DB, error) {
	name, err := dsn(path)
	if err != nil {
		return nil, err
	}
	lock, err := lockOpen(ctx, path+".lock")
	if err != nil {
		return nil, err
	}
	defer func() { _ = lock.Unlock() }()
	db, err := sql.Open("sqlite", name)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	if err := migrate(ctx, db); err != nil {
		return nil, errors.Join(err, db.Close())
	}
	return db, nil
}

func lockOpen(ctx context.Context, path string) (*filelock.Lock, error) {
	deadline := time.Now().Add(openLockWait)
	for {
		lock, err := filelock.TryLock(path)
		if err == nil {
			return lock, nil
		}
		if !errors.Is(err, filelock.ErrLocked) {
			return nil, fmt.Errorf("database open lock: %w", err)
		}
		if time.Now().After(deadline) {
			return nil, errOpenBusy
		}
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("wait for the database open lock: %w", ctx.Err())
		case <-time.After(openLockRetry):
		}
	}
}

func dsn(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("resolve %s: %w", path, err)
	}
	slashed := filepath.ToSlash(abs)
	if !strings.HasPrefix(slashed, "/") {
		slashed = "/" + slashed
	}
	uri := url.URL{Scheme: "file", Path: slashed, RawQuery: connParams}
	return uri.String(), nil
}

type rowQuerier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func userVersion(ctx context.Context, q rowQuerier) (int, error) {
	var version int
	if err := q.QueryRowContext(ctx, "pragma user_version").Scan(&version); err != nil {
		return 0, fmt.Errorf("read schema version: %w", err)
	}
	return version, nil
}

func migrate(ctx context.Context, db *sql.DB) error {
	version, err := userVersion(ctx, db)
	if err != nil {
		return err
	}
	switch {
	case version == schemaVersion:
		return nil
	case version > schemaVersion:
		return fmt.Errorf("%w: %d > %d", errNewerSchema, version, schemaVersion)
	case version == 0:
		return inTx(ctx, db, func(tx *sql.Tx) error {
			if current, err := userVersion(ctx, tx); err != nil || current != 0 {
				return err
			}
			return execAll(ctx, tx, captureSchema, claimsSchema)
		})
	}
	return fromV1(ctx, db)
}

func fromV1(ctx context.Context, db *sql.DB) error {
	conn, err := db.Conn(ctx)
	if err != nil {
		return fmt.Errorf("migration connection: %w", err)
	}
	defer func() { _ = conn.Close() }()
	if _, err := conn.ExecContext(ctx, "pragma foreign_keys = off"); err != nil {
		return fmt.Errorf("disable foreign keys: %w", err)
	}
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin migration: %w", err)
	}
	if err := upgradeV1(ctx, tx); err != nil {
		return errors.Join(err, tx.Rollback())
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit migration: %w", err)
	}
	if _, err := conn.ExecContext(ctx, "pragma foreign_keys = on"); err != nil {
		return fmt.Errorf("enable foreign keys: %w", err)
	}
	return nil
}

func upgradeV1(ctx context.Context, tx *sql.Tx) error {
	current, err := userVersion(ctx, tx)
	if err != nil || current == schemaVersion {
		return err
	}
	return v1ToV2(ctx, tx)
}

func v1ToV2(ctx context.Context, tx *sql.Tx) error {
	var hasClaimText int
	if err := tx.QueryRowContext(ctx, `select count(*) from sqlite_master where name = 'claim_text'`).Scan(&hasClaimText); err != nil {
		return fmt.Errorf("inspect schema: %w", err)
	}
	if hasClaimText == 0 {
		if err := replaceOldClaimTables(ctx, tx); err != nil {
			return err
		}
	}
	if err := execAll(ctx, tx, migrateV2); err != nil {
		return err
	}
	var violations int
	if err := tx.QueryRowContext(ctx, "select count(*) from pragma_foreign_key_check").Scan(&violations); err != nil {
		return fmt.Errorf("check foreign keys: %w", err)
	}
	if violations > 0 {
		return fmt.Errorf("%w: %d", errForeignKeys, violations)
	}
	return setVersion(ctx, tx)
}

func replaceOldClaimTables(ctx context.Context, tx *sql.Tx) error {
	for _, table := range []string{"verdicts", "evidence", "anchors", "claims"} {
		var rows int
		if err := tx.QueryRowContext(ctx, "select count(*) from "+table).Scan(&rows); err != nil {
			return fmt.Errorf("count %s: %w", table, err)
		}
		if rows > 0 {
			return fmt.Errorf("%w (%s)", errClaimsNotEmpty, table)
		}
		if _, err := tx.ExecContext(ctx, "drop table "+table); err != nil {
			return fmt.Errorf("drop %s: %w", table, err)
		}
	}
	return execAll(ctx, tx, claimsSchema)
}

func inTx(ctx context.Context, db *sql.DB, apply func(*sql.Tx) error) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin migration: %w", err)
	}
	if err := apply(tx); err != nil {
		return errors.Join(err, tx.Rollback())
	}
	if err := setVersion(ctx, tx); err != nil {
		return errors.Join(err, tx.Rollback())
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit migration: %w", err)
	}
	return nil
}

func execAll(ctx context.Context, tx *sql.Tx, scripts ...string) error {
	for _, script := range scripts {
		if _, err := tx.ExecContext(ctx, script); err != nil {
			return fmt.Errorf("apply schema: %w", err)
		}
	}
	return nil
}

func setVersion(ctx context.Context, tx *sql.Tx) error {
	if _, err := tx.ExecContext(ctx, fmt.Sprintf("pragma user_version = %d", schemaVersion)); err != nil {
		return fmt.Errorf("set schema version: %w", err)
	}
	return nil
}
