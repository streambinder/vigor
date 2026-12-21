package rag

import (
	"strings"
	"testing"

	"github.com/streambinder/vigor/model"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// similaritySQL renders one similarity query without a server, so
// the per-language deduplication shape is asserted on the SQL the
// production path builds.
func similaritySQL(t *testing.T, keywordQuery string) string {
	t.Helper()
	db, err := gorm.Open(
		postgres.Open("postgres://user:pass@127.0.0.1:1/knowledge?sslmode=disable"),
		&gorm.Config{DryRun: true, DisableAutomaticPing: true, Logger: logger.Discard},
	)
	if err != nil {
		t.Fatalf("open dry-run db: %v", err)
	}
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	var results []struct {
		ExerciseID string
		Exercise   model.Exercise `gorm:"embedded"`
	}
	query := similarityQuery(db, []float32{1, 2}, keywordQuery,
		[]string{"barbell"}, []string{"quads"}, "", nil,
		model.MethodologyWork{}, nil, 10, false)
	statement := query.Scan(&results).Statement
	if statement == nil || statement.SQL.Len() == 0 {
		t.Fatal("similarity query rendered no SQL")
	}
	return statement.SQL.String()
}

// TestSimilarityQueryDedupesPerLanguageRows guards cycle 027: with
// one embedding row per exercise-language, both query paths keep
// only the best row per exercise, and the keyword path ranks
// ts_rank on the same per-language text with the standing fusion.
func TestSimilarityQueryDedupesPerLanguageRows(t *testing.T) {
	keyword := similaritySQL(t, "spinta quads")
	for _, want := range []string{
		"DISTINCT ON (exercise_id)",
		"exercise_embeddings.lang",
		"ts_rank(to_tsvector('simple', exercise_embeddings.text)",
		"MAX(keyword_rank) OVER ()",
		"0.700000 * (1 - distance)",
		"0.300000 * keyword_rank",
	} {
		if !strings.Contains(keyword, want) {
			t.Errorf("keyword query misses %q:\n%s", want, keyword)
		}
	}

	random := similaritySQL(t, "")
	for _, want := range []string{
		"DISTINCT ON (exercise_id)",
		"exercise_id, distance ASC",
		"has_equipment DESC, distance ASC",
		"RANDOM()",
	} {
		if !strings.Contains(random, want) {
			t.Errorf("random query misses %q:\n%s", want, random)
		}
	}
	if strings.Contains(random, "ts_rank") {
		t.Errorf("random query must not rank keywords:\n%s", random)
	}
}
