package assistant

import (
	"encoding/json"
	"fmt"
	"io"
	"reflect"
	"sort"
	"strings"

	"github.com/tkachevamaria/petmatch/backend/internal/model"
)

type schema map[string]any

func obj(fields schema, required ...string) schema {
	s := schema{"type": "object", "properties": fields, "additionalProperties": false}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}
func enum(values ...string) schema { return schema{"type": "string", "enum": values} }
func textField() schema            { return schema{"type": "string", "maxLength": 100} }
func intField(max int) schema      { return schema{"type": "integer", "minimum": 0, "maximum": max} }
func boolField() schema            { return schema{"type": "boolean"} }
func idField() schema              { return schema{"type": "integer", "minimum": 1} }
func filterSchema() schema {
	types := []string{}
	for k := range model.PetCategoryLabels {
		types = append(types, k)
	}
	sort.Strings(types)
	return obj(schema{
		"type": enum(types...), "city": textField(), "sex": enum("male", "female"), "breed": textField(), "name": textField(),
		"min_age_months": intField(1800), "max_age_months": intField(1800), "size": enum("small", "medium", "large"),
		"activity": enum("low", "medium", "high"), "vaccinated": enum("yes", "no"), "sterilized": enum("yes", "no"),
		"children": boolField(), "cats": boolField(), "dogs": boolField(),
	})
}
func lifestyleSchema() schema {
	return obj(schema{"housing": enum("apartment", "house"), "activity": enum("low", "medium", "high"), "experience": enum("beginner", "experienced"),
		"alone_hours": intField(24), "walk_minutes": intField(1440), "children": boolField(), "cats": boolField(), "dogs": boolField()})
}
func searchSchema() schema {
	return obj(schema{"filters": filterSchema(), "lifestyle": lifestyleSchema()}, "filters")
}
func idsSchema() schema {
	return schema{"type": "array", "items": idField(), "minItems": 2, "maxItems": 4, "uniqueItems": true}
}
func toolDefinitions() []map[string]any {
	makeTool := func(name, description string, parameters schema) map[string]any {
		return map[string]any{
			"type": "function", "function": map[string]any{"name": name, "description": description, "parameters": parameters},
		}
	}
	return []map[string]any{
		makeTool("get_recommendations", "Get personal suggestions ranked on the server from the user's profile and feedback. Supply filters={} when the user asks for personal suggestions without further constraints. Raw profile and activity are private.", searchSchema()),
		makeTool("search_pets", "Search real available adoption listings. Hard filters must match exactly; use lifestyle for weighted compatibility. Never relax hard constraints without user permission.", searchSchema()),
		makeTool("get_pet_details", "Retrieve actual public details for a pet ID obtained from search or earlier conversation.", obj(schema{"pet_id": idField()}, "pet_id")),
		makeTool("get_shelter_profile", "Retrieve the public owner/shelter profile for an available pet ID; not personal or private account data.", obj(schema{"pet_id": idField()}, "pet_id")),
		makeTool("calculate_compatibility", "Compute deterministic compatibility with explicit lifestyle and household information for one real pet. Score is not a probability.", obj(schema{"pet_id": idField(), "lifestyle": lifestyleSchema()}, "pet_id", "lifestyle")),
		makeTool("compare_pets", "Compare two to four real available pets. Include explicitly stated lifestyle if available.", obj(schema{"pet_ids": idsSchema(), "lifestyle": lifestyleSchema()}, "pet_ids")),
		makeTool("prepare_adoption_request", "Prepare a confirmation card for a pet the user wants to meet. Read-only: never submits or approves a request; the user must click the confirmation button.", obj(schema{"pet_id": idField()}, "pet_id")),
		makeTool("ask_clarification", "When a search is ambiguous, ask up to two relevant questions. Choose codes, not invented facts.", obj(schema{"questions": schema{"type": "array", "items": enum("type", "city", "age", "activity", "housing", "experience", "alone", "household", "walks", "pet", "relax"), "minItems": 1, "maxItems": 2, "uniqueItems": true}}, "questions")),
	}
}

