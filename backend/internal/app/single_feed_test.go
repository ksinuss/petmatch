package app_test

import "testing"

// TestSingleFeedProfileThenLikeAndDislikeRanking follows the actual sequence
// consumed by the one-card UI. Its small artificial catalog checks behavior,
// not recommender accuracy on real adoption outcomes.
func TestSingleFeedProfileThenLikeAndDislikeRanking(t *testing.T) {
	h := newServer(t)
	owner := newClient(t, h)
	owner.register("single-feed-owner@test.ru", "Приют", "shelter")
	dog := recommendationPet(t, owner, "Собака первая в каталоге", "dog", nil)
	calm := map[string]any{"size": "small", "activity": "low", "sex": "female"}
	active := map[string]any{"size": "large", "activity": "high", "sex": "male"}
	firstCat := recommendationPet(t, owner, "Спокойная кошка для оценки", "cat", calm)
	differentCat := recommendationPet(t, owner, "Активный крупный кот", "cat", active)
	similarCat := recommendationPet(t, owner, "Другая спокойная кошка", "cat", calm)

	for _, scenario := range []struct {
		name string
		like bool
		want int
	}{
		{"like", true, similarCat},
		{"dislike", false, differentCat},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			user := newClient(t, h)
			user.register("single-feed-"+scenario.name+"@test.ru", "Анна", "user")
			if code, body, _ := user.do("PUT", "/me/details", map[string]string{"preferred_type": "Кошка"}); code != 200 {
				t.Fatalf("save profile: %d %v", code, body)
			}
			before, _, _ := recommendationGet(t, user, "")
			if len(before) != 4 || num(before[0], "id") != firstCat || num(before[3], "id") != dog {
				t.Fatalf("profile must prioritize cats before the older dog: %v", before)
			}
			if code, body, _ := user.do("POST", "/swipes", map[string]any{"pet_id": firstCat, "is_like": scenario.like}); code != 200 {
				t.Fatalf("save feedback: %d %v", code, body)
			}
			after, summary, _ := recommendationGet(t, user, "")
			if len(after) != 3 || num(after[0], "id") != scenario.want || recommendationIndex(after, firstCat) != -1 {
				t.Fatalf("next card must use the newly persisted %s: %v", scenario.name, after)
			}
			if num(after[2], "id") != dog {
				t.Fatalf("feedback must retain explicit cat preference: %v", after)
			}
			likes, skips := 0, 1
			if scenario.like {
				likes, skips = 1, 0
			}
			if num(summary, "likes") != likes || num(summary, "skips") != skips {
				t.Fatalf("wrong history after vote: %v", summary)
			}
			_, _, applications := user.do("GET", "/adoption-requests", nil)
			if len(applications) != likes {
				t.Fatalf("only a like creates an application: %v", applications)
			}
		})
	}
}
