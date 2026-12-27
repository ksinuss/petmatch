package recommendation

import (
	"math"
	"sort"
)

type impression struct {
	id, owner int
	traits    traits
}

const recentCount = 5

// The diversity window starts with real impressions. In 3.9 it started
// empty on each request, so single-card feeds never diversified the next pet.
func rerank(pool []candidate, in Input) []Item {
	out := make([]Item, 0, len(pool))
	if len(pool) == 0 {
		return out
	}
	recent := make([]impression, 0, recentCount)
	for i := range in.Recent {
		p := &in.Recent[i]
		if p.ID > 0 && p.OwnerID != in.UserID {
			recent = append(recent, impression{p.ID, p.OwnerID, extract(*p)})
			if len(recent) == recentCount {
				break
			}
		}
	}
	// Sort indices, not full profiles. The one-card path needs only a
	// linear scan; full rankings retain a bounded lookahead after position 1.
	order := make([]int, len(pool))
	for i := range order {
		order[i] = i
	}
	if !in.OnlyFirst {
		sort.Slice(order, func(i, j int) bool { return better(&pool[order[i]], &pool[order[j]]) })
	}
	next := make([]int, len(pool))
	for i := range next {
		next[i] = i + 1
	}
	for head := 0; head < len(order); {
		lead := head
		if in.OnlyFirst {
			for i := range order {
				if better(&pool[i], &pool[lead]) {
					lead = i
				}
			}
		}
		top := &pool[order[lead]]
		// At most three exploratory positions per 20 actual impressions. A
		// repeat request with an unchanged snapshot cannot reshuffle the page.
		slot := (max(0, in.ImpressionCount) + len(out)) % 20
		explore := len(recent) > 0 && (slot == 5 || slot == 12 || slot == 19)
		lambda, slack := .96, 5.
		if explore {
			lambda, slack = .76, 15
		}
		best, bestPrev, value := lead, -1, math.Inf(-1)
		prev, inspected := -1, 0
		for i := head; i < len(order); i = next[i] {
			if len(out) > 0 && inspected >= 64 {
				break
			}
			inspected++
			p := &pool[order[i]]
			if p.score < top.score-slack && !in.OnlyFirst {
				break
			}
			if p.score >= top.score-slack && (!p.conflict || i == lead) {
				duplicate := 0.
				for j, last := range recent {
					similarity := .9 * overlap(p.features, last.traits)
					if last.owner > 0 && last.owner == p.item.OwnerID {
						similarity += .1
					}
					if p.item.ID == last.id {
						similarity = 1
					}
					duplicate = max(duplicate, similarity*(1-.12*float64(j)))
				}
				mmr := lambda*p.score - (1-lambda)*100*duplicate
				if mmr > value || mmr == value && better(p, &pool[order[best]]) {
					best, bestPrev, value = i, prev, mmr
				}
			}
			prev = i
		}
		chosen := &pool[order[best]]
		if best != lead {
			ex := &chosen.item.Recommendation
			ex.Exploration = explore
			msg := "Для разнообразия среди близких по оценке анкет."
			if explore {
				msg = "Предлагаем другой вариант с учётом уже показанных питомцев."
			}
			ex.Reasons = append(ex.Reasons, msg)
		}
		out = append(out, chosen.item)
		if in.OnlyFirst {
			for i := range pool {
				if i != best {
					out = append(out, pool[i].item)
				}
			}
			break
		}
		if len(recent) < recentCount {
			recent = append(recent, impression{})
		}
		copy(recent[1:], recent)
		recent[0] = impression{chosen.item.ID, chosen.item.OwnerID, chosen.features}
		if best == head {
			head = next[head]
		} else {
			next[bestPrev] = next[best]
		}
	}
	return out
}

func better(a, b *candidate) bool {
	if a.score == b.score {
		return a.item.ID < b.item.ID
	}
	return a.score > b.score
}
