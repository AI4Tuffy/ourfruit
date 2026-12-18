// Copyright 2015 The Gogs Authors. All rights reserved.
// Copyright 2017 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package modelmigration

import (
	"context"
	"errors"
	"fmt"

	"github.com/AI4Tuffy/ourfruit/modelmigration/base"
	v1 "github.com/AI4Tuffy/ourfruit/modelmigration/v1"
	"github.com/AI4Tuffy/ourfruit/modules/git"
	"github.com/AI4Tuffy/ourfruit/modules/log"
	"github.com/AI4Tuffy/ourfruit/modules/setting"

	"xorm.io/xorm/names"
)

const minDBVersion = 373 // OurFruit baseline (pre-paper migrations squashed)

type migration struct {
	idNumber    int64 // DB version is "the last migration's idNumber" + 1
	description string
	migrate     func(context.Context, base.EngineMigration) error
}

// newMigration creates a new migration
func newMigration(idNumber int64, desc string, fn func(context.Context, base.EngineMigration) error) *migration {
	return &migration{idNumber: idNumber, description: desc, migrate: fn}
}

// Migrate executes the migration
func (m *migration) Migrate(ctx context.Context, x base.EngineMigration) error {
	return m.migrate(ctx, x)
}

// Version describes the version table. Should have only one row with id==1
type Version struct {
	ID      int64 `xorm:"pk autoincr"`
	Version int64 // DB version is "the last migration's idNumber" + 1
}

var preparedMigrations []*migration

// This is a sequence of migrations. Add new migrations to the bottom of the list.
func prepareMigrationTasks() []*migration {
	if preparedMigrations != nil {
		return preparedMigrations
	}
	preparedMigrations = []*migration{
		newMigration(373, "Add paper_metadata table", v1.AddPaperMetadataTable),
		newMigration(374, "Add paper_citation table", v1.AddPaperCitationTable),
		newMigration(375, "Add paper_revision table", v1.AddPaperRevisionTable),
		newMigration(376, "Decouple paper_revision from release", v1.DecouplePaperRevisionFromRelease),
		newMigration(377, "Drop retired forge tables and repository columns", v1.DropRetiredForgeSchema),
		newMigration(378, "Store paper discussion anchors independently of issue text", v1.StructurePaperDiscussionAnchors),
		newMigration(379, "Drop retired repository code index status", v1.DropRepoIndexerStatus),
		newMigration(380, "Classify paper report affiliation and discussion evidence", v1.ClassifyPaperReports),
		newMigration(381, "Order paper feeds by first publication", v1.AddPaperFirstPublishedUnix),
		newMigration(382, "Redraw generated user avatars", v1.ResetGeneratedAvatars),
		newMigration(383, "Replace external issue trackers with built-in discussions", v1.RemoveExternalTrackerUnits),
		newMigration(384, "Store manuscript metadata and ordered paper references", v1.AddPaperManuscriptTables),
		newMigration(385, "Index references by cited work across paper versions", v1.AddReferenceWorkKeys),
	}
	return preparedMigrations
}

// GetCurrentDBVersion returns the current db version
func GetCurrentDBVersion(x base.EngineMigration) (int64, error) {
	if err := x.Sync(new(Version)); err != nil {
		return -1, fmt.Errorf("sync: %w", err)
	}

	currentVersion := &Version{ID: 1}
	has, err := x.Get(currentVersion)
	if err != nil {
		return -1, fmt.Errorf("get: %w", err)
	}
	if !has {
		return -1, nil
	}
	return currentVersion.Version, nil
}

func calcDBVersion(migrations []*migration) int64 {
	dbVer := int64(minDBVersion + len(migrations))
	if migrations[0].idNumber != minDBVersion {
		panic("migrations should start at minDBVersion")
	}
	if dbVer != migrations[len(migrations)-1].idNumber+1 {
		panic("migrations are not in order")
	}
	return dbVer
}

// ExpectedDBVersion returns the expected db version
func ExpectedDBVersion() int64 {
	return calcDBVersion(prepareMigrationTasks())
}

// EnsureUpToDate will check if the db is at the correct version
func EnsureUpToDate(ctx context.Context, x base.EngineMigration) error {
	currentDB, err := GetCurrentDBVersion(x)
	if err != nil {
		return err
	}

	if currentDB < 0 {
		return errors.New("database has not been initialized")
	}

	if minDBVersion > currentDB {
		return fmt.Errorf("DB version %d (< %d) is older than the OurFruit baseline version", currentDB, minDBVersion)
	}

	expectedDB := ExpectedDBVersion()

	if currentDB != expectedDB {
		return fmt.Errorf(`current database version %d is not equal to the expected version %d. Please run "ourfruit [--config /path/to/app.ini] migrate" to update the database version`, currentDB, expectedDB)
	}

	return nil
}

func getPendingMigrations(curDBVer int64, migrations []*migration) []*migration {
	return migrations[curDBVer-minDBVersion:]
}

func migrationIDNumberToDBVersion(idNumber int64) int64 {
	return idNumber + 1
}

// Migrate database to current version
func Migrate(ctx context.Context, x base.EngineMigration) error {
	migrations := prepareMigrationTasks()
	maxDBVer := calcDBVersion(migrations)

	// Set a new clean the default mapper to GonicMapper as that is the default for Gitea.
	x.SetMapper(names.GonicMapper{})
	if err := x.Sync(new(Version)); err != nil {
		return fmt.Errorf("sync: %w", err)
	}

	currentVersion := &Version{ID: 1}
	has, err := x.Get(currentVersion)
	if err != nil {
		return fmt.Errorf("get: %w", err)
	} else if !has {
		// If the version record does not exist, it is a fresh installation, and we can skip all migrations.
		// XORM model framework will create all tables when initializing.
		currentVersion.ID = 0
		currentVersion.Version = maxDBVer
		if _, err = x.Insert(currentVersion); err != nil {
			return fmt.Errorf("insert: %w", err)
		}
	}

	curDBVer := currentVersion.Version
	if curDBVer < minDBVersion {
		log.Fatal("Database version %d is older than the OurFruit baseline version %d.", curDBVer, minDBVersion)
		return nil
	}

	// Downgrading database version is not supported
	if maxDBVer < curDBVer {
		msg := fmt.Sprintf("Your database (migration version: %d) is for a newer release, you can not use it for this older release (%d).", curDBVer, maxDBVer)
		msg += "\nOurFruit will exit to keep your database safe and unchanged. Please use the matching release, do not change the migration version manually (incorrect manual operation may lose data)."
		if !setting.IsProd {
			msg += fmt.Sprintf("\nIf you are in development and really know what you're doing, you can force changing the migration version by executing: UPDATE version SET version=%d WHERE id=1;", maxDBVer)
		}
		log.Fatal("Migration Error: %s", msg)
		return nil
	}

	// Some migration tasks depend on the git command
	if err = git.InitSimple(); err != nil {
		return err
	}

	// Migrate
	for _, m := range getPendingMigrations(curDBVer, migrations) {
		log.Info("Migration[%d]: %s", m.idNumber, m.description)
		// Reset the mapper between each migration - migrations are not supposed to depend on each other
		x.SetMapper(names.GonicMapper{})
		if err = m.Migrate(ctx, x); err != nil {
			return fmt.Errorf("migration[%d]: %s failed: %w", m.idNumber, m.description, err)
		}
		currentVersion.Version = migrationIDNumberToDBVersion(m.idNumber)
		if _, err = x.ID(1).Update(currentVersion); err != nil {
			return err
		}
	}
	return nil
}
