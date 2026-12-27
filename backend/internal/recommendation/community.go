package recommendation

import (
	"github.com/tkachevamaria/petmatch/backend/internal/model"
	"math"
	"sort"
)

// collaborativeScores uses only positive feedback and never exposes user IDs.
// Each neighbor needs two shared positive pets. Each recommended pet needs
// three distinct qualified neighbors; both overlap and support are shrunk.
func collaborativeScores(userID int, likes []model.Pet, feedback []Feedback) map[int]float64 {
	out := map[int]float64{}
	own := map[int]bool{}
	for _, pet := range likes {
		own[pet.ID] = true
	}
	if len(own) < 2 {
		return out
	}
	users := map[int]map[int]bool{}
	for _, f := range feedback {
		if !f.Like || f.UserID <= 0 || f.UserID == userID || f.PetID <= 0 {
			continue
		}
		if users[f.UserID] == nil {
			users[f.UserID] = map[int]bool{}
		}
		users[f.UserID][f.PetID] = true
	}
	ids := make([]int, 0, len(users))
	for id := range users {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	weights, supports := map[int]float64{}, map[int]int{}
	total := 0.0
	for _, id := range ids {
		pets := users[id]
		shared := 0
		for petID := range pets {
			if own[petID] {
				shared++
			}
		}
		if shared < 2 {
			continue
		}
		sim := float64(shared) / math.Sqrt(float64(len(own)*len(pets))) * float64(shared) / float64(shared+3)
		total += sim
		for petID := range pets {
			if own[petID] {
				continue
			}
			weights[petID] += sim
			supports[petID]++
		}
	}
	if total == 0 {
		return out
	}
	for petID, support := range supports {
		if support < 3 {
			continue
		}
		out[petID] = 100 * weights[petID] / total * float64(support) / float64(support+3)
	}
	return out
}
