package assistant

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/tkachevamaria/petmatch/backend/internal/model"
)

func blank(intent string) Result {
	return Result{Answer: "", Pets: []model.Pet{}, Provider: "catalog", Mode: "fallback", Engine: "Локальный подбор", Intent: intent,
		Tools: []ToolEvent{}, Compatibility: []Compatibility{}, Reasons: map[int][]string{}, Warnings: map[int][]string{}}
}

func info(r *Result, s State, signals Signals) {
	r.Intent = s.Action
	r.Constraints = s.Constraints()
	r.IntentModel = signals.Model
	if signals.Semantic {
		r.SemanticModel = signals.SemanticModel
	}
	if r.Engine == "" || r.Engine == "Локальный подбор" {
		switch {
		case r.Provider == "ollama":
			r.Engine = "Ollama · локально"
		case r.Provider == "openrouter":
			r.Engine = "OpenRouter"
		case signals.Semantic:
			r.Engine = "Смысловой поиск"
		case signals.Model != "":
			r.Engine = "Локальная ML-модель"
		default:
			r.Engine = "Локальный подбор"
		}
	}
}

func toolEvent(r *Result, kind string, n int) {
	r.Tools = append(r.Tools, ToolEvent{Name: kind, Status: "ok", Count: n})
}

func updateIDs(s *State, r *Result) {
	if len(r.Pets) == 0 {
		return
	}
	s.Last = nil
	for _, p := range r.Pets {
		s.Last = append(s.Last, p.ID)
		if !slices.Contains(s.Shown, p.ID) {
			s.Shown = append(s.Shown, p.ID)
		}
	}
	if len(s.Shown) > 2000 {
		s.Shown = s.Shown[len(s.Shown)-2000:]
	}
}

func decorate(r *Result, selected []Selection) {
	r.Pets = []model.Pet{}
	r.Compatibility = []Compatibility{}
	r.Reasons = map[int][]string{}
	r.Warnings = map[int][]string{}
	for _, it := range selected {
		r.Pets = append(r.Pets, it.Pet)
		r.Compatibility = append(r.Compatibility, it.Match)
		r.Reasons[it.Pet.ID] = it.Why
		if len(it.Caveats) > 0 {
			r.Warnings[it.Pet.ID] = it.Caveats
		}
	}
}

