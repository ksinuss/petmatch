package assistant

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"

	"github.com/tkachevamaria/petmatch/backend/internal/model"
)

// Candidate carries private, server-side evidence. Only public cards go to
// tool calls. The feed never receives dialogue filters or model output.
type Candidate struct {
	Pet               model.Pet
	Base              int
	Reasons, Warnings []string
	Saved, Skipped    bool
}
type Selection struct {
	Candidate
	Match        Compatibility
	Why, Caveats []string
	Score        float64
}
type Pool struct {
	Entries   []Candidate
	Household Lifestyle
}

func (pool Pool) Pets() []model.Pet {
	pets := make([]model.Pet, 0, len(pool.Entries))
	for _, c := range pool.Entries {
		pets = append(pets, c.Pet)
	}
	return pets
}
func (pool Pool) Documents() []Document {
	docs := make([]Document, 0, len(pool.Entries))
	for _, c := range pool.Entries {
		docs = append(docs, petDocument(c.Pet))
	}
	return docs
}
func mergeHousehold(l, p Lifestyle) Lifestyle {
	if l.Activity == "" {
		l.Activity = p.Activity
	}
	if l.Housing == "" {
		l.Housing = p.Housing
	}
	if l.Experience == "" {
		l.Experience = p.Experience
	}
	if l.AloneHours == nil {
		l.AloneHours = p.AloneHours
	}
	if l.WalkMinutes == nil {
		l.WalkMinutes = p.WalkMinutes
	}
	l.Cats = l.Cats || p.Cats
	l.Dogs = l.Dogs || p.Dogs
	l.Children = l.Children || p.Children
	return l
}
func addOnce(items []string, text string) []string {
	if text != "" && !slices.Contains(items, text) {
		items = append(items, text)
	}
	return items
}
func softFit(p model.Pet, f Filters) (float64, int, []string, []string) {
	yes, no := []string{}, []string{}
	for _, q := range []struct{ label, want, actual string }{
		{"вид", f.Type, p.Type}, {"пол", f.Sex, p.Details.Sex}, {"уровень активности", f.Activity, p.Details.Activity},
		{"размер", f.Size, p.Details.Size}, {"город", f.City, p.Details.Location}, {"порода", f.Breed, p.Breed},
		{"прививки", f.Vaccinated, p.Details.Vaccinated}, {"стерилизация", f.Sterilized, p.Details.Sterilized},
	} {
		if q.want == "" {
			continue
		}
		if q.actual == q.want || (q.label == "город" || q.label == "порода") && containsText(q.actual, q.want) {
			yes = append(yes, q.label)
		} else {
			no = append(no, q.label)
		}
	}
	if f.MaxAgeMonths != nil || f.MinAgeMonths != nil {
		if (SearchInput{Filters: Filters{MinAgeMonths: f.MinAgeMonths, MaxAgeMonths: f.MaxAgeMonths}}).matches(p) {
			yes = append(yes, "возраст")
		} else {
			no = append(no, "возраст")
		}
	}
	n := len(yes) + len(no)
	return float64(100*len(yes)) / float64(max(n, 1)), n, yes, no
}

