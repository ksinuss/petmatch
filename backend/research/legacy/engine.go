package legacy

import (
	"math"
	"sort"

	"github.com/tkachevamaria/petmatch/backend/internal/assistant"
	"github.com/tkachevamaria/petmatch/backend/internal/model"
)

type rankedItem struct {
	item    Item
	penalty int
	score   float64
}

// Recommend evaluates a snapshot without mutating it. RankScore is a relative
// ranking index, not a probability of adoption or a veterinary assessment.
// Explicit preference fit precedes learned affinities. Diversity changes only
// the order of near-equal candidates in the same preference-fit group.
func Recommend(in Input) Result {
	profile := parseProfile(in)
	history := deduplicateHistory(in.UserID, in.History)
	seen, likes, skips := map[int]bool{}, []model.Pet{}, []model.Pet{}
	for _, h := range history {
		seen[h.Pet.ID] = true
		if h.Like {
			likes = append(likes, h.Pet)
		} else {
			skips = append(skips, h.Pet)
		}
	}
	community := collaborativeScores(in.UserID, likes, in.Community)
	result := Result{Items: []Item{}, Method: Method, Summary: Summary{
		Mode: "discovery", Likes: len(likes), Skips: len(skips), ProfileSignals: profile.signals,
	}}
	if profile.signals > 0 {
		result.Summary.Mode = "profile"
	}
	if len(history) > 0 {
		result.Summary.Mode = "personalized"
	}
	pool := []rankedItem{}
	added := map[int]bool{}
	for _, pet := range in.Candidates {
		if pet.ID <= 0 || pet.OwnerID == in.UserID || pet.Status != "available" || seen[pet.ID] || added[pet.ID] {
			continue
		}
		added[pet.ID] = true
		// Unknown compatibility is shown with a warning. A stated incompatibility
		// with an existing child/cat/dog is a hard exclusion from "For you".
		l, d := profile.lifestyle, pet.Details
		if (l.Children && d.Children == "no") || (l.Cats && d.Cats == "no") || (l.Dogs && d.Dogs == "no") {
			continue
		}
		fit, penalty, reasons, warnings := profile.preferenceFit(pet)
		warnings = append(warnings, profile.warnings...)
		explanation := Explanation{Reasons: reasons, Warnings: warnings}
		score := 40.0 + 25.0*fit
		compat := assistant.AssessCompatibility(pet, assistant.SearchInput{Lifestyle: l})
		if len(compat.Factors) > 0 {
			explanation.Compatibility = &compat
			adjusted := 35.0
			if compat.Score != nil {
				coverage := float64(compat.Coverage) / 100
				adjusted = float64(*compat.Score)*coverage + 35.0*(1-coverage)
			}
			score += .3 * (adjusted - 35.0)
			for _, f := range compat.Factors {
				switch f.Status {
				case "match":
					explanation.Reasons = append(explanation.Reasons, f.Reason)
				case "unknown", "partial", "conflict":
					explanation.Warnings = append(explanation.Warnings, f.Reason)
				}
			}
		}
		positive, negative := affinity(pet, likes), affinity(pet, skips)
		if len(likes) > 0 {
			score += 20 * positive * float64(len(likes)) / float64(len(likes)+2)
			if positive >= .3 {
				explanation.Reasons = append(explanation.Reasons, "Есть сходство по характеристикам с питомцами, которым вы поставили лайк.")
			}
		}
		if len(skips) > 0 {
			// A skip is a weak signal, not evidence that the whole category is unwanted.
			score -= 5 * negative * float64(len(skips)) / float64(len(skips)+2)
		}
		if boost := community[pet.ID]; boost > 0 {
			score += boost
			result.Summary.Collaborative = true
			explanation.Reasons = append(explanation.Reasons, "Питомца также выбрали несколько пользователей с похожими лайками.")
		}
		if len(explanation.Reasons) == 0 {
			if result.Summary.Mode == "discovery" {
				explanation.Reasons = append(explanation.Reasons, "Знакомство с каталогом: пока недостаточно ваших предпочтений и оценок.")
			} else {
				explanation.Reasons = append(explanation.Reasons, "Одна из доступных анкет; изучите её и уточните условия у владельца.")
			}
		}
		explanation.Reasons = unique(explanation.Reasons)
		explanation.Warnings = unique(explanation.Warnings)
		score = math.Max(0, math.Min(100, score))
		explanation.RankScore = int(math.Round(score))
		pool = append(pool, rankedItem{Item{Pet: pet, Recommendation: explanation}, penalty, score})
	}
	if result.Summary.Collaborative {
		result.Summary.Mode = "hybrid"
	}
	switch result.Summary.Mode {
	case "discovery":
		result.Summary.Message = "Начнём с разных питомцев. Заполните профиль и отмечайте интересные анкеты — подбор станет персональным."
	case "profile":
		result.Summary.Message = "Подбор по вашему профилю. Лайки и пропуски помогут уточнить порядок рекомендаций."
	case "personalized":
		result.Summary.Message = "Учитываем ваш профиль, лайки и пропуски. Явные предпочтения в профиле важнее истории."
	case "hybrid":
		result.Summary.Message = "Учитываем профиль, ваши оценки и подтверждённое сходство интересов с другими пользователями."
	}
	sort.Slice(pool, func(i, j int) bool {
		if pool[i].penalty != pool[j].penalty {
			return pool[i].penalty < pool[j].penalty
		}
		if pool[i].score != pool[j].score {
			return pool[i].score > pool[j].score
		}
		return pool[i].item.ID < pool[j].item.ID
	})
	result.Items = diversify(pool)
	return result
}