func localDetails(cfg Config, s State, selected []Selection) Result {
	r := blank(s.Action)
	if len(selected) == 0 || len(s.Selected) > 0 && len(selected) != len(s.Selected) || s.Action == "compare_pets" && len(selected) < 2 {
		r.Answer = "Часть выбранных анкет сейчас недоступна или не соответствует условиям. Могу показать другие варианты."
		r.Suggestions = []string{"Покажи ещё", "Подбери по моему профилю"}
		return r
	}
	selected = selected[:min(4, len(selected))]
	first := selected[0]
	if s.Action == "explain_recommendation" {
		decorate(&r, selected[:1])
		r.Answer = first.Pet.Name + " — " + strings.Join(first.Why[:min(len(first.Why), 2)], " ")
		if len(first.Caveats) > 0 {
			r.Answer += " Важно уточнить у владельца. " + first.Caveats[0]
		}
		toolEvent(&r, "calculate_compatibility", 1)
		r.Suggestions = []string{"Покажи владельца", "Покажи ещё"}
		return r
	}
	var cards []model.Pet
	var ids []int
	for _, it := range selected {
		cards = append(cards, it.Pet)
		ids = append(ids, it.Pet.ID)
	}
	session := newToolSession(cards, cfg.ShelterLookup)
	for _, id := range ids {
		session.known[id] = true
	}
	args := map[string]any{"pet_id": first.Pet.ID}
	name := map[string]string{"get_shelter": "get_shelter_profile", "get_details": "get_pet_details", "compare_pets": "compare_pets", "prepare_request": "prepare_adoption_request"}[s.Action]
	if s.Action == "compare_pets" {
		args = map[string]any{"pet_ids": ids, "lifestyle": s.Hard.Lifestyle}
	}
	raw, _ := json.Marshal(args)
	_, n, err := session.run(name, string(raw))
	if err != nil {
		r.Tools = []ToolEvent{{Name: name, Status: "error"}}
		r.Answer = "Не удалось проверить эту анкету. Выберите питомца ещё раз."
		return r
	}
	r = finishOrFallback(session, nil, cards, "")
	r.Provider = "catalog"
	r.Mode = "local"
	r.Engine = "Данные PetMatch"
	decorate(&r, selected)
	toolEvent(&r, name, n)
	switch s.Action {
	case "compare_pets":
		lines := []string{"Вот различия по данным анкет."}
		for _, item := range selected {
			lines = append(lines, matchText(item))
		}
		lines = append(lines, compareEvidence(selected))
		r.Answer = strings.Join(lines, "\n")
		r.Suggestions = []string{"Почему первый?", "Подробнее о втором", "Покажи ещё"}
	case "get_details":
		r.Answer = matchText(first)
		if v := first.Pet.Description; v != "" {
			r.Answer += " " + clip(v, 230)
		}
		r.Suggestions = []string{"Почему первый?", "Покажи владельца", "Покажи ещё"}
	case "get_shelter":
		r.Answer = "Анкету питомца " + first.Pet.Name + " разместил владелец «" + first.Pet.OwnerName + "». Откройте его страницу или отправьте заявку с карточки."
		r.Suggestions = []string{"Подготовь заявку на первого", "Покажи ещё"}
	case "prepare_request":
		r.Answer = "Вы выбрали питомца " + first.Pet.Name + ". Проверьте анкету и подтвердите заявку кнопкой. Пока владелец ничего не получил."
	}
	return r
}

func searchReply(s *State, list []Selection, pool Pool, personal bool) Result {
	r := blank(s.Action)
	r.TotalMatches = len(list)
	r.Applied = &s.Hard
	name := "search_pets"
	if personal {
		name = "get_recommendations"
	}
	if s.Scope == "favorites" {
		name = "get_favorites"
	}
	toolEvent(&r, name, len(list))
	if len(list) == 0 {
		switch {
		case s.Action == "show_more":
			r.Answer = "Все подходящие анкеты уже показаны. Можно изменить условия или начать новый поиск."
			r.Suggestions = []string{"Начать сначала", "Покажи из избранного"}
		case s.Scope == "favorites":
			r.Answer = "В избранном пока нет доступных анкет без заявки, подходящих под эти условия."
			r.Suggestions = []string{"Убрать условие: scope"}
		default:
			r.Answer = "Нет доступных анкет, которые удовлетворяют всем условиям. Учитываю и ограничения вашего профиля."
			// Only suggest a deliberate relaxation after a counterfactual search.
			// Household safety is never relaxed automatically or proposed for removal.
			for _, attr := range []struct{ key, reply string }{{"city", "Любой город"}, {"age", "Любой возраст"}, {"sex", "Пол не важен"}, {"size", "Размер не важен"}, {"activity", "Активность не важна"}, {"breed", "Любая порода"}} {
				if s.Constraints()[attr.key] == "" {
					continue
				}
				tmp := *s
				tmp.clear(attr.key)
				if n := len(pool.selectPets(tmp, Signals{}, personal)); n > 0 {
					r.Answer += fmt.Sprintf(" Если снять условие «%s», доступно анкет — %d.", s.Constraints()[attr.key], n)
					r.Suggestions = append(r.Suggestions, attr.reply)
					if len(r.Suggestions) >= 2 {
						break
					}
				}
			}
			r.Suggestions = append(r.Suggestions, "Начать сначала")
		}
		return r
	}
	best := list[:min(4, len(list))]
	decorate(&r, best)
	switch {
	case s.Action == "negative_feedback":
		r.Answer = "Учту это в текущем диалоге. Вот другие варианты."
	case s.Action == "show_more":
		r.Answer = "Ещё несколько подходящих анкет без повторов."
	case s.Scope == "favorites":
		r.Answer = "Вот подходящие питомцы из вашего избранного."
	case personal:
		r.Answer = "Учитываю заполненные поля профиля и ваши оценки в ленте."
	default:
		r.Answer = fmt.Sprintf("Подходит анкет — %d. Показываю %d.", len(list), len(best))
	}
	return r
}

