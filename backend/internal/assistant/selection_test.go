package assistant

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/tkachevamaria/petmatch/backend/internal/model"
)

func selectionPool() Pool {
	pool := Pool{}
	for _, p := range fixtures() {
		p.Status = "available"
		pool.Entries = append(pool.Entries, Candidate{Pet: p, Base: 50})
	}
	return pool
}

func TestSemanticScoresCannotOverrideHardFilters(t *testing.T) {
	pool := selectionPool()
	pool.Household.Children = true
	for i := range pool.Entries {
		pool.Entries[i].Pet.Details.Children = "yes"
	}
	// The first two contacts are safe. Other attractive cards are a dog,
	// a kitten without a verified child match and an unavailable cat.
	pool.Entries[3].Pet.Details.Children = "unknown"
	gone := pool.Entries[0]
	gone.Pet.ID, gone.Pet.Status = 5, "adopted"
	pool.Entries = append(pool.Entries, gone)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"intent":"find_pet","model":"test","confidence":0.95,"scores":{"1":0.1,"2":0.9,"3":1,"4":1,"5":1,"999":1},"semantic":true,"semantic_model":"lsa"}`)
	}))
	defer srv.Close()
	r, st := Answer(context.Background(), Config{Provider: "local", MLURL: srv.URL}, msg("Ищу ласковую кошку"), State{}, pool)
	if st.Hard.Filters.Type != "cat" || r.SemanticModel != "lsa" || r.TotalMatches != 2 || !slices.Equal(st.Last, []int{2, 1}) {
		t.Fatalf("semantic matching changed eligibility or failed to reorder: %+v", r)
	}
	if !strings.Contains(strings.Join(r.Reasons[2], " "), "по смыслу") ||
		strings.Contains(strings.Join(r.Reasons[1], " "), "по смыслу") {
		t.Fatalf("semantic reasons not grounded in scores: %v", r.Reasons)
	}
}

func TestSelectionHonorsScopeHistoryAndFeedDiversity(t *testing.T) {
	pool := selectionPool()
	pool.Entries[0].Base = 20
	pool.Entries[1].Base = 95
	pool.Entries[2].Saved = true
	pool.Entries[3].Skipped = true
	if got := pool.selectPets(State{}, Signals{Semantic: false, Scores: map[int]float64{2: 1}}, true); len(got) != 2 || got[0].Pet.ID != 1 || got[1].Pet.ID != 2 {
		t.Fatalf("no new evidence should preserve the diverse feed order: %+v", got)
	}
	sig := Signals{Semantic: true, Scores: map[int]float64{1: 1, 2: .7, 3: 1, 4: 1}}
	if got := pool.selectPets(State{Scope: "favorites"}, sig, false); len(got) != 1 || got[0].Pet.ID != 3 {
		t.Fatalf("favorites scope lost: %+v", got)
	}
	s := State{Action: "show_more", Shown: []int{2}, ExcludedIDs: []int{1}}
	if got := pool.selectPets(s, sig, true); len(got) != 0 {
		t.Fatalf("repeated, skipped or excluded cards resurfaced: %+v", got)
	}
}

func TestSoftPreferenceReranksWithoutExcludingCandidates(t *testing.T) {
	pool := selectionPool()
	pool.Entries[1].Reasons = []string{"Подходит для квартиры.", "Подходит для квартиры."}
	pool.Entries[1].Warnings = []string{"Уточните уход."}
	s := State{Hard: SearchInput{Filters: Filters{Type: "cat"}}, Soft: Filters{Activity: "low", MinAgeMonths: intPtr(12)}}
	got := pool.selectPets(s, Signals{}, false)
	// 35 units of feed score plus 15 units of preference fit.
	if len(got) != 3 || got[0].Pet.ID != 2 || got[0].Score != 65 || got[1].Score != 35 || got[2].Score != 35 {
		t.Fatalf("soft wishes should only affect rank: %+v", got)
	}
	reasons, caveats := strings.Join(got[0].Why, " "), strings.Join(got[1].Caveats, " ")
	if !strings.Contains(reasons, "уровень активности") || !strings.Contains(reasons, "возраст") ||
		strings.Count(reasons, "Подходит для квартиры.") != 1 || !slices.Contains(got[0].Caveats, "Уточните уход.") ||
		!strings.Contains(caveats, "возраст") || !strings.Contains(caveats, "уровень активности") {
		t.Fatalf("incorrect explanations: %+v", got)
	}
}

func TestSoftPreferenceUsesExactCategoryCodes(t *testing.T) {
	p := model.Pet{Breed: "Британская короткошёрстная", Details: model.PetDetails{Sex: "female", Vaccinated: "unknown"}}
	score, n, yes, no := softFit(p, Filters{Sex: "male", Vaccinated: "no", Breed: "британская"})
	if n != 3 || score != 100.0/3 || !slices.Equal(yes, []string{"порода"}) || !slices.Equal(no, []string{"пол", "прививки"}) {
		t.Fatalf("enum substrings are not matches: got %.2f of %d, yes=%v no=%v", score, n, yes, no)
	}
}

func TestQuestionGainMissingValuesAndWaivers(t *testing.T) {
	pool := Pool{}
	for i, a := range []string{"low", "medium", "high", "low", "medium", "high"} {
		p := model.Pet{ID: i + 1, Type: "cat", Status: "available", Age: 2}
		p.Details.Activity = a
		p.Details.Sex = []string{"male", "female"}[i%2]
		p.Details.Size = []string{"small", "medium", "large", "", "unknown", ""}[i]
		pool.Entries = append(pool.Entries, Candidate{Pet: p})
	}
	// Three balanced activities give log2(3), sex gives 1, size gives
	// log2(3)/2 after discounting three missing values. Age is constant.
	r, st := Answer(context.Background(), Config{}, msg("Ищу кошку"), State{}, pool)
	if st.Pending != "activity" || r.QuestionGain != 1.585 || !slices.Contains(r.Suggestions, "Неважно") {
		t.Fatalf("wrong first question: %+v %+v", st, r)
	}
	r, st = Answer(context.Background(), Config{}, msg("Неважно"), st, pool)
	if !slices.Contains(st.Ignored, "activity") || st.Pending != "sex" || r.QuestionGain != 1 {
		t.Fatalf("waived question repeated or missing values over-weighted: %+v %+v", st, r)
	}
	st.Soft.Sex = "male"
	list := pool.selectPets(st, Signals{}, false)
	key, _, opts, gain := nextQuestion(st, list)
	if key != "size" || gain != .792 || len(opts) != 4 {
		t.Fatalf("known preference asked again, or wrong gain: %q, %v, %v", key, opts, gain)
	}
	st.Hard.Filters.Size = "small"
	if key, _, _, gain := nextQuestion(st, list); key != "" || gain != 0 {
		t.Fatalf("no unresolved informative attribute should remain: %q", key)
	}
	if key, _, _, gain := nextQuestion(State{}, list[:4]); key != "" || gain != 0 {
		t.Fatal("a short result set should not require an extra question")
	}
}