// The only information about an owner the agent may request. No email, password,
// private notes, phone/address, or unrestricted profile access.
type ShelterView struct {
	ID       int               `json:"id"`
	Name     string            `json:"name"`
	Role     string            `json:"role"`
	Location string            `json:"location,omitempty"`
	Bio      string            `json:"bio,omitempty"`
	Details  map[string]string `json:"details,omitempty"`
}
type ShelterLookup func(ownerID int) (ShelterView, error)
type ToolEvent struct {
	Name   string `json:"name"`
	Status string `json:"status"` // ok/error
	Count  int    `json:"count,omitempty"`
}

type toolSession struct {
	catalog   map[int]model.Pet
	known     map[int]bool
	pets      []model.Pet
	result    Result
	lookup    ShelterLookup
	previous  SearchInput
	searched  bool
	action    string
	questions []string
}

func newToolSession(pets []model.Pet, lookup ShelterLookup) *toolSession {
	catalog := map[int]model.Pet{}
	eligible := []model.Pet{}
	for _, p := range pets {
		// SQL already restricts by owner and availability; explicit status is checked again.
		if p.ID > 0 && (p.Status == "" || p.Status == "available") {
			catalog[p.ID] = p
			eligible = append(eligible, p)
		}
	}
	return &toolSession{catalog: catalog, known: map[int]bool{}, pets: eligible, lookup: lookup, result: Result{Pets: []model.Pet{}, Compatibility: []Compatibility{}, Tools: []ToolEvent{}, Provider: "openrouter", Mode: "agent"}}
}
func decodeArgs(raw string, dest any) error {
	if len(raw) == 0 || len(raw) > 8192 {
		return fmt.Errorf("invalid argument size")
	}
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dest); err != nil {
		return fmt.Errorf("invalid tool arguments")
	}
	if err := dec.Decode(new(any)); err != io.EOF {
		return fmt.Errorf("extra JSON data")
	}
	return nil
}
func clip(s string, max int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) > max {
		return string(r[:max]) + "…"
	}
	return string(r)
}

