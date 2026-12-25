package database

import (
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/google/uuid"
	"github.com/streambinder/vigor/model"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Cycle 030 schema is additive AutoMigrate only. The partial
// unique index on provider subjects must let legacy local rows
// (empty subject) coexist while real subjects stay unique.
func TestEmailAuthIdentityIndexes(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatal(err)
	}
	// Tables by hand: the uuid defaults target PostgreSQL, so
	// AutoMigrate itself cannot run on the test engine. The
	// index creation below is the same GORM path AutoMigrate
	// takes, and it proves the partial-index tag form.
	for _, ddl := range []string{
		`CREATE TABLE users (id TEXT PRIMARY KEY, email TEXT)`,
		`CREATE TABLE identities (
			id TEXT PRIMARY KEY, user_id TEXT, provider TEXT,
			provider_user_id TEXT, password_hash TEXT,
			email_verified_at DATETIME,
			created_at DATETIME, updated_at DATETIME)`,
	} {
		if err := db.Exec(ddl).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, index := range []string{
		"idx_identity_user_provider",
		"idx_identity_provider_subject",
	} {
		if err := db.Migrator().CreateIndex(&model.Identity{}, index); err != nil {
			t.Fatalf("CreateIndex %s: %v", index, err)
		}
	}

	for _, index := range []string{
		"idx_identity_user_provider",
		"idx_identity_provider_subject",
	} {
		if !db.Migrator().HasIndex(&model.Identity{}, index) {
			t.Fatalf("missing index %s", index)
		}
	}

	users := []model.User{
		{ID: uuid.New(), Email: "one@example.com"},
		{ID: uuid.New(), Email: "two@example.com"},
	}
	for _, user := range users {
		if err := db.Exec(
			`INSERT INTO users (id, email) VALUES (?, ?)`,
			user.ID.String(), user.Email,
		).Error; err != nil {
			t.Fatal(err)
		}
	}

	// Two legacy local identities with empty subjects coexist.
	for _, user := range users {
		if err := db.Create(&model.Identity{
			ID: uuid.New(), UserID: user.ID, Provider: "local",
		}).Error; err != nil {
			t.Fatalf("legacy local identity: %v", err)
		}
	}
	// One identity per provider per user.
	if err := db.Create(&model.Identity{
		ID: uuid.New(), UserID: users[0].ID, Provider: "local",
	}).Error; err == nil {
		t.Fatal("duplicate user+provider accepted")
	}
	// A Google subject belongs to one account only.
	if err := db.Create(&model.Identity{
		ID: uuid.New(), UserID: users[0].ID,
		Provider: "google", ProviderUserID: "subject-1",
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.Identity{
		ID: uuid.New(), UserID: users[1].ID,
		Provider: "google", ProviderUserID: "subject-1",
	}).Error; err == nil {
		t.Fatal("duplicate provider subject accepted")
	}
}