func deduplicateHistory(userID int, history []HistoryItem) []HistoryItem {
	byID := map[int]HistoryItem{}
	for _, h := range history {
		if h.Pet.ID <= 0 || h.Pet.OwnerID == userID {
			continue
		}
		if old, exists := byID[h.Pet.ID]; !exists || (!old.Like && h.Like) {
			byID[h.Pet.ID] = h
		}
	}
	ids := make([]int, 0, len(byID))
	for id := range byID {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	out := make([]HistoryItem, 0, len(ids))
	for _, id := range ids {
		out = append(out, byID[id])
	}
	return out
}

// Similarity is a fixed, interpretable feature kernel. Categories must agree;
// an unknown feature contributes zero instead of a fabricated match.
func similarity(a, b model.Pet) float64 {
	if a.Type == "" || a.Type != b.Type {
		return 0
	}
	score := .45
	if x, y := normal(a.Breed), normal(b.Breed); knownBreed(x) && x == y {
		score += .15
	}
	if sameOption(a.Details.Size, b.Details.Size, "small", "medium", "large") {
		score += .10
	}
	if sameOption(a.Details.Activity, b.Details.Activity, "low", "medium", "high") {
		score += .10
	}
	if sameOption(a.Details.Sex, b.Details.Sex, "male", "female") {
		score += .10
	}
	if x, y := ageBucket(a), ageBucket(b); x >= 0 && x == y {
		score += .10
	}
	return math.Min(1, score)
}

func knownBreed(value string) bool {
	switch value {
	case "", "unknown", "неизвестно", "неизвестна", "неизвестен", "не указано", "не указана", "не указан":
		return false
	}
	return true
}

func sameOption(a, b string, choices ...string) bool {
	if a != b {
		return false
	}
	for _, v := range choices {
		if a == v {
			return true
		}
	}
	return false
}

func ageBucket(p model.Pet) int {
	n := petAgeMonths(p)
	switch {
	case n <= 0:
		return -1
	case n < 12:
		return 0
	case n < 48:
		return 1
	case n < 96:
		return 2
	default:
		return 3
	}
}

func affinity(p model.Pet, history []model.Pet) float64 {
	if len(history) == 0 {
		return 0
	}
	sum := 0.0
	for _, other := range history {
		sum += similarity(p, other)
	}
	return sum / float64(len(history))
}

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
		out[petID] = 8 * weights[petID] / total * float64(support) / float64(support+3)
	}
	return out
}

func diversify(pool []rankedItem) []Item {
	out := make([]Item, 0, len(pool))
	if len(pool) == 0 {
		return out
	}
	// An index-linked queue avoids repeatedly copying a long catalog. Inspect
	// at most 100 nearby candidates per position; ranking remains deterministic.
	next := make([]int, len(pool))
	for i := range next {
		next[i] = i + 1
	}
	next[len(next)-1] = -1
	head := 0
	for head >= 0 {
		best, bestPrev, adjusted := head, -1, -math.MaxFloat64
		start := len(out) - 3
		if start < 0 {
			start = 0
		}
		prev, inspected := -1, 0
		for i := head; i >= 0 && inspected < 100; i = next[i] {
			candidate := pool[i]
			if candidate.penalty != pool[head].penalty || candidate.score < pool[head].score-4 {
				break
			}
			value := candidate.score
			for _, recent := range out[start:] {
				if recent.Type == candidate.item.Type {
					value -= 1.5
				}
				if recent.OwnerID == candidate.item.OwnerID {
					value -= .25
				}
			}
			if value > adjusted {
				best, bestPrev, adjusted = i, prev, value
			}
			prev = i
			inspected++
		}
		chosen := pool[best].item
		if best != head {
			chosen.Recommendation.Reasons = append(chosen.Recommendation.Reasons, "Добавлен для разнообразия среди близких по оценке анкет.")
		}
		out = append(out, chosen)
		if bestPrev < 0 {
			head = next[best]
		} else {
			next[bestPrev] = next[best]
		}
	}
	return out
}

func unique(in []string) []string {
	out, seen := []string{}, map[string]bool{}
	for _, s := range in {
		if s != "" && !seen[s] {
			out = append(out, s)
			seen[s] = true
		}
	}
	return out
}
