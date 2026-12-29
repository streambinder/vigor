package database

import (
	"fmt"
	"os"

	"github.com/streambinder/vigor/clock"
	"github.com/streambinder/vigor/model"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// DB is the main application database connection.
var DB *gorm.DB

// Knowledge is the dedicated database connection for exercise data.
var Knowledge *gorm.DB

// Connect opens the application and knowledge database connections
// without running any migration. One-off tools (e.g. backfill) use it
// when the schema must be left untouched.
func Connect() error {
	var err error
	knowledgeURL := os.Getenv("KNOWLEDGE_URL")
	Knowledge, err = gorm.Open(postgres.Open(knowledgeURL), &gorm.Config{})
	if err != nil {
		return fmt.Errorf("failed to connect to exercise database: %w", err)
	}

	dbURL := os.Getenv("DATABASE_URL")
	DB, err = gorm.Open(postgres.Open(dbURL), &gorm.Config{NowFunc: clock.Now})
	if err != nil {
		return fmt.Errorf("failed to connect to database: %w", err)
	}

	return nil
}

func Init() error {
	if err := Connect(); err != nil {
		return err
	}

	if err := DB.Exec("CREATE EXTENSION IF NOT EXISTS \"uuid-ossp\";").Error; err != nil {
		return fmt.Errorf("failed to create uuid extension: %w", err)
	}

	if err := DB.AutoMigrate(
		&model.User{},
		&model.Identity{},
		&model.RefreshToken{},
		&model.PendingRegistration{},
		&model.EmailToken{},
		&model.EmailSendLedger{},
		&model.EmailSuppression{},
		&model.AuthAttempt{},
		&model.Profile{},
		&model.Training{},
		&model.Routine{},
		&model.Block{},
		&model.Activity{},
		&model.Gym{},
		&model.Plan{},
		&model.Partner{},
		&model.Report{},
		&model.Proficiency{},
		&model.Avatar{},
		&model.SharedLink{},
		&model.SharedPlanLink{},
		&model.TrainingFeedback{},
		&model.HealthExerciseSession{},
		&model.FlowSession{},
		&model.Trajectory{},
		&model.ModelStep{},
	); err != nil {
		return fmt.Errorf("failed to migrate database: %w", err)
	}

	if err := bootDaily(DB); err != nil {
		return fmt.Errorf("failed to set up daily snapshots: %w", err)
	}

	if err := bootHealthDaily(DB); err != nil {
		return fmt.Errorf("failed to set up health daily tables: %w", err)
	}

	return nil
}
