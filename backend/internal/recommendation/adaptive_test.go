package recommendation

import (
	"fmt"
	"math"
	"reflect"
	"testing"
	"time"

	"github.com/tkachevamaria/petmatch/backend/internal/model"
)

func TestFreshInterestsOvertakeAnOldHabit(t *testing.T) {
	now := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	in := Input{UserID: 1, Now: now, Candidates: []model.Pet{pet(501, "dog"), pet(502, "cat")}}
	for id := 1; id <= 20; id++ {
		in.Events = append(in.Events, Event{Pet: pet(id, "dog"), Kind: "like", At: now.Add(-15 * time.Minute)})
	}
	for id := 21; id <= 25; id++ {
		in.Events = append(in.Events, Event{Pet: pet(id, "cat"), Kind: "like", At: now.Add(-time.Minute)})
	}
	current := Recommend(in)
	d, c := find(t, current, 501).Recommendation.Components, find(t, current, 502).Recommendation.Components
	if d["long"] <= c["long"] || d["recent"] >= c["recent"] {
		t.Fatalf("long and recent interests conflated: dogs=%v cats=%v", d, c)
	}
	for i := 0; i < 20; i++ {
		in.Events[i].At = now.Add(-56 * 24 * time.Hour)
	}
	aged := Recommend(in)
	if aged.Items[0].ID != 502 || find(t, aged, 501).Recommendation.RankScore >= find(t, current, 501).Recommendation.RankScore {
		t.Fatal("old likes failed to decay")
	}
	if math.Abs(decay(now, now.Add(-14*24*time.Hour), 14*24*time.Hour)-.5) > 1e-10 {
		t.Fatal("half-life must be 14 days")
	}
	in.Now = now.Add(365 * 24 * time.Hour)
	gone := Recommend(in)
	if gone.Summary.Mode != "discovery" || len(gone.Items) != 2 {
		t.Fatal("stale history still determines interests")
	}
}

func TestRepeatedSkipsAndTargetedReasons(t *testing.T) {
	small, large := pet(501, "dog"), pet(502, "dog")
	small.Breed = "Корги"
	large.Breed = "Лабрадор-метис"
	large.Details.Size = "large"
	in := Input{UserID: 1, Profile: map[string]string{"preferred_size": "Небольшой"}, Candidates: []model.Pet{large, small}}
	if Recommend(in).Items[0].ID != small.ID {
		t.Fatal("cold profile ignored")
	}
	for id := 1; id <= 8; id++ {
		disliked := small
		disliked.ID = id
		in.Events = append(in.Events, Event{Pet: disliked, Kind: "skip", Reason: "size"})
		if id == 1 && Recommend(in).Items[0].ID != small.ID {
			t.Fatal("one skip overruled preference")
		}
	}
	result := Recommend(in)
	if len(result.Items) != 2 || result.Items[0].ID != large.ID {
		t.Fatalf("repeated size corrections failed: %+v", result)
	}
	if len(result.Summary.Interests) != 1 || result.Summary.Interests[0].Dimension != "size" || result.Summary.Interests[0].Percent != 10 {
		t.Fatalf("size dislike contaminated unrelated interests: %v", result.Summary.Interests)
	}
	// Same breed and activity in a different city must not be punished for distance.
	spb := small
	spb.ID = 6
	spb.Details.Location = "Санкт-Петербург"
	far := large
	far.Details.Location = spb.Details.Location
	in = Input{UserID: 1, Candidates: []model.Pet{small, far, pet(503, "fish")}, Events: []Event{{Pet: spb, Kind: "skip", Reason: "distance"}}}
	r := Recommend(in)
	if find(t, r, 501).Recommendation.RankScore != find(t, r, 503).Recommendation.RankScore || find(t, r, 502).Recommendation.RankScore >= 40 {
		t.Fatal("distance feedback should affect only the declined city")
	}
	in.Events[0].Reason = ""
	one := find(t, Recommend(in), 501).Recommendation.RankScore
	for id := 7; id <= 13; id++ {
		spb.ID = id
		in.Events = append(in.Events, Event{Pet: spb, Kind: "skip"})
	}
	if find(t, Recommend(in), 501).Recommendation.RankScore >= one {
		t.Fatal("repeated generic skips did not strengthen penalty")
	}
}

