package service

import (
	"errors"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/google/uuid"
	"github.com/streambinder/vigor/database"
	"github.com/streambinder/vigor/model"
	"gorm.io/gorm"
)

// Cycle 034: equipment is flat. Declared ids validate against the
// canonical knowledge vocabulary; an unknown id, including a
// removed generic category, is rejected explicitly on gym save
// and on favorite equipment save, never silently dropped.
func TestValidateEquipmentIDsFlat(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:"+uuid.NewString()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.Equipment{}, &model.Modifier{}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"cable", "cable lat pulldown machine", "dumbbell"} {
		if err := db.Create(&model.Equipment{ID: id}).Error; err != nil {
			t.Fatal(err)
		}
	}
	saved := database.Knowledge
	database.Knowledge = db
	t.Cleanup(func() {
		database.Knowledge = saved
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})

	if err := ValidateEquipmentIDs([]string{"cable", "dumbbell"}); err != nil {
		t.Errorf("known ids rejected: %v", err)
	}
	if err := ValidateEquipmentIDs(nil); err != nil {
		t.Errorf("empty declaration rejected: %v", err)
	}
	for _, unknown := range []string{"leverage machine", "sled machine", "invented gear", "partner", "weight"} {
		if err := ValidateEquipmentIDs([]string{unknown}); !errors.Is(err, ErrUnknownEquipment) {
			t.Errorf("ValidateEquipmentIDs(%q) = %v, want ErrUnknownEquipment", unknown, err)
		}
	}

	appDB := setupCoverageDB(t)
	database.Knowledge = db
	userID := seedCoverageUser(t, appDB, "flat-equipment@example.com", "")
	if _, err := CreateGym(userID, "Flat Gym", []string{"leverage machine"}, nil, ""); !errors.Is(err, ErrUnknownEquipment) {
		t.Errorf("CreateGym generic category = %v, want ErrUnknownEquipment", err)
	}
	_, err = CreateGym(userID, "Flat Gym", []string{"cable"}, nil, "")
	if err != nil {
		t.Fatalf("CreateGym exact ids: %v", err)
	}
	gyms, err := GetGyms(userID)
	if err != nil || len(gyms) != 1 {
		t.Fatalf("GetGyms = %v, %v", gyms, err)
	}
	unknown := []string{"ghost machine"}
	if _, err := UpdateGym(userID, gyms[0].ID, UpdateGymParams{Equipment: &unknown}); !errors.Is(err, ErrUnknownEquipment) {
		t.Errorf("UpdateGym unknown id = %v, want ErrUnknownEquipment", err)
	}
	data := map[string]any{
		"preferences": map[string]any{
			"equipment": []any{"sled machine"},
		},
	}
	if _, err := UpdateProfile(userID, UpdateProfileParams{Data: data}); !errors.Is(err, ErrUnknownEquipment) {
		t.Errorf("UpdateProfile favorite generic = %v, want ErrUnknownEquipment", err)
	}
	data["preferences"].(map[string]any)["equipment"] = []any{"cable lat pulldown machine"}
	if _, err := UpdateProfile(userID, UpdateProfileParams{Data: data}); err != nil {
		t.Errorf("UpdateProfile favorite exact id: %v", err)
	}
}
