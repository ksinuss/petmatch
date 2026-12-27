package assistant

import (
	"fmt"
	"reflect"
	"slices"
	"strings"

	"github.com/tkachevamaria/petmatch/backend/internal/model"
)

// State belongs to one user and one dialogue. Keep stable pet IDs, not
// positions or an unverified list of cards supplied by a browser.
type State struct {
	Personal    bool        `json:"personal,omitempty"`
	Hard        SearchInput `json:"hard"`
	Soft        Filters     `json:"soft"`
	Exclude     Filters     `json:"exclude"`
	Scope       string      `json:"scope"`
	Action      string      `json:"action"`
	Selected    []int       `json:"selected,omitempty"`
	Shown       []int       `json:"shown,omitempty"`
	Last        []int       `json:"last,omitempty"`
	ExcludedIDs []int       `json:"excluded_ids,omitempty"`
	Semantic    string      `json:"semantic,omitempty"`
	Clarify     string      `json:"clarify,omitempty"`
	Pending     string      `json:"pending,omitempty"`
	Ignored     []string    `json:"ignored,omitempty"`
}

// Allows enforces this conversation's constraints. The calling service must
// independently check user, ownership, active listing, scope and profile.
func (s State) Allows(p model.Pet) bool {
	if !s.Hard.matches(p) || slices.Contains(s.ExcludedIDs, p.ID) {
		return false
	}
	x := s.Exclude
	d := p.Details
	for _, pair := range [][2]string{{x.Type, p.Type}, {x.Sex, d.Sex}, {x.Size, d.Size}, {x.Activity, d.Activity}, {x.Vaccinated, d.Vaccinated}, {x.Sterilized, d.Sterilized}} {
		if pair[0] != "" && (pair[1] == "" || pair[1] == "unknown" || pair[1] == pair[0]) {
			return false
		}
	}
	for _, pair := range [][2]string{{x.City, d.Location}, {x.Breed, p.Breed}, {x.Name, p.Name}} {
		if pair[0] != "" && (pair[1] == "" || containsText(pair[1], pair[0])) {
			return false
		}
	}
	return true
}

var stateLabels = map[string]map[string]string{
	"type":               model.PetCategoryLabels,
	"sex":                {"female": "Девочка", "male": "Мальчик"},
	"size":               {"small": "Небольшой размер", "medium": "Средний размер", "large": "Крупный размер"},
	"activity":           {"low": "Спокойный характер", "medium": "Умеренная активность", "high": "Высокая активность"},
	"vaccinated":         {"yes": "С прививками", "no": "Без прививок"},
	"sterilized":         {"yes": "Стерилизован", "no": "Без стерилизации"},
	"housing":            {"house": "Живу в доме", "apartment": "Живу в квартире"},
	"experience":         {"beginner": "Без опыта", "experienced": "Есть опыт"},
	"lifestyle_activity": {"high": "Я активный человек", "medium": "Умеренный ритм жизни", "low": "Спокойный ритм жизни"},
}

// Pointers refer to fields in one input, never to shared state.
func slot(f *Filters, key string) *string {
	switch key {
	case "type":
		return &f.Type
	case "city":
		return &f.City
	case "sex":
		return &f.Sex
	case "size":
		return &f.Size
	case "activity":
		return &f.Activity
	case "breed":
		return &f.Breed
	case "name":
		return &f.Name
	case "vaccinated":
		return &f.Vaccinated
	case "sterilized":
		return &f.Sterilized
	}
	return nil
}
func (s State) Constraints() map[string]string {
	result := map[string]string{}
	for _, group := range []struct {
		f      Filters
		prefix string
	}{{s.Soft, "Желательно · "}, {s.Exclude, "Исключить · "}, {s.Hard.Filters, ""}} {
		for _, key := range []string{"type", "city", "sex", "size", "activity", "breed", "name", "vaccinated", "sterilized"} {
			v := *slot(&group.f, key)
			if v == "" {
				continue
			}
			label := stateLabels[key][v]
			if label == "" {
				label = v
			}
			result[key] = group.prefix + label
		}
		if age := ageLabel(group.f); age != "" {
			result["age"] = group.prefix + age
		}
	}
	f, l := s.Hard.Filters, s.Hard.Lifestyle
	if l.Children || f.Children {
		result["children"] = "Ладит с детьми"
	}
	if l.Cats || f.Cats {
		result["cats"] = "Ладит с кошками"
	}
	if l.Dogs || f.Dogs {
		result["dogs"] = "Ладит с собаками"
	}
	for k, v := range map[string]string{"housing": l.Housing, "experience": l.Experience, "lifestyle_activity": l.Activity} {
		if v != "" {
			result[k] = stateLabels[k][v]
		}
	}
	if l.AloneHours != nil {
		result["alone_hours"] = fmt.Sprintf("Один до %d ч", *l.AloneHours)
	}
	if l.WalkMinutes != nil {
		result["walk_minutes"] = fmt.Sprintf("Прогулки %d мин", *l.WalkMinutes)
	}
	if s.Scope == "favorites" {
		result["scope"] = "Избранное"
	}
	if s.Semantic != "" {
		result["semantic"] = "Описание · " + clip(s.Semantic, 65)
	}
	return result
}

