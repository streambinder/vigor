package service

import (
	"testing"

	"github.com/streambinder/vigor/model"
	"gorm.io/datatypes"
)

func TestUsedFromReferences(t *testing.T) {
	training := &model.Training{
		References: datatypes.NewJSONType([]model.TrainingReference{
			{Excerpt: "claim a", URL: "https://doi.org/10.1000/a", FactID: "fact-a", Node: "PROGRAM_LOAD"},
			{Excerpt: "claim b", URL: "https://doi.org/10.1000/b", FactID: "fact-b", Node: "SELECT_EXERCISES"},
		}),
	}
	used := usedFromReferences(training)
	if len(used.Facts) != 2 || used.Facts[0].FactID != "fact-a" ||
		used.Facts[0].Node != "PROGRAM_LOAD" || used.Facts[1].Claim != "claim b" {
		t.Errorf("usedFromReferences = %+v", used)
	}
	if got := usedFromReferences(&model.Training{}); len(got.Facts) != 0 {
		t.Errorf("empty references = %+v", got)
	}
}
