package assistant

import (
	"fmt"
	"os"
	"reflect"
	"testing"
)

// This optional regression benchmark generates labelled requests, not user
// sessions. Every row has five explicit slots. Gold labels come from the
// template lexicon and are never inferred from the parser being evaluated.
// Run PETMATCH_EVAL=1 go test ./backend/internal/assistant -run TestStateSynthetic -v -count=1
func TestStateSynthetic(t *testing.T) {
	if os.Getenv("PETMATCH_EVAL") != "1" {
		t.Skip("opt in with PETMATCH_EVAL=1")
	}
	type item struct{ text, label string }
	types := []item{{"собаку", "dog"}, {"кошку", "cat"}, {"кролика", "rabbit"}, {"хомяка", "hamster"}, {"попугая", "bird"}}
	cities := []item{{"в Москве", "Москва"}, {"в Санкт-Петербурге", "Санкт-Петербург"}, {"из Казани", "Казань"}, {"из Екатеринбурга", "Екатеринбург"}, {"в Новосибирске", "Новосибирск"}}
	sexes := []item{{"мальчика", "male"}, {"девочку", "female"}}
	activity := []item{{"спокойный характер", "low"}, {"умеренная активность", "medium"}, {"активный характер", "high"}}
	ages := []struct {
		text   string
		lo, hi int
	}{
		{"от 2 до 5 лет", 24, 71}, {"от года", 12, -1}, {"до 6 месяцев", -1, 6}, {"не старше 2 лет", -1, 24},
		{"от двух до четырёх лет", 24, 59}, {"3–8 месяцев", 3, 8}, {"до года", -1, 11}, {"строго моложе 4 лет", -1, 47},
	}
	type metrics struct{ exact, correct, predicted, expected int }
	var v4, v5 metrics
	update := func(m *metrics, got, want Filters) {
		if reflect.DeepEqual(got, want) {
			m.exact++
		}
		for _, p := range []struct{ g, w string }{
			{got.Type, want.Type}, {got.City, want.City}, {got.Sex, want.Sex}, {got.Activity, want.Activity}, {ageLabel(got), ageLabel(want)},
			{got.Name, want.Name}, {got.Breed, want.Breed}, {got.Size, want.Size}, {got.Sterilized, want.Sterilized}, {got.Vaccinated, want.Vaccinated},
		} {
			if p.g != "" {
				m.predicted++
			}
			if p.w != "" {
				m.expected++
				if p.g == p.w {
					m.correct++
				}
			}
		}
	}
	seen := map[string]bool{}
	for a, species := range types {
		for b, city := range cities {
			for c, sex := range sexes {
				for d, active := range activity {
					for e, age := range ages {
						var query string
						switch (a + b + c + d + e) % 3 {
						case 0:
							query = fmt.Sprintf("Ищу %s %s, %s, %s. %s.", species.text, city.text, sex.text, age.text, active.text)
						case 1:
							query = fmt.Sprintf("Хочу %s %s %s, %s, %s.", species.text, sex.text, city.text, active.text, age.text)
						case 2:
							query = fmt.Sprintf("Найди %s %s, %s. Возраст %s, %s.", city.text, species.text, sex.text, age.text, active.text)
						}
						if seen[query] {
							t.Fatal("duplicate case")
						}
						seen[query] = true
						want := Filters{Type: species.label, City: city.label, Sex: sex.label, Activity: active.label}
						if age.lo >= 0 {
							want.MinAgeMonths = intPtr(age.lo)
						}
						if age.hi >= 0 {
							want.MaxAgeMonths = intPtr(age.hi)
						}
						base := localInput([]Message{{Role: "user", Content: query}}, nil)
						now := Advance(State{}, query, nil, "")
						update(&v4, base.Filters, want)
						update(&v5, now.Hard.Filters, want)
						if now.Clarify != "" {
							t.Fatal("unexpected clarification", query, now.Clarify)
						}
						if !reflect.DeepEqual(now.Hard.Filters, want) && len(seen)-v5.exact <= 3 {
							t.Log("check:", query, now.Constraints())
						}
					}
				}
			}
		}
	}
	report := func(label string, m metrics) {
		t.Logf("%s: unique=%d, exact=%d (%.4f), correct slots=%d, predicted=%d, expected=%d, micro P=%.4f R=%.4f F1=%.4f", label, len(seen), m.exact, float64(m.exact)/float64(len(seen)), m.correct, m.predicted, m.expected, float64(m.correct)/float64(m.predicted), float64(m.correct)/float64(m.expected), float64(2*m.correct)/float64(m.expected+m.predicted))
	}
	report("legacy 4.0", v4)
	report("current state", v5)
	if len(seen) != 1200 || v5.exact != len(seen) {
		t.Error("wrong sample size or regression")
	}
}
