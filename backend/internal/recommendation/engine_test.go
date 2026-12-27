package recommendation

import (
	"encoding/json"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/tkachevamaria/petmatch/backend/internal/model"
)

func pet(id int, kind string) model.Pet {
	return model.Pet{ID: id, OwnerID: 100, Name: "Питомец", Type: kind, Age: 2,
		Breed: "Беспородный", Status: "available", Photos: []string{},
		Details: model.PetDetails{Sex: "male", Size: "small", Activity: "low", Children: "yes", Cats: "yes", Dogs: "yes", Housing: "Квартира", Location: "Москва"},
	}
}

func find(t *testing.T, r Result, id int) Item {
	t.Helper()
	for _, p := range r.Items {
		if p.ID == id {
			return p
		}
	}
	t.Fatalf("pet %d missing from %+v", id, r)
	return Item{}
}

func position(r Result, id int) int {
	for i, p := range r.Items {
		if p.ID == id {
			return i
		}
	}
	return -1
}

func TestColdStartIsHonestDiverseAndDeterministic(t *testing.T) {
	in := Input{UserID: 1, Candidates: []model.Pet{pet(4, "rabbit"), pet(2, "dog"), pet(1, "dog"), pet(3, "cat")}}
	a, b := Recommend(in), Recommend(in)
	if !reflect.DeepEqual(a, b) {
		t.Fatal("ranking changes on identical input")
	}
	if a.Summary.Mode != "discovery" || a.Summary.ProfileSignals != 0 || a.Summary.Collaborative {
		t.Fatalf("unfounded personalization: %+v", a.Summary)
	}
	if len(a.Items) != 4 || a.Items[0].ID != 1 || a.Items[1].Type == "dog" {
		t.Fatalf("no deterministic diverse start: %+v", a.Items)
	}
	for _, item := range a.Items {
		if item.Recommendation.Compatibility != nil || item.Recommendation.RankScore != 40 {
			t.Fatal("cold start invented compatibility")
		}
		if !strings.Contains(strings.Join(item.Recommendation.Reasons, " "), "недостаточно") {
			t.Fatal("cold start is not disclosed")
		}
	}
}

func TestEligibilityAndDeduplication(t *testing.T) {
	liked, skipped, own, adopted := pet(1, "cat"), pet(2, "dog"), pet(3, "cat"), pet(4, "cat")
	own.OwnerID = 9
	adopted.Status = "adopted"
	in := Input{UserID: 9, Candidates: []model.Pet{liked, skipped, own, adopted, pet(5, "rabbit"), pet(5, "rabbit")}, History: []HistoryItem{{liked, false}, {liked, true}, {skipped, false}, {own, true}}}
	r := Recommend(in)
	if len(r.Items) != 1 || r.Items[0].ID != 5 {
		t.Fatalf("eligibility failed: %+v", r.Items)
	}
	if r.Summary.Likes != 1 || r.Summary.Skips != 1 {
		t.Fatalf("history double counted: %+v", r.Summary)
	}
}

func TestLikeLearnsAndSkipIsWeak(t *testing.T) {
	in := Input{UserID: 1, Candidates: []model.Pet{pet(3, "dog"), pet(4, "cat")}}
	baseline := Recommend(in)
	in.History = []HistoryItem{{pet(2, "cat"), true}}
	liked := Recommend(in)
	if liked.Items[0].ID != 4 || liked.Summary.Mode != "personalized" {
		t.Fatalf("like did not personalize: %+v", liked)
	}
	if !strings.Contains(strings.Join(find(t, liked, 4).Recommendation.Reasons, " "), "лайк") {
		t.Fatal("no explanation of learned preference")
	}
	in.History = []HistoryItem{{pet(2, "cat"), false}}
	skipped := Recommend(in)
	if len(skipped.Items) != 2 || skipped.Items[0].ID != 3 {
		t.Fatal("skip should change rank but preserve other cats")
	}
	base := find(t, baseline, 4).Recommendation.RankScore
	up := find(t, liked, 4).Recommendation.RankScore - base
	down := base - find(t, skipped, 4).Recommendation.RankScore
	if up <= 0 || down <= 0 || down >= up {
		t.Fatalf("skip isn't weaker: like=%d skip=%d", up, down)
	}
}

