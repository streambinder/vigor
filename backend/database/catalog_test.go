package database

import (
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/streambinder/vigor/model"
	"gorm.io/gorm"
)

// Merge-map resolution and the flat equipment catalog read the
// knowledge database; a read failure resolves to the declared ids.
func TestCatalogMergeAndEquipment(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.ExerciseMerge{}, &model.Equipment{}); err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.ExerciseMerge{
		Removed: "old-alpha", Survivor: "alpha",
	}).Error; err != nil {
		t.Fatal(err)
	}
	equipment := []model.Equipment{
		{ID: "alpha machine", Dedicated: true, Loadable: true},
		{ID: "barbell", Loadable: true},
	}
	if err := db.Create(&equipment).Error; err != nil {
		t.Fatal(err)
	}
	saved := Knowledge
	Knowledge = db
	t.Cleanup(func() { Knowledge = saved })

	merges, err := ExerciseMerges()
	if err != nil || merges["old-alpha"] != "alpha" {
		t.Errorf("ExerciseMerges = %v, %v", merges, err)
	}
	if got := ResolveExerciseID("old-alpha"); got != "alpha" {
		t.Errorf("ResolveExerciseID = %q, want alpha", got)
	}
	if got := ResolveExerciseIDs([]string{"old-alpha", "alpha", "beta"}); len(got) != 2 || got[0] != "alpha" || got[1] != "beta" {
		t.Errorf("ResolveExerciseIDs = %v", got)
	}
	catalog, err := EquipmentCatalog()
	if err != nil || len(catalog) != 2 {
		t.Errorf("EquipmentCatalog = %v, %v", catalog, err)
	}

	// Read failure: history stays readable, declared stands.
	if err := db.Migrator().DropTable(
		&model.ExerciseMerge{}, &model.Equipment{}); err != nil {
		t.Fatal(err)
	}
	if _, err := ExerciseMerges(); err == nil {
		t.Error("ExerciseMerges on dropped table succeeded, want error")
	}
	if got := ResolveExerciseID("old-alpha"); got != "old-alpha" {
		t.Errorf("failed resolve = %q, want the id itself", got)
	}
	if got := ResolveExerciseIDs([]string{"old-alpha"}); len(got) != 1 || got[0] != "old-alpha" {
		t.Errorf("failed resolve list = %v", got)
	}
	if _, err := EquipmentCatalog(); err == nil {
		t.Error("EquipmentCatalog on dropped table succeeded, want error")
	}
}
