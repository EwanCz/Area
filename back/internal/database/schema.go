package database

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/EwanCz/Area/back/migrations"
)

// schemaCheckTimeout bounds the two queries that read the migration history.
const schemaCheckTimeout = 5 * time.Second

// OpenMigrated is Open followed by CheckSchema against the migrations of this
// build: it returns a connection only to a database the code can work with.
func OpenMigrated(ctx context.Context, url string) (*gorm.DB, error) {
	expected, err := migrations.Versions()
	if err != nil {
		return nil, fmt.Errorf("reading the migrations of this build: %w", err)
	}
	db, err := Open(ctx, url)
	if err != nil {
		return nil, err
	}
	if err := CheckSchema(ctx, db, expected); err != nil {
		closePool(db)
		return nil, err
	}
	return db, nil
}

// CheckSchema fails unless every migration of expected has run to its end in
// the database. A database that has more migrations than expected is accepted:
// during a rolling update, the replicas that still run the previous build must
// keep working on a schema the new build already migrated.
//
// It never applies a migration: the migrate service does, once, before the
// back end starts.
func CheckSchema(ctx context.Context, db *gorm.DB, expected []string) error {
	ctx, cancel := context.WithTimeout(ctx, schemaCheckTimeout)
	defer cancel()

	// to_regclass answers NULL, not an error, when the schema does not exist.
	var hasHistory bool
	err := db.WithContext(ctx).
		Raw("SELECT to_regclass('atlas_schema_revisions.atlas_schema_revisions') IS NOT NULL").
		Scan(&hasHistory).Error
	if err != nil {
		return fmt.Errorf("looking for the migration history: %w", err)
	}
	if !hasHistory {
		return errors.New("the database has no migration history: apply the migrations first (docker compose up migrate)")
	}

	// A migration that stopped halfway is recorded with applied < total.
	var applied []string
	err = db.WithContext(ctx).
		Raw("SELECT version FROM atlas_schema_revisions.atlas_schema_revisions WHERE applied = total").
		Scan(&applied).Error
	if err != nil {
		return fmt.Errorf("reading the migration history: %w", err)
	}
	if missing := missingVersions(expected, applied); len(missing) > 0 {
		return fmt.Errorf("the database lacks the migrations %s: apply them first (docker compose up migrate)",
			strings.Join(missing, ", "))
	}
	return nil
}

// missingVersions returns the versions of expected that are not in applied, in
// the order of expected.
func missingVersions(expected, applied []string) []string {
	done := make(map[string]bool, len(applied))
	for _, v := range applied {
		done[v] = true
	}
	var missing []string
	for _, v := range expected {
		if !done[v] {
			missing = append(missing, v)
		}
	}
	return missing
}

func closePool(db *gorm.DB) {
	if sqlDB, err := db.DB(); err == nil {
		_ = sqlDB.Close()
	}
}