func TestAllCategoriesRespectStrictTypeAndAllowSoftChanges(t *testing.T) {
	for categoryID, label := range model.PetCategoryLabels {
		t.Run(categoryID, func(t *testing.T) {
			alternative := "cat"
			if categoryID == "cat" {
				alternative = "dog"
			}
			in := Input{UserID: 1, Profile: map[string]string{"preferred_type": label}, Candidates: []model.Pet{pet(1001, alternative), pet(1002, categoryID)}}
			for id := 1; id <= 30; id++ {
				in.History = append(in.History, HistoryItem{pet(id, alternative), true})
			}
			r := Recommend(in)
			if len(r.Items) != 2 || r.Items[0].Type != alternative {
				t.Fatalf("soft preference for %s ignored a long history of %s", categoryID, alternative)
			}
			in.StrictType = true
			r = Recommend(in)
			if len(r.Items) != 1 || r.Items[0].Type != categoryID {
				t.Fatal("strict preference was overridden")
			}
		})
	}
	in := Input{UserID: 1, Preferences: model.Preferences{PreferredType: "dog"}, Profile: map[string]string{"preferred_type": "Кошка"}, Candidates: []model.Pet{pet(3, "cat"), pet(4, "dog")}}
	if Recommend(in).Items[0].Type != "dog" {
		t.Fatal("saved preferences should precede legacy profile preference")
	}
}

func TestSoftSexPreferenceReactsOnlyAfterSustainedFeedback(t *testing.T) {
	female := pet(501, "cat")
	female.Details.Sex = "female"
	in := Input{UserID: 1, Profile: map[string]string{"preferred_sex": "Девочка"}, Candidates: []model.Pet{pet(500, "cat"), female}}
	if Recommend(in).Items[0].ID != 501 {
		t.Fatal("profile ignored without history")
	}
	for id := 1; id <= 100; id++ {
		in.History = append(in.History, HistoryItem{pet(id, "cat"), true})
	}
	if Recommend(in).Items[0].ID != 500 {
		t.Fatal("consistent choices should adjust soft preferences")
	}
}

func TestSafetyConflictsExcludedAndUnknownWarned(t *testing.T) {
	for _, field := range []string{"children", "cats", "dogs"} {
		t.Run(field, func(t *testing.T) {
			profile := map[string]string{}
			no, unknown, yes := pet(2, "cat"), pet(3, "cat"), pet(4, "cat")
			switch field {
			case "children":
				profile["children"] = "Есть"
				no.Details.Children = "no"
				unknown.Details.Children = ""
			case "cats":
				profile["other_pets"] = "Есть кошка"
				no.Details.Cats = "no"
				unknown.Details.Cats = "unknown"
			case "dogs":
				profile["other_pets"] = "Есть собака"
				no.Details.Dogs = "no"
				unknown.Details.Dogs = ""
			}
			r := Recommend(Input{UserID: 1, Profile: profile, Candidates: []model.Pet{no, unknown, yes}})
			if position(r, 2) >= 0 || position(r, 3) < 0 || position(r, 4) < 0 {
				t.Fatalf("wrong safety behavior: %+v", r.Items)
			}
			u := find(t, r, 3).Recommendation
			if len(u.Warnings) == 0 || u.Compatibility == nil || u.Compatibility.Score != nil {
				t.Fatal("unknown asserted as safe")
			}
		})
	}
}