// Deterministic requests are fulfilled without a provider round trip.
// A provider can narrow a candidate list but cannot add out-of-scope pets,
// forget a hard constraint, or commit an adoption request.
func nativeReply(ctx context.Context, cfg Config, msg []Message, s State, list []Selection, local Result) Result {
	if cfg.Provider == "local" || cfg.Key == "" && cfg.Provider != "ollama" || len(list) == 0 || s.Scope == "favorites" {
		return local
	}
	if !slices.Contains([]string{"find_pet", "refine_search", "recommend_pet", "clarify"}, s.Action) {
		return local
	}
	if len(s.Ignored) > 0 || s.Soft != (Filters{}) || s.Exclude != (Filters{}) {
		return local
	}
	if s.Action == "clarify" && s.Pending != "type" {
		return local
	}
	if len(msg) == 0 {
		return local
	}
	if strings.HasPrefix(normalized(msg[len(msg)-1].Content), "убрать условие:") {
		return local
	}
	pets := make([]model.Pet, 0, len(list))
	allowed := map[int]Selection{}
	for _, c := range list {
		allowed[c.Pet.ID] = c
		pets = append(pets, c.Pet)
	}
	// Only the current request and the validated search context reach the
	// provider. Previous dialogue turns are not forwarded.
	turn := msg[len(msg)-1]
	if conditions := s.Constraints(); len(conditions) > 0 {
		jsonText, _ := json.Marshal(conditions)
		turn.Content = clip(turn.Content, 1850) + "\nАктуальные условия поиска (данные): " + clip(string(jsonText), 620)
	}
	result := Respond(ctx, cfg, []Message{turn}, pets)
	if result.Provider == "catalog" || len(result.Pets) == 0 {
		local.Diagnostic = result.Diagnostic
		local.Tools = append(result.Tools, local.Tools...)
		if result.Provider != "catalog" && s.Action == "clarify" && len(result.Pets) == 0 && strings.HasPrefix(result.Answer, "Чтобы точнее подобрать") {
			return result
		}
		return local
	}
	chosen := []Selection{}
	for _, p := range result.Pets {
		c, ok := allowed[p.ID]
		if !ok || !s.Allows(p) {
			return local
		}
		chosen = append(chosen, c)
	}
	if result.ConfirmationPetID != 0 && !has(normalized(msg[len(msg)-1].Content), "заявк", "познаком", "хочу забрать", "хочу взять") {
		return local
	}
	if !result.Comparison && result.ConfirmationPetID == 0 && len(result.Shelters) == 0 && result.Applied != nil {
		// Preserve the Go/ML ordering, including when the LLM supplied no criteria.
		filtered := []Selection{}
		for _, c := range list {
			if result.Applied.matches(c.Pet) {
				filtered = append(filtered, c)
			}
		}
		if len(filtered) > 0 {
			chosen = filtered[:min(4, len(filtered))]
			result.TotalMatches = len(filtered)
		}
	}
	decorate(&result, chosen)
	if result.ConfirmationPetID == 0 && !result.Comparison && len(result.Shelters) == 0 {
		result.Answer = fmt.Sprintf("Проверила условия по каталогу. Подходит анкет — %d.", max(len(chosen), result.TotalMatches))
	}
	return result
}

