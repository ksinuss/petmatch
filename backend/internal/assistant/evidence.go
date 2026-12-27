package assistant

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
)

// Tool arguments are hypotheses. The model may fill in *missing* attributes,
// but may never replace explicit choices or reapply a waived condition.
// Restricted values are validated before the tool executes, and every
// returned pet is checked again by the service with all constraints applied.
func supplement(s State, proposed SearchInput) (State, bool) {
	if proposed.validate() != nil {
		return s, false
	}
	result := s
	used := s.Constraints()
	unset := func(key string) bool { return used[key] == "" && !slices.Contains(s.Ignored, key) }
	for _, key := range []string{"type", "city", "breed", "name", "activity", "sex", "size", "vaccinated", "sterilized"} {
		v := *slot(&proposed.Filters, key)
		if unset(key) && v != "" {
			result.set(key, v, false, false)
		}
	}
	f, l := &result.Hard.Filters, &result.Hard.Lifestyle
	if unset("age") {
		f.MinAgeMonths, f.MaxAgeMonths = proposed.Filters.MinAgeMonths, proposed.Filters.MaxAgeMonths
	}
	if unset("children") {
		f.Children = proposed.Filters.Children || proposed.Lifestyle.Children
	}
	if unset("dogs") {
		f.Dogs = proposed.Filters.Dogs || proposed.Lifestyle.Dogs
	}
	if unset("cats") {
		f.Cats = proposed.Filters.Cats || proposed.Lifestyle.Cats
	}
	if unset("experience") {
		l.Experience = proposed.Lifestyle.Experience
	}
	if unset("housing") {
		l.Housing = proposed.Lifestyle.Housing
	}
	if unset("lifestyle_activity") {
		l.Activity = proposed.Lifestyle.Activity
	}
	if unset("alone_hours") {
		l.AloneHours = proposed.Lifestyle.AloneHours
	}
	if unset("walk_minutes") {
		l.WalkMinutes = proposed.Lifestyle.WalkMinutes
	}
	if reflect.DeepEqual(s.Hard, result.Hard) || result.Hard.validate() != nil {
		return s, false
	}
	result.freshPage()
	return result, true
}

// Compare on the same evaluable factors. Prefer an explicit difference
// that can be checked in the profile to a blanket winner from sparse data.
func compareEvidence(rows []Selection) string {
	if len(rows) < 2 {
		return ""
	}
	for _, f := range rows[0].Match.Factors {
		key := f.Label
		var yes, no []string
		for _, row := range rows {
			for _, other := range row.Match.Factors {
				if other.Label != key {
					continue
				}
				if other.Status == "match" {
					yes = append(yes, row.Pet.Name)
				} else if other.Status == "conflict" {
					no = append(no, row.Pet.Name)
				}
			}
		}
		if len(yes) > 0 && len(no) > 0 {
			return fmt.Sprintf("По критерию «%s» подходят %s. Есть расхождение у %s. Подробности — в строках совместимости.", strings.ToLower(f.Label), strings.Join(yes, ", "), strings.Join(no, ", "))
		}
	}
	for _, row := range rows {
		if len(row.Caveats) > 0 {
			return fmt.Sprintf("Обратите внимание на анкету питомца %s. %s", row.Pet.Name, row.Caveats[0])
		}
	}
	return "Выберите важный для вас критерий в таблице или откройте анкету, чтобы узнать больше."
}
