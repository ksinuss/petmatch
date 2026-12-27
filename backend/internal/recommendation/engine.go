package recommendation

import (
	"math"

	"github.com/tkachevamaria/petmatch/backend/internal/assistant"
	"github.com/tkachevamaria/petmatch/backend/internal/model"
)

type weights struct{ profile, compatibility, long, recent, community float64 }

func mixture(p requestProfile, mass float64) weights {
	// Mass counts weighted, decayed evidence, not blindly the number of rows.
	var w weights
	switch {
	case mass < .001:
		w = weights{60, 40, 0, 0, 0}
	case mass <= 5:
		w = weights{45, 35, 15, 5, 4}
	case mass <= 20:
		w = weights{30, 30, 25, 10, 6}
	default:
		w = weights{20, 30, 25, 15, 10}
	}
	if p.typeID == "" && p.city == "" && p.size == "" && p.sex == "" && p.breed == "" && !p.ageRequested {
		w.profile = 0
	}
	if p.lifestyle == (assistant.Lifestyle{}) {
		w.compatibility = 0
	}
	return w
}

// Normalize the available personal channels. The neighbor evidence is a
// separate bounded bonus: absence of supporting peers is not a negative.
func (w weights) score(profile, compatibility, long, recent, community float64) float64 {
	total := w.profile + w.compatibility + w.long + w.recent
	if total == 0 {
		return 40
	}
	raw := (w.profile*profile + w.compatibility*compatibility + w.long*long + w.recent*recent) / total
	return min(100., max(0., raw+w.community*community/100))
}

type candidate struct {
	item     Item
	features traits
	score    float64
	conflict bool
}

func (p requestProfile) allowed(pet model.Pet, strict bool) bool {
	d, l := pet.Details, p.lifestyle
	return (!strict || p.typeID == "" || p.typeID == pet.Type) &&
		!(l.Children && d.Children == "no" || l.Cats && d.Cats == "no" || l.Dogs && d.Dogs == "no")
}

// Eligible checks only household conflicts and strict profile category.
// Ownership, availability and previous feedback are checked by the caller.
func Eligible(in Input) func(model.Pet) bool {
	p := parseProfile(in)
	strict := in.StrictType || in.Profile["strict_type"] == "yes"
	return func(pet model.Pet) bool { return p.allowed(pet, strict) }
}

func round(x float64) int { return int(math.Round(x)) }

// RankScore is a relative relevance index, not a probability of adoption.
// Safety and user-selected strict limits are applied before any scoring.
func Recommend(in Input) Result {
	profile := parseProfile(in)
	summary := Summary{ProfileSignals: profile.signals, Impressions: max(0, in.ImpressionCount)}
	b := learn(in, &summary)
	peers := collaborativeScores(in.UserID, b.likes, in.Community)
	mix := mixture(profile, b.mass)
	pool := make([]candidate, 0, len(in.Candidates))
	strict := in.StrictType || in.Profile["strict_type"] == "yes"
	for i := range in.Candidates {
		pet := &in.Candidates[i]
		if pet.ID <= 0 || pet.OwnerID == in.UserID || pet.Status != "available" || b.seen[pet.ID] || !profile.allowed(*pet, strict) {
			continue
		}
		b.seen[pet.ID] = true
		fit, reasons, warnings := profile.preferenceFit(*pet, b.mass)
		ex := Explanation{Reasons: reasons, Warnings: append(warnings, profile.warnings...), Components: map[string]int{}}
		profileScore := 50 + 50*fit
		if mix.profile > 0 {
			ex.Components["profile"] = round(profileScore)
		}
		compatScore := 35.
		conflict := false
		if mix.compatibility > 0 {
			compat := assistant.AssessCompatibility(*pet, assistant.SearchInput{Lifestyle: profile.lifestyle})
			if len(compat.Factors) > 0 {
				ex.Compatibility = &compat
				if compat.Score != nil {
					compatScore += (float64(*compat.Score) - 35) * float64(compat.Coverage) / 100
					ex.Components["compatibility"] = round(compatScore)
				}
				for _, f := range compat.Factors {
					if f.Status == "match" {
						ex.Reasons = append(ex.Reasons, f.Reason)
					} else {
						ex.Warnings = append(ex.Warnings, f.Reason)
						if f.Status == "conflict" {
							conflict = true
						}
					}
				}
			}
		}
		t := extract(*pet)
		long, affinity, targeted := b.long.score(t)
		recent, _, _ := b.short.score(t)
		if mix.long > 0 {
			ex.Components["long"] = round(long)
			ex.Components["recent"] = round(recent)
			if affinity > .08 {
				text := "Среди открытых вами анкет есть похожие питомцы."
				if summary.Likes > 0 && summary.Favorites == 0 && summary.Views == 0 {
					text = "Есть сходство с питомцами, которым вы поставили лайк."
				} else if summary.Favorites > 0 && summary.Likes == 0 && summary.Views == 0 {
					text = "Похож на питомцев в избранном."
				} else if summary.Likes+summary.Favorites > 0 {
					text = "Есть сходство с питомцами, которые вас заинтересовали."
				}
				ex.Reasons = append(ex.Reasons, text)
			}
			if recent > long+3 {
				ex.Reasons = append(ex.Reasons, "Последние действия повысили приоритет этой анкеты.")
			}
			if targeted > .05 {
				ex.Warnings = append(ex.Warnings, "Есть признак, который вы ранее отметили как неподходящий.")
			}
		}
		peer := peers[pet.ID]
		if peer > 0 && mix.community > 0 {
			summary.Collaborative = true
			ex.Components["community"] = round(peer)
			ex.Reasons = append(ex.Reasons, "Питомца также выбрали несколько пользователей с похожими лайками.")
		}
		if len(ex.Reasons) == 0 {
			if profile.signals == 0 && mix.long == 0 {
				ex.Reasons = append(ex.Reasons, "Знакомство с каталогом. Пока недостаточно предпочтений и оценок.")
			} else {
				ex.Reasons = append(ex.Reasons, "Одна из доступных анкет. Уточните условия у владельца.")
			}
		}
		ex.Reasons = unique(ex.Reasons)
		ex.Warnings = unique(ex.Warnings)
		score := mix.score(profileScore, compatScore, long, recent, peer)
		ex.RankScore = round(score)
		pool = append(pool, candidate{Item{Pet: *pet, Recommendation: ex}, t, score, conflict})
	}
	switch {
	case summary.Collaborative:
		summary.Mode = "hybrid"
		summary.Message = "Учитываем ваши предпочтения, действия и интересы людей с похожим выбором."
	case mix.long > 0:
		summary.Mode = "personalized"
		summary.Message = "Учитываем профиль и ваши действия. Недавние оценки влияют сильнее."
	case profile.signals > 0:
		summary.Mode = "profile"
		summary.Message = "Начинаем с питомцев, подходящих вашему профилю."
	default:
		summary.Mode = "discovery"
		summary.Message = "Заполните профиль и отмечайте интересные анкеты для более точного подбора."
	}
	return Result{Items: rerank(pool, in), Method: Method, Summary: summary}
}

func unique(v []string) []string {
	out := make([]string, 0, len(v))
	for _, s := range v {
		duplicate := false
		for _, p := range out {
			if p == s {
				duplicate = true
				break
			}
		}
		if !duplicate && s != "" {
			out = append(out, s)
		}
	}
	return out
}