func (s *State) clear(key string) bool {
	f, l := &s.Hard.Filters, &s.Hard.Lifestyle
	switch key {
	case "age":
		f.MinAgeMonths, f.MaxAgeMonths, s.Soft.MinAgeMonths, s.Soft.MaxAgeMonths = nil, nil, nil, nil
	case "scope":
		s.Scope = "catalog"
	case "children":
		f.Children, l.Children = false, false
	case "cats":
		f.Cats, l.Cats = false, false
	case "dogs":
		f.Dogs, l.Dogs = false, false
	case "housing":
		l.Housing = ""
	case "experience":
		l.Experience = ""
	case "lifestyle_activity":
		l.Activity = ""
	case "alone_hours":
		l.AloneHours = nil
	case "walk_minutes":
		l.WalkMinutes = nil
	case "semantic":
		s.Semantic = ""
	default:
		if slot(f, key) == nil {
			return false
		}
		for _, a := range []*Filters{f, &s.Soft, &s.Exclude} {
			*slot(a, key) = ""
		}
	}
	return true
}
func (s *State) waive(key string) bool {
	if !s.clear(key) {
		return false
	}
	if !slices.Contains(s.Ignored, key) {
		s.Ignored = append(s.Ignored, key)
	}
	return true
}
func (s *State) set(key, v string, soft, neg bool) {
	s.clear(key)
	where := &s.Hard.Filters
	if neg {
		where = &s.Exclude
	} else if soft {
		where = &s.Soft
	}
	*slot(where, key) = v
}

func (s *State) ask(key, question string) {
	s.Pending = key
	s.Clarify = question
	s.Action = "clarify"
}

func (s *State) freshPage() {
	s.Last, s.Shown, s.Selected = nil, nil, nil
}

// Advance consumes exactly one user turn. A classifier may suggest a route,
// but destructive transitions and references require explicit user input.
func Advance(prev State, text string, pets []model.Pet, hint string) State {
	t := strings.Join(strings.Fields(normalized(text)), " ")
	s := prev
	s.Ignored = slices.Clone(prev.Ignored)
	s.ExcludedIDs = slices.Clone(prev.ExcludedIDs)
	s.Pending, s.Clarify, s.Action = "", "", ""
	s.Selected = nil
	if s.Scope == "" {
		s.Scope = "catalog"
	}
	if key, ok := strings.CutPrefix(t, "убрать условие:"); ok {
		if !s.waive(strings.TrimSpace(key)) {
			s.ask("", "Какое условие вы хотите изменить?")
			return s
		}
		s.Action = "refine_search"
		s.freshPage()
		return s
	}
	if resetWords(t) {
		return State{Scope: "catalog", Action: "reset_search"}
	}
	if has(t, "новый поиск", "начнем сначала", "другой поиск", "начать заново", "ищу для подруг", "ищу для друг") {
		s = State{Scope: "catalog"}
	}
	if has(t, "не из избран", "все анкеты", "во всем каталоге", "из каталога", "не только из избран", "выйти из избран", "обычный поиск", "по всему каталог") || has(t, "по моему профил", "для меня", "по моим предпочтениям") && !has(t, "избран", "заклад") {
		s.Scope = "catalog"
	} else if AsksBookmarks([]Message{{Content: t}}) {
		s.Scope = "favorites"
	}
	if handleReference(&s, prev, t, pets, hint) {
		return s
	}
	if prev.Pending != "" && has(t, "неважно", "не важно", "без разницы", "любое", "пропусти", "все равно") {
		s.waive(prev.Pending)
	}
	applySlots(&s, t, pets, prev.Pending)
	if s.Clarify != "" {
		return s
	}
	if e := s.Hard.validate(); e != nil {
		s = prev
		s.ask("", "Параметры противоречат друг другу. Уточните, пожалуйста, значения.")
		return s
	}
	if !reflect.DeepEqual(s.Hard, prev.Hard) || !reflect.DeepEqual(s.Soft, prev.Soft) || s.Exclude != prev.Exclude || s.Scope != prev.Scope || s.Semantic != prev.Semantic {
		s.freshPage()
	}
	for k := range s.Constraints() {
		s.Ignored = slices.DeleteFunc(s.Ignored, func(x string) bool { return x == k })
	}
	switch {
	case s.Scope == "favorites":
		s.Action = "favorites"
	case AsksPersonal([]Message{{Content: t}}):
		s.Action = "recommend_pet"
	case len(s.Constraints()) > 0 || s.Hard.Lifestyle != (Lifestyle{}):
		s.Action = "find_pet"
		if len(prev.Constraints()) > 0 {
			s.Action = "refine_search"
		}
	case hint == "recommend_pet" || has(t, "подбери", "кого посовету", "покажи питом", "покажи вариант", "покажи анкет", "покажи сейчас", "подбор", "любой питом", "сразу покажи", "покажи всех"):
		s.Action = "recommend_pet"
	default:
		s.ask("type", "Кого вы ищете? Можно указать вид питомца, город и важные условия.")
	}
	return s
}
