package model

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// eflow: task plugin source store.
//
// task_plugin_source_snapshots is the one content-addressed store of plugin
// source. A production binding pins a source hash and every node compiles the
// bound source from this table, never from the binary it happens to run, so a
// new release cannot change what an existing binding executes and both
// blue-green slots run the same bytes. Plugins embedded in the binary are only
// seeded here when a serving process starts (never by the migrate role, so a
// blue-green dry run of the candidate migrator leaves every table unchanged).
// Rows are immutable and never deleted; the same table already keeps the
// source each accepted task ran with.

// Valid reports whether a row is self-consistent: its hash is the SHA-256 of
// its source and its identity fields are in range.
func (s TaskPluginSourceSnapshot) Valid() bool {
	return s.Matches(TaskPluginIdentity{IdentityVersion: 1, APIVersion: s.APIVersion, Key: s.Key, Version: s.Version, SourceHash: s.SourceHash})
}

// insertTaskPluginSources writes rows that are not stored yet. An existing
// row with the same hash must be byte-for-byte identical; concurrent writers
// (two slots starting together) race on the primary key and both succeed.
func insertTaskPluginSources(tx *gorm.DB, rows []TaskPluginSourceSnapshot) (int, error) {
	inserted := 0
	for _, row := range rows {
		if !row.Valid() {
			return inserted, ErrTaskPluginIdentity
		}
		result := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&row)
		if result.Error != nil {
			return inserted, result.Error
		}
		if result.RowsAffected == 1 {
			inserted++
			continue
		}
		var existing TaskPluginSourceSnapshot
		if err := tx.First(&existing, "source_hash = ?", row.SourceHash).Error; err != nil {
			return inserted, err
		}
		if existing != row {
			return inserted, fmt.Errorf("%w: stored source %s differs", ErrTaskPluginIdentity, row.SourceHash)
		}
	}
	return inserted, nil
}

// SeedTaskPluginSources stores sources outside the control-plane lock. It is
// idempotent and returns how many rows were new. Each row is its own
// statement, so slots seeding at the same time never deadlock on each other.
func (s SQLTaskPluginStore) SeedTaskPluginSources(ctx context.Context, rows []TaskPluginSourceSnapshot) (int, error) {
	if len(rows) == 0 {
		return 0, nil
	}
	db, err := s.database(ctx)
	if err != nil {
		return 0, err
	}
	return insertTaskPluginSources(db, rows)
}

// ReadTaskPluginSources returns the stored rows for hashes; missing hashes are
// absent from the map. A stored row that fails its own hash check is an error,
// never silently skipped.
func (s SQLTaskPluginStore) ReadTaskPluginSources(ctx context.Context, hashes []string) (map[string]TaskPluginSourceSnapshot, error) {
	out := map[string]TaskPluginSourceSnapshot{}
	if len(hashes) == 0 {
		return out, nil
	}
	db, err := s.database(ctx)
	if err != nil {
		return nil, err
	}
	var rows []TaskPluginSourceSnapshot
	if err := db.Where("source_hash IN ?", hashes).Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		if !row.Valid() {
			return nil, fmt.Errorf("%w: stored source %s is damaged", ErrTaskPluginIdentity, row.SourceHash)
		}
		out[row.SourceHash] = row
	}
	return out, nil
}

// requireStoredBindingSource checks, inside the control-plane transaction, that
// a written production binding points at a stored source of the same plugin.
func requireStoredBindingSource(tx *gorm.DB, b TaskPluginProductionBinding) error {
	var stored TaskPluginSourceSnapshot
	err := tx.First(&stored, "source_hash = ?", b.SourceHash).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return errors.New("production binding source is not stored")
	}
	if err != nil {
		return err
	}
	if !stored.Valid() || stored.Key != b.Key || stored.Version != b.Version {
		return errors.New("production binding does not match its stored source")
	}
	return nil
}
