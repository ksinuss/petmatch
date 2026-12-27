package assistant

import (
	"reflect"
	"slices"
	"strings"

	"github.com/tkachevamaria/petmatch/backend/internal/model"
)

// A classifier suggestion can resolve an otherwise unrecognised
// follow-up. It does not get to overwrite explicit constraints, clear state,
// select a random ID, cast a vote or prepare an application.
func routePrediction(prev, current State, text string, pets []model.Pet, sig Signals) State {
	if sig.Confidence < .60 || sig.Intent == "" {
		return current
	}
	fallback := current.Action == "clarify" && current.Pending == "type"
	same := reflect.DeepEqual(prev.Constraints(), current.Constraints())
	if !same || !fallback && !slices.Contains([]string{"refine_search", "favorites", "find_pet", "recommend_pet", "get_details"}, current.Action) {
		return current
	}
	t := normalized(strings.TrimSpace(text))
	if strings.HasPrefix(t, "убрать условие:") {
		return current
	}
	result := current
	result.Pending, result.Clarify = "", ""
	switch sig.Intent {
	case "recommend_pet":
		if fallback {
			result.Action = "recommend_pet"
			return result
		}
	case "show_more":
		if len(prev.Last) > 0 && current.Action != "get_details" {
			result.Action = "show_more"
			return result
		}
	case "favorites":
		if current.Action != "get_details" && !has(t, "не из", "каталог", "не только", "все анкеты", "не хочу") {
			if result.Scope != "favorites" {
				result.freshPage()
			}
			result.Scope = "favorites"
			result.Action = "favorites"
			return result
		}
	case "care_advice":
		if !has(t, "хочу", "ищу", "найди", "подбери", "покажи", "необходим", "нужен", "нужна") {
			result.Action = "care_advice"
			return result
		}
	case "get_shelter", "explain_recommendation", "compare_pets", "get_details":
		if current.Action == "get_details" && (sig.Intent == "get_details" || !has(t, "приют", "связ", "чей", "владель", "куратор", "выбор", "оценк", "сравн", "разниц", "почему")) {
			return current
		}
		ids, bad := referenceIDs(t, prev, pets, sig.Intent == "compare_pets")
		if bad || len(ids) == 0 && len(prev.Last) == 0 {
			return current
		}
		if sig.Intent == "compare_pets" && (len(ids) < 2 || len(ids) > 4) || sig.Intent != "compare_pets" && len(ids) != 1 {
			result.ask("", "О каких анкетах речь? Уточните клички или номера карточек.")
			return result
		}
		result.Action, result.Selected = sig.Intent, ids
		return result
	}
	return current
}