// Compact bounded public facts for tool results, no account data or uploaded files.
func compactPet(p model.Pet) map[string]any {
	raw, _ := json.Marshal(p.Details)
	d := map[string]any{}
	_ = json.Unmarshal(raw, &d)
	for k, v := range d {
		if text, ok := v.(string); ok {
			if text == "" {
				delete(d, k)
			} else {
				d[k] = clip(text, 140)
			}
		}
	}
	return map[string]any{"id": p.ID, "name": clip(p.Name, 80), "type": p.Type, "breed": clip(p.Breed, 90), "age_months": ageMonths(p), "description": clip(p.Description, 400), "details": d, "adoption_mode": p.AdoptionMode}
}
func (s *toolSession) pet(id int) (model.Pet, error) {
	p, ok := s.catalog[id]
	if !ok {
		return model.Pet{}, fmt.Errorf("pet_not_available")
	}
	if !s.known[id] {
		return model.Pet{}, fmt.Errorf("pet_id_not_obtained_from_search_or_conversation")
	}
	if s.searched && !s.previous.matches(p) {
		return model.Pet{}, fmt.Errorf("pet_does_not_match_current_hard_filters")
	}
	return p, nil
}
func (s *toolSession) cards(pets []model.Pet, input SearchInput) {
	s.result.Pets = append([]model.Pet{}, pets...)
	s.result.Compatibility = []Compatibility{}
	for _, p := range pets {
		s.result.Compatibility = append(s.result.Compatibility, calculate(p, input))
	}
}
func (s *toolSession) mergeLifestyle(l Lifestyle) Lifestyle {
	// A follow-up tool may omit fields: reuse the same request's last explicit context.
	p := s.previous.Lifestyle
	if l.Housing == "" {
		l.Housing = p.Housing
	}
	if l.Activity == "" {
		l.Activity = p.Activity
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
	l.Children = l.Children || p.Children
	l.Cats = l.Cats || p.Cats
	l.Dogs = l.Dogs || p.Dogs
	return l
}
func (s *toolSession) run(name, raw string) (any, int, error) {
	switch name {
	case "search_pets", "get_recommendations":
		var a SearchInput
		// Distinguish an explicitly empty filter object from a missing argument.
		var required struct {
			Filters   *Filters  `json:"filters"`
			Lifestyle Lifestyle `json:"lifestyle"`
		}
		if err := decodeArgs(raw, &required); err != nil {
			return nil, 0, err
		}
		if required.Filters == nil {
			return nil, 0, fmt.Errorf("filters required")
		}
		a = SearchInput{Filters: *required.Filters, Lifestyle: required.Lifestyle}
		if err := a.validate(); err != nil {
			return nil, 0, err
		}
		if s.searched && !reflect.DeepEqual(s.previous.Filters, a.Filters) {
			return nil, 0, fmt.Errorf("hard_filters_cannot_change_within_one_turn; ask user first")
		}
		a.Lifestyle = s.mergeLifestyle(a.Lifestyle)
		s.previous = a
		s.searched = true
		s.action = "search"
		if name == "get_recommendations" {
			s.action = "recommend"
		}
		s.result.Comparison = false
		s.result.ConfirmationPetID = 0
		ranked := rankPets(s.pets, a)
		n := min(4, len(ranked))
		pets := []model.Pet{}
		items := []any{}
		for _, item := range ranked[:n] {
			pets = append(pets, item.Pet)
			s.known[item.Pet.ID] = true
			items = append(items, map[string]any{"pet": compactPet(item.Pet), "compatibility": item.Match})
		}
		s.cards(pets, a)
		s.result.TotalMatches = len(ranked)
		s.result.Applied = &a
		return map[string]any{"total_matches": len(ranked), "pets": items, "filters": a.Filters}, len(ranked), nil
	case "get_pet_details", "get_shelter_profile", "prepare_adoption_request":
		var a struct {
			PetID int `json:"pet_id"`
		}
		if err := decodeArgs(raw, &a); err != nil {
			return nil, 0, err
		}
		p, err := s.pet(a.PetID)
		if err != nil {
			return nil, 0, err
		}
		if name == "get_shelter_profile" {
			if s.lookup == nil {
				return nil, 0, fmt.Errorf("profile_unavailable")
			}
			view, err := s.lookup(p.OwnerID)
			if err != nil || view.ID != p.OwnerID {
				return nil, 0, fmt.Errorf("profile_unavailable")
			}
			safe := ShelterView{ID: view.ID, Name: clip(view.Name, 80), Role: view.Role, Location: clip(view.Location, 80), Bio: clip(view.Bio, 400), Details: map[string]string{}}
			for _, k := range []string{"organization_type", "mission", "public_intro", "service_area", "public_adoption_process", "public_requirements", "medical_care", "post_adoption_support", "public_visiting_hours", "meeting_policy"} {
				if value := view.Details[k]; value != "" {
					safe.Details[k] = clip(value, 220)
				}
			}
			exists := false
			for _, v := range s.result.Shelters {
				if v.ID == safe.ID {
					exists = true
				}
			}
			if !exists {
				s.result.Shelters = append(s.result.Shelters, safe)
			}
			if !s.searched {
				s.action = "shelter"
				s.cards([]model.Pet{p}, s.previous)
			}
			return safe, 1, nil
		}
		if name == "prepare_adoption_request" {
			s.action = "prepare"
			s.result.Comparison = false
			s.result.ConfirmationPetID = p.ID
			s.cards([]model.Pet{p}, s.previous)
			return map[string]any{"pet": compactPet(p), "status": "needs_user_confirmation", "adoption_mode": p.AdoptionMode, "created": false}, 1, nil
		}
		if !s.searched && s.action != "compare" && s.action != "prepare" {
			s.action = "details"
			s.cards([]model.Pet{p}, s.previous)
		}
		return compactPet(p), 1, nil
	case "calculate_compatibility":
		var a struct {
			PetID     int        `json:"pet_id"`
			Lifestyle *Lifestyle `json:"lifestyle"`
		}
		if err := decodeArgs(raw, &a); err != nil {
			return nil, 0, err
		}
		if a.Lifestyle == nil {
			return nil, 0, fmt.Errorf("lifestyle required")
		}
		p, err := s.pet(a.PetID)
		if err != nil {
			return nil, 0, err
		}
		input := s.previous
		input.Lifestyle = s.mergeLifestyle(*a.Lifestyle)
		if err := input.validate(); err != nil {
			return nil, 0, err
		}
		result := calculate(p, input)
		if s.searched {
			s.previous = input
			s.result.Applied = &input
			for i, shown := range s.result.Pets {
				s.result.Compatibility[i] = calculate(shown, input)
			}
		} else {
			s.action = "compatibility"
			s.result.Comparison = false
			s.result.ConfirmationPetID = 0
			s.result.Applied = &input
			s.cards([]model.Pet{p}, input)
		}
		return result, 1, nil
	case "compare_pets":
		var a struct {
			PetIDs    []int     `json:"pet_ids"`
			Lifestyle Lifestyle `json:"lifestyle"`
		}
		if err := decodeArgs(raw, &a); err != nil {
			return nil, 0, err
		}
		if len(a.PetIDs) < 2 || len(a.PetIDs) > 4 {
			return nil, 0, fmt.Errorf("choose 2 to 4 distinct IDs")
		}
		input := s.previous
		input.Lifestyle = s.mergeLifestyle(a.Lifestyle)
		if err := input.validate(); err != nil {
			return nil, 0, err
		}
		pets := []model.Pet{}
		items := []any{}
		seen := map[int]bool{}
		for _, id := range a.PetIDs {
			if seen[id] {
				return nil, 0, fmt.Errorf("duplicate pet ID")
			}
			seen[id] = true
			p, err := s.pet(id)
			if err != nil {
				return nil, 0, err
			}
			pets = append(pets, p)
			items = append(items, map[string]any{"pet": compactPet(p), "compatibility": calculate(p, input)})
		}
		s.action = "compare"
		s.result.ConfirmationPetID = 0
		s.result.Comparison = true
		s.cards(pets, input)
		s.result.Applied = &input
		return items, len(pets), nil
	case "ask_clarification":
		var a struct {
			Questions []string `json:"questions"`
		}
		if err := decodeArgs(raw, &a); err != nil {
			return nil, 0, err
		}
		if len(a.Questions) < 1 || len(a.Questions) > 2 {
			return nil, 0, fmt.Errorf("choose 1 or 2 questions")
		}
		qs := []string{}
		seen := map[string]bool{}
		for _, k := range a.Questions {
			q, ok := clarifications[k]
			if !ok || seen[k] {
				return nil, 0, fmt.Errorf("unknown or duplicate clarification")
			}
			seen[k] = true
			qs = append(qs, q)
		}
		s.questions = qs
		// Questions should not discard already verified cards.
		if s.action == "" {
			s.action = "clarify"
		}
		return map[string]any{"questions": qs}, len(qs), nil
	default:
		return nil, 0, fmt.Errorf("unknown_tool")
	}
}

var clarifications = map[string]string{
	"type":       "Кого вы рассматриваете: кошку, собаку или питомца другого вида?",
	"city":       "В каком городе вы хотите познакомиться с питомцем?",
	"age":        "Какой возраст вам подходит? Например, до года или взрослый питомец.",
	"activity":   "Какой характер и уровень активности вам подходят?",
	"housing":    "Вы живёте в квартире или в частном доме?",
	"experience": "У вас уже был опыт ухода за питомцами?",
	"alone":      "Сколько часов в день питомец будет оставаться один?",
	"household":  "Есть ли дома дети, кошки или собаки?",
	"walks":      "Сколько времени в день вы сможете уделять прогулкам?",
	"pet":        "Какого питомца вы имеете в виду? Можно назвать кличку или ID.",
	"relax":      "Какие условия готовы изменить? Например, город, возраст или пол.",
}
