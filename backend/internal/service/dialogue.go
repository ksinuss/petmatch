package service

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	a "github.com/tkachevamaria/petmatch/backend/internal/assistant"
	"github.com/tkachevamaria/petmatch/backend/internal/model"
)

type dialogueStore interface {
	ReadDialogue(context.Context, int) (int64, string, error)
	SaveDialogue(context.Context, int, int64, string) (bool, error)
	DialogueActions(context.Context, int) ([]int, []int, error)
	DialoguePets(context.Context, int, []int) (map[int]model.Pet, error)
}

const maxTurns = 12

type turn struct {
	Text   string   `json:"text"`
	IDs    []int    `json:"ids,omitempty"`
	Result a.Result `json:"result"`
}
type conversation struct {
	State a.State `json:"state"`
	Turns []turn  `json:"turns"`
}
type SessionView struct {
	Revision int64  `json:"revision"`
	Turns    []turn `json:"turns"`
	Saved    []int  `json:"saved_ids"`
	Applied  []int  `json:"applied_ids"`
}

func (s *Assistant) read(ctx context.Context, user int, expected *int64) (conversation, int64, error) {
	var d conversation
	rev, raw, err := s.catalog.ReadDialogue(ctx, user)
	if err != nil {
		return d, 0, err
	}
	if expected != nil && *expected != rev {
		return d, rev, conflict("Диалог изменился в другой вкладке. Обновите чат.")
	}
	err = json.Unmarshal([]byte(raw), &d)
	return d, rev, err
}

func (s *Assistant) write(ctx context.Context, user int, rev int64, d conversation) error {
	raw, err := json.Marshal(d)
	if err != nil {
		return err
	}
	ok, err := s.catalog.SaveDialogue(ctx, user, rev, string(raw))
	if err != nil {
		return err
	}
	if !ok {
		return conflict("Пока готовился ответ, диалог изменился. Обновите чат.")
	}
	return nil
}

func (s *Assistant) Session(ctx context.Context, user int, clear bool, expected *int64) (SessionView, error) {
	d, rev, err := s.read(ctx, user, expected)
	v := SessionView{Revision: rev, Turns: []turn{}, Saved: []int{}, Applied: []int{}}
	if err != nil {
		return v, err
	}
	if clear {
		if err = s.write(ctx, user, rev, conversation{}); err != nil {
			return v, err
		}
		v.Revision++
		return v, nil
	}
	if v.Saved, v.Applied, err = s.catalog.DialogueActions(ctx, user); err != nil {
		return v, err
	}
	ids := []int{}
	for _, t := range d.Turns {
		ids = append(ids, t.IDs...)
	}
	cards, err := s.catalog.DialoguePets(ctx, user, ids)
	if err != nil {
		return v, err
	}
	for _, t := range d.Turns {
		r := &t.Result
		r.Pets = []model.Pet{}
		r.SavedIDs = v.Saved
		r.AppliedIDs = v.Applied
		for _, id := range t.IDs {
			if p, ok := cards[id]; ok {
				r.Pets = append(r.Pets, p)
			}
		}
		if len(r.Pets) != len(t.IDs) {
			r.Answer += " Часть анкет больше недоступна."
			r.Comparison = r.Comparison && len(r.Pets) >= 2
			r.Compatibility = slices.DeleteFunc(r.Compatibility, func(c a.Compatibility) bool { _, ok := cards[c.PetID]; return !ok })
		}
		if _, ok := cards[r.ConfirmationPetID]; !ok || slices.Contains(v.Applied, r.ConfirmationPetID) {
			r.ConfirmationPetID = 0
		}
		t.IDs = nil
		v.Turns = append(v.Turns, t)
	}
	return v, nil
}

func (d *conversation) record(text string, r a.Result) {
	if r.Intent == "reset_search" {
		d.Turns = nil
	}
	t := turn{Text: strings.TrimSpace(text), Result: r}
	for _, p := range r.Pets {
		t.IDs = append(t.IDs, p.ID)
	}
	// Cards are refreshed from the database, rather than duplicating entire
	// photos/descriptions or storing snapshots of private account activity.
	t.Result.Pets = nil
	t.Result.SavedIDs = nil
	t.Result.AppliedIDs = nil
	d.Turns = append(d.Turns, t)
	if len(d.Turns) > maxTurns {
		d.Turns = d.Turns[len(d.Turns)-maxTurns:]
	}
}
