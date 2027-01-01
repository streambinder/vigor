package llm

import "github.com/streambinder/vigor/model"

// markFavorites stamps the profile favorites on the pool copies
// of one generation (cycle 084). The stamp is the soft-bias
// signal every deterministic pick, the candidate filter, and
// the harness search read; it carries no quota and no survival
// guarantee. Hard filters downstream (equipment, type, flags,
// contraindications, avoid, rest, coverage, demand) keep their
// rank over it.
func markFavorites(req *TrainingGenerationRequest) {
	if len(req.FavoriteExercises) == 0 {
		return
	}
	favorites := make(map[string]bool, len(req.FavoriteExercises))
	for _, ex := range req.FavoriteExercises {
		favorites[ex.ID] = true
	}
	for _, pool := range []*[]model.Exercise{
		&req.WorkExercises, &req.WarmupExercises,
		&req.CooldownExercises, &req.ElementCatalog,
		&req.PinnedExercises,
	} {
		for i := range *pool {
			if favorites[(*pool)[i].ID] {
				(*pool)[i].Favorite = true
			}
		}
	}
}