// After hard exclusions, blend only channels that carry evidence for this
// request. Stable ties and plain profile queries preserve the feed order.
func (pool Pool) selectPets(s State, sig Signals, personal bool) []Selection {
	list := []Selection{}
	target := len(s.Selected) > 0 && s.Action != "negative_feedback"
	life := mergeHousehold(s.Hard.Lifestyle, pool.Household)
	query := s.Hard
	query.Lifestyle = life
	for _, c := range pool.Entries {
		p := c.Pet
		if p.Status != "available" || !s.Allows(p) || !query.matches(p) {
			continue
		}
		if target {
			if !slices.Contains(s.Selected, p.ID) {
				continue
			}
		} else {
			if c.Saved != (s.Scope == "favorites") || personal && c.Skipped || s.Action == "show_more" && slices.Contains(s.Shown, p.ID) {
				continue
			}
		}
		m := calculate(p, query)
		choice := Selection{Candidate: c, Match: m}
		score, weight := float64(c.Base)*35., 35.
		explicit := s.Hard.Lifestyle != (Lifestyle{})
		// Compatibility already enters the feed score. Only add the dialogue
		// channel when a new lifestyle condition has been supplied.
		if explicit && m.Score != nil {
			score += 25 * (35 + (float64(*m.Score)-35)*float64(m.Coverage)/100)
			weight += 25
		}
		soft, n, yes, no := softFit(p, s.Soft)
		if n > 0 {
			score += 15 * soft
			weight += 15
			if len(yes) > 0 {
				choice.Why = append(choice.Why, "Совпали пожелания — "+strings.Join(yes, ", ")+".")
			}
			if len(no) > 0 {
				choice.Caveats = append(choice.Caveats, "Не совпадает или требует уточнения — "+strings.Join(no, ", ")+".")
			}
		}
		if sig.Semantic {
			if value, ok := sig.Scores[p.ID]; ok {
				score += 25 * 100 * value
				weight += 25
				if value >= .35 {
					choice.Why = append(choice.Why, "Описание близко по смыслу к вашему запросу.")
				}
			}
		}
		if c.Skipped {
			choice.Caveats = append(choice.Caveats, "Вы пропускали эту анкету в ленте.")
		}
		if c.Saved {
			choice.Why = append(choice.Why, "Вы добавили питомца в избранное.")
		}
		for _, f := range m.Factors {
			if f.Status == "match" {
				choice.Why = addOnce(choice.Why, f.Reason)
			} else {
				choice.Caveats = addOnce(choice.Caveats, f.Reason)
			}
		}
		for _, v := range c.Reasons {
			if !strings.HasPrefix(v, "Знакомство с каталогом") && !strings.HasPrefix(v, "Одна из доступных") {
				choice.Why = addOnce(choice.Why, v)
			}
		}
		for _, v := range c.Warnings {
			choice.Caveats = addOnce(choice.Caveats, v)
		}
		if len(choice.Why) == 0 && hasFilter(s.Hard.Filters) {
			choice.Why = []string{"Соответствует обязательным условиям поиска."}
		}
		if len(choice.Why) == 0 {
			choice.Why = []string{"Пока мало данных о предпочтениях. Можно уточнить условия подбора."}
		}
		choice.Score = score / weight
		// Preserve the actual order (including the diversity pass) when there
		// is no new comparison factor.
		if weight == 35 {
			choice.Score = 0
		}
		list = append(list, choice)
	}
	sort.SliceStable(list, func(i, j int) bool {
		a, b := list[i], list[j]
		if target {
			return slices.Index(s.Selected, a.Pet.ID) < slices.Index(s.Selected, b.Pet.ID)
		}
		if s.Action == "negative_feedback" {
			aShown, bShown := slices.Contains(s.Shown, a.Pet.ID), slices.Contains(s.Shown, b.Pet.ID)
			if aShown != bShown {
				return !aShown
			}
		}
		if a.Skipped != b.Skipped {
			return !a.Skipped
		}
		return a.Score > b.Score
	})
	return list
}

// Reduce uncertainty over remaining candidates. Ignore known, waived and
// single-valued attributes. Missing values reduce the expected usefulness.
func nextQuestion(s State, list []Selection) (string, string, []string, float64) {
	if len(list) < 5 {
		return "", "", nil, 0
	}
	used := s.Constraints()
	best, key, ask, options := 0., "", "", []string{}
	type option struct{ value, label string }
	for _, q := range []struct {
		key, text string
		get       func(model.Pet) string
		values    []option
	}{
		{"activity", "Какой характер вам ближе?", func(p model.Pet) string { return p.Details.Activity }, []option{{"low", "Спокойный характер"}, {"medium", "Умеренная активность"}, {"high", "Активный характер"}}},
		{"age", "Какой возраст вам подходит?", func(p model.Pet) string {
			n := ageMonths(p)
			switch {
			case n <= 0:
				return ""
			case n < 12:
				return "baby"
			case n < 48:
				return "young"
			default:
				return "older"
			}
		}, []option{{"baby", "До года"}, {"young", "От 1 до 3 лет"}, {"older", "От 4 лет"}}},
		{"size", "Какой размер питомца вам подходит?", func(p model.Pet) string { return p.Details.Size }, []option{{"small", "Небольшой размер"}, {"medium", "Средний размер"}, {"large", "Крупный размер"}}},
		{"sex", "Есть ли пожелания по полу?", func(p model.Pet) string { return p.Details.Sex }, []option{{"male", "Мальчик"}, {"female", "Девочка"}}},
	} {
		if used[q.key] != "" || slices.Contains(s.Ignored, q.key) {
			continue
		}
		counts := map[string]int{}
		n := 0
		for _, c := range list {
			v := q.get(c.Pet)
			if v != "" && v != "unknown" {
				n++
				counts[v]++
			}
		}
		if len(counts) < 2 {
			continue
		}
		gain := 0.
		labels := []string{}
		for _, v := range q.values {
			if k := counts[v.value]; k > 0 {
				x := float64(k) / float64(n)
				gain -= x * math.Log2(x)
				labels = append(labels, v.label)
			}
		}
		gain *= float64(n) / float64(len(list))
		if gain > best+1e-8 {
			best, key, ask, options = gain, q.key, q.text, append(labels, "Неважно")
		}
	}
	return key, ask, options, math.Round(best*1000) / 1000
}

func matchText(row Selection) string {
	p, d := row.Pet, row.Pet.Details
	parts := []string{}
	if v := stateLabels["activity"][d.Activity]; v != "" {
		parts = append(parts, strings.ToLower(v))
	}
	if d.Location != "" {
		parts = append(parts, d.Location)
	}
	if len(parts) == 0 {
		return p.Name + " — " + row.Why[0]
	}
	return fmt.Sprintf("%s — %s.", p.Name, strings.Join(parts, ", "))
}