func TestNegativeHouseholdTextIsNotPositiveEvidence(t *testing.T) {
	for _, text := range []string{"Нет кошек", "Кошки нет", "Без собак", "не хочу собаку", "нет", "none", "коттедж"} {
		p := parseProfile(Input{Profile: map[string]string{"other_pets": text}})
		if p.lifestyle.Cats || p.lifestyle.Dogs {
			t.Fatalf("false household animal from %q", text)
		}
	}
	p := parseProfile(Input{Profile: map[string]string{"other_pets": "Есть кошка; собак нет"}})
	if !p.lifestyle.Cats || p.lifestyle.Dogs {
		t.Fatalf("mixed clauses misread: %+v", p)
	}
}

func TestProfileBoundariesDoNotInventTimeOrMaturity(t *testing.T) {
	p := parseProfile(Input{Profile: map[string]string{"time_alone": "4–8 часов", "walk_time": "1–2 часа", "preferred_age": "1–3 года"}})
	if p.lifestyle.AloneHours == nil || *p.lifestyle.AloneHours != 8 || p.lifestyle.WalkMinutes == nil || *p.lifestyle.WalkMinutes != 60 || p.minMonths != 12 || p.maxMonths != 47 {
		t.Fatalf("wrong conservative interval mapping: %+v", p)
	}
	p = parseProfile(Input{Profile: map[string]string{"time_alone": "Более 8 часов", "walk_time": "До часа в день", "preferred_age": "Взрослый"}})
	if p.lifestyle.AloneHours != nil || p.lifestyle.WalkMinutes != nil || p.ageRequested || len(p.warnings) != 3 {
		t.Fatalf("invented precise value: %+v", p)
	}
}

func TestExactAgeAndCityAreUsed(t *testing.T) {
	matching := pet(3, "cat")
	matching.Age = 0
	matching.Details.AgeMonths = 8
	older := pet(4, "cat")
	unknown := pet(5, "cat")
	unknown.Age = 0
	unknown.Details.AgeMonths = 0
	in := Input{UserID: 1, Location: "Москва", Profile: map[string]string{"preferred_age": "До года"}, Candidates: []model.Pet{older, unknown, matching}}
	r := Recommend(in)
	if r.Items[0].ID != 3 || !strings.Contains(strings.Join(find(t, r, 5).Recommendation.Warnings, " "), "возраст") {
		t.Fatal("unknown age treated as newborn or age preference ignored")
	}
	in = Input{UserID: 1, Preferences: model.Preferences{PreferredLocation: "Казань", MinAge: 2, MaxAge: 2}, Candidates: []model.Pet{older, matching}}
	older.Details.Location = "Казань"
	older.Details.AgeMonths = 11
	in.Candidates[0] = older
	if Recommend(in).Items[0].ID != 4 {
		t.Fatal("explicit city or age range ignored")
	}
}

func TestCompatibilityReusesFactsAndCoverage(t *testing.T) {
	known, unknown := pet(2, "dog"), pet(3, "dog")
	known.Details.Alone = "До 4 часов"
	known.Details.Walks = "90 минут в день"
	unknown.Details.Alone = "Спокойный"
	unknown.Details.Walks = "2 раза в день"
	in := Input{UserID: 1, Profile: map[string]string{"time_alone": "2–4 часа", "walk_time": "1–2 часа"}, Candidates: []model.Pet{known, unknown}}
	r := Recommend(in)
	k, u := find(t, r, 2).Recommendation.Compatibility, find(t, r, 3).Recommendation.Compatibility
	if k == nil || u == nil || k.Coverage != 100 || u.Coverage != 0 || u.Score != nil {
		t.Fatalf("bad facts/coverage: %+v %+v", k, u)
	}
	if k.Factors[1].Status != "conflict" {
		t.Fatal("insufficient walking time marked suitable")
	}
}