func TestSignalsDeduplicateAndRespectStrength(t *testing.T) {
	prior := pet(4, "cat")
	in := Input{UserID: 1, Candidates: []model.Pet{prior, pet(51, "dog"), pet(52, "cat")}}
	previous := 40
	for _, kind := range []string{"view", "favorite", "like"} {
		event := Event{Pet: prior, Kind: kind}
		in.Events = append(in.Events, event, event)
		result := Recommend(in)
		if (position(result, 4) >= 0) != (kind == "view") {
			t.Errorf("unexpected availability after %s", kind)
		}
		score := find(t, result, 52).Recommendation.RankScore
		if score <= previous {
			t.Fatalf("no gain after %s: %d -> %d", kind, previous, score)
		}
		previous = score
		in2 := in
		in2.Events = []Event{event}
		if !reflect.DeepEqual(result, Recommend(in2)) {
			t.Fatalf("duplicate signal for %s", kind)
		}
	}
}

func TestSingleCardMMRAndExploration(t *testing.T) {
	dog, cat := pet(1, "dog"), pet(2, "cat")
	in := Input{UserID: 1, Candidates: []model.Pet{cat, dog}, OnlyFirst: true}
	if Recommend(in).Items[0].ID != dog.ID {
		t.Fatal("cold tie-break")
	}
	in.Recent = []model.Pet{pet(9, "dog")}
	in.ImpressionCount = 1
	if Recommend(in).Items[0].ID != cat.ID {
		t.Fatal("prior impressions not used for first item")
	}
	// A soft city match leaves an alternative outside normal MMR's close
	// window but inside exploration's wider band. Missing location is unknown.
	in.Location = "Москва"
	in.Candidates[0].Details.Location = ""
	if Recommend(in).Items[0].ID != dog.ID {
		t.Fatal("ordinary diversity pushed a lower candidate too far")
	}
	for slot := 1; slot <= 20; slot++ {
		in.ImpressionCount = slot - 1
		item := Recommend(in).Items[0]
		want := slot == 6 || slot == 13 || slot == 20
		if item.Recommendation.Exploration != want || (item.ID == cat.ID) != want {
			t.Fatalf("exploration at slot %d: %+v", slot, item)
		}
	}
	in.Profile = map[string]string{"children": "Есть"}
	in.Candidates[0].Details.Children = "no"
	if r := Recommend(in); len(r.Items) != 1 || r.Items[0].ID != dog.ID {
		t.Fatal("exploration skipped safety rule")
	}
	in.Profile = map[string]string{"preferred_type": "Собака", "strict_type": "yes"}
	if Eligible(in)(cat) || !Eligible(in)(dog) {
		t.Fatal("eligibility predicate diverged")
	}
}

func TestNextAndPagedFirstChoicesAgree(t *testing.T) {
	in := Input{UserID: 1, Now: time.Date(2026, 5, 5, 10, 0, 0, 0, time.UTC), Location: "Москва", Recent: []model.Pet{pet(999, "cat")}}
	for id := 190; id > 0; id-- {
		p := pet(id, []string{"cat", "dog", "bird", "rabbit"}[id%4])
		p.OwnerID = 10 + id%3
		p.Age = id % 9
		if id%5 == 0 {
			p.Details.Location = "Казань"
		}
		in.Candidates = append(in.Candidates, p)
	}
	for _, n := range []int{1, 5, 12, 17, 19} {
		in.ImpressionCount = n
		in.OnlyFirst = true
		one := Recommend(in)
		in.OnlyFirst = false
		all := Recommend(in)
		if len(one.Items) != 190 || len(all.Items) != 190 || !reflect.DeepEqual(one.Items[0], all.Items[0]) {
			t.Fatalf("first card differs at %d impressions", n)
		}
		seen := map[int]bool{}
		for _, item := range all.Items {
			if seen[item.ID] {
				t.Fatal("duplicate")
			}
			seen[item.ID] = true
		}
	}
}

// Benchmarked independently of HTTP/SQL and photo loading.
func BenchmarkNextRanking(b *testing.B) {
	for _, size := range []int{100, 1000, 10000} {
		b.Run(fmt.Sprintf("%d", size), func(b *testing.B) {
			in := Input{UserID: 1, OnlyFirst: true, Profile: map[string]string{"preferred_type": "Кошка", "activity": "Спокойная"}, Recent: []model.Pet{pet(99999, "dog")}}
			for i := 1; i <= size; i++ {
				in.Candidates = append(in.Candidates, pet(i, []string{"cat", "dog", "rabbit"}[i%3]))
			}
			for i := 1; i <= 100; i++ {
				in.Events = append(in.Events, Event{Pet: pet(i+size, "cat"), Kind: "like"})
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if len(Recommend(in).Items) != size {
					b.Fatal("count")
				}
			}
		})
	}
}