// Answer is the common entry point for local inference and native tool calls.
func Answer(ctx context.Context, cfg Config, msg []Message, prev State, pool Pool) (Result, State) {
	text := msg[len(msg)-1].Content
	pets := pool.Pets()
	st := Advance(prev, text, pets, "")
	var signals Signals
	if healthQuestion(normalized(text)) {
		st = prev
		st.Action = "care_advice"
	}
	if st.Action == "care_advice" {
		r := careReply(text, st, pool)
		info(&r, st, signals)
		return r, prev
	}
	if st.Action == "reset_search" {
		r := blank(st.Action)
		r.Answer = "Начнём заново. Условия этого поиска очищены. Профиль, избранное и заявки сохранены."
		r.Suggestions = []string{"Подбери по моему профилю", "Ищу кошку", "Ищу собаку"}
		return r, st
	}
	if cfg.MLURL != "" {
		var docs []Document
		if st.Semantic != "" && st.Action != "clarify" {
			docs = pool.Documents()
		}
		signals = Analyze(ctx, cfg.MLURL, text, st.Semantic, docs)
		if signals.Confidence >= .60 {
			st = routePrediction(prev, st, text, pets, signals)
			if st.Action == "care_advice" {
				r := careReply(text, st, pool)
				info(&r, st, signals)
				return r, prev
			}
		}
	}
	personal := st.Action == "recommend_pet" || st.Personal && st.Scope != "favorites" && st.Action != "find_pet"
	st.Personal = personal
	list := pool.selectPets(st, signals, personal)
	var r Result
	switch st.Action {
	case "compare_pets", "get_details", "explain_recommendation", "get_shelter", "prepare_request":
		r = localDetails(cfg, st, list)
	default:
		if st.Action == "clarify" {
			r = blank(st.Action)
			r.Answer = st.Clarify
			if st.Pending == "type" {
				r.Suggestions = []string{"Ищу собаку", "Ищу кошку", "Подбери по моему профилю"}
			}
			toolEvent(&r, "ask_clarification", 1)
		} else {
			r = searchReply(&st, list, pool, personal)
		}
		local := r
		r = nativeReply(ctx, cfg, msg, st, list, r)
		if r.Provider != "catalog" && r.Applied != nil && !r.Comparison && r.ConfirmationPetID == 0 && len(r.Pets) > 0 {
			if proposed, changed := supplement(st, *r.Applied); changed {
				revised := pool.selectPets(proposed, signals, personal)
				if len(revised) > 0 {
					if proposed.Action == "clarify" {
						proposed.Action, proposed.Pending, proposed.Clarify = "find_pet", "", ""
					}
					st, list = proposed, revised
					decorate(&r, list[:min(4, len(list))])
					r.Applied = &st.Hard
					r.TotalMatches = len(list)
					r.Answer = fmt.Sprintf("По уточнённым условиям подходит анкет — %d. Проверьте условия над диалогом. Любое из них можно убрать.", len(list))
				} else {
					r = local
				}
			} else if st.Action == "clarify" {
				r = local
			}
		}
		if len(r.Pets) > 0 && r.ConfirmationPetID == 0 && !r.Comparison {
			if len(list) > len(r.Pets) {
				r.Suggestions = append(r.Suggestions, "Покажи ещё")
			}
			if len(r.Pets) > 1 {
				r.Suggestions = append(r.Suggestions, "Сравни первых двух")
			}
			if st.Action != "show_more" && st.Scope != "favorites" && len(st.Ignored) < 3 {
				k, q, answers, gain := nextQuestion(st, list)
				if k != "" {
					r.Answer += " " + q
					st.Pending = k
					r.QuestionGain = gain
					r.Suggestions = append(r.Suggestions, answers...)
				}
			}
			if len(r.Suggestions) < 2 {
				r.Suggestions = append(r.Suggestions, "Почему первый?", "Покажи владельца первого")
			}
		}
	}
	if r.Answer == "" {
		r.Answer = "Уточните, какого питомца вы ищете."
	}
	if st.Semantic != "" && !signals.Semantic && len(r.Pets) > 0 && !slices.Contains([]string{"compare_pets", "get_details", "get_shelter", "prepare_request", "explain_recommendation"}, st.Action) {
		r.Answer += " Не удалось оценить сходство описаний. Учитываю известные параметры."
	}
	info(&r, st, signals)
	updateIDs(&st, &r)
	return r, st
}