func TestSimilarityNeverRewardsMissingOrInvalidData(t *testing.T) {
	a, b := model.Pet{Type: "cat"}, model.Pet{Type: "cat"}
	if math.Abs(similarity(a, b)-.45) > 1e-10 {
		t.Fatal("unknown values rewarded")
	}
	a.Details.Size = "unknown"
	b.Details.Size = "unknown"
	a.Breed = "Неизвестно"
	b.Breed = "Неизвестно"
	if math.Abs(similarity(a, b)-.45) > 1e-10 {
		t.Fatal("placeholder values rewarded")
	}
	if similarity(pet(1, "cat"), pet(2, "dog")) != 0 {
		t.Fatal("cross-species traits should not imply similarity")
	}
}

func TestCollaborativeThresholdsDedupAndNoPrivateLeak(t *testing.T) {
	in := Input{UserID: 1, Candidates: []model.Pet{pet(3, "dog"), pet(4, "dog")}, History: []HistoryItem{{pet(1, "cat"), true}, {pet(2, "cat"), true}}}
	for _, uid := range []int{20, 21} {
		for _, pid := range []int{1, 2, 4} {
			in.Community = append(in.Community, Feedback{uid, pid, true})
		}
	}
	// Duplicated rows for one user cannot satisfy the third-neighbor threshold.
	in.Community = append(in.Community, in.Community...)
	if Recommend(in).Summary.Collaborative {
		t.Fatal("two neighbors falsely count as three")
	}
	for _, pid := range []int{1, 2, 4} {
		in.Community = append(in.Community, Feedback{22, pid, true})
	}
	r := Recommend(in)
	if !r.Summary.Collaborative || r.Summary.Mode != "hybrid" || r.Items[0].ID != 4 {
		t.Fatalf("valid collaborative support ignored: %+v", r)
	}
	if find(t, r, 4).Recommendation.RankScore-find(t, r, 3).Recommendation.RankScore != 2 {
		t.Fatal("three supporters provide half of the 4-point early bonus")
	}
	data, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"user_id", "UserID", "Community", "neighbor_ids", "password", "email"} {
		if strings.Contains(string(data), s) {
			t.Fatalf("private/internal field %q leaked", s)
		}
	}
}

func TestCollaborativeRequiresTwoCommonLikesAndCannotUseSelf(t *testing.T) {
	likes := []model.Pet{pet(1, "cat"), pet(2, "cat")}
	feedback := []Feedback{}
	for _, uid := range []int{1, 20, 21, 22} {
		feedback = append(feedback, Feedback{uid, 1, true}, Feedback{uid, 4, true}, Feedback{uid, 2, false})
	}
	if len(collaborativeScores(1, likes, feedback)) != 0 {
		t.Fatal("one shared like or false feedback activated community score")
	}
}

func TestRankingDoesNotMutateSnapshotAndScoresAreBounded(t *testing.T) {
	in := Input{UserID: 1, Profile: map[string]string{"preferred_type": "Кошка", "housing": "Квартира", "activity": "Спокойная", "children": "Есть"}, Candidates: []model.Pet{pet(1, "cat"), pet(2, "dog"), pet(3, "rabbit")}}
	before, _ := json.Marshal(in)
	r := Recommend(in)
	after, _ := json.Marshal(in)
	if string(before) != string(after) {
		t.Fatal("input snapshot mutated")
	}
	for _, p := range r.Items {
		if p.Recommendation.RankScore < 0 || p.Recommendation.RankScore > 100 || p.Recommendation.Reasons == nil || p.Recommendation.Warnings == nil {
			t.Fatal("invalid explanation contract")
		}
	}
}

func TestDiversityDoesNotOverrideExplicitCategory(t *testing.T) {
	in := Input{UserID: 1, Profile: map[string]string{"preferred_type": "Собака"}, Candidates: []model.Pet{pet(1, "dog"), pet(2, "dog"), pet(3, "dog"), pet(4, "cat"), pet(5, "rabbit")}}
	r := Recommend(in)
	for i := 0; i < 3; i++ {
		if r.Items[i].Type != "dog" {
			t.Fatal("diversity overrode chosen category")
		}
	}
}
