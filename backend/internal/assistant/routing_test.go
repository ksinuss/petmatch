package assistant

import (
	"context"
	"slices"
	"testing"
)

func TestHomeAndChosenAnimal(t *testing.T) {
	s := Advance(State{}, "Нужна кошка, дома есть собака и двое детей", nil, "")
	f := s.Hard.Filters
	if s.Action != "find_pet" || f.Type != "cat" || !f.Dogs || !(f.Children || s.Hard.Lifestyle.Children) {
		t.Fatalf("home vs request: %v", s.Constraints())
	}
}

func TestFollowUpContactAndClassifier(t *testing.T) {
	pool := selectionPool()
	prev := State{Scope: "catalog", Last: []int{1}, Shown: []int{1}}
	next := Advance(prev, "Как с ним связаться?", pool.Pets(), "")
	if next.Action != "get_shelter" || !slices.Equal(next.Selected, prev.Last) {
		t.Fatal(next)
	}
	for _, intent := range []string{"get_shelter", "show_more", "explain_recommendation", "get_details", "favorites"} {
		text := "А как насчёт этого?"
		s := routePrediction(prev, Advance(prev, text, pool.Pets(), ""), text, pool.Pets(), Signals{Confidence: .9, Intent: intent})
		if s.Action != intent {
			t.Fatal(intent, s.Action)
		}
	}
	_, s := Answer(context.Background(), Config{Provider: "local"}, msg("Не нравится первый"), prev, pool)
	if slices.Contains(s.Last, 1) || !slices.Contains(s.ExcludedIDs, 1) {
		t.Fatal("rejected pet shown again")
	}
}

func TestAdditionalVerifiedConditions(t *testing.T) {
	s := State{Hard: SearchInput{Filters: Filters{Type: "dog"}}, Ignored: []string{"city"}}
	offer := SearchInput{Filters: Filters{Type: "cat", City: "Казань", Activity: "low"}}
	after, ok := supplement(s, offer)
	f := after.Hard.Filters
	if !ok || f.Type != "dog" || f.City != "" || f.Activity != "low" {
		t.Fatal(after)
	}
	offer.Filters.Size = "huge"
	if _, ok = supplement(s, offer); ok {
		t.Fatal("invalid provider proposal")
	}
}
