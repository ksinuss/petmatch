package service

import (
	"context"
	"slices"
	"strings"
	"time"

	a "github.com/tkachevamaria/petmatch/backend/internal/assistant"
	"github.com/tkachevamaria/petmatch/backend/internal/model"
	rec "github.com/tkachevamaria/petmatch/backend/internal/recommendation"
)

type Catalog interface {
	dialogueStore
	Snapshot(context.Context, int) (rec.Input, error)
	Favorites(context.Context, int) ([]model.Bookmark, error)
}
type Assistant struct {
	catalog Catalog
	cfg     a.Config
}

func NewAssistant(c Catalog, accounts *AccountService, cfg a.Config) *Assistant {
	cfg.ShelterLookup = func(id int) (a.ShelterView, error) {
		owner, err := accounts.GetPublic(id)
		if err != nil {
			return a.ShelterView{}, err
		}
		return a.ShelterView{ID: owner.ID, Name: owner.DisplayName, Role: owner.Role, Location: owner.Location, Bio: owner.Bio, Details: owner.Details}, nil
	}
	switch cfg.Provider {
	case "ollama":
		cfg.Key = ""
		cfg.Timeout = 31 * time.Second
		if cfg.BaseURL == "" || strings.Contains(cfg.BaseURL, "openrouter.ai") {
			cfg.BaseURL = "http://127.0.0.1:11434/v1"
		}
		if cfg.Model == "" || cfg.Model == "openrouter/free" {
			cfg.Model = "qwen3:14b"
		}
	case "auto", "openrouter", "":
		cfg.Timeout = 14 * time.Second
		if cfg.Key == "" {
			cfg.Provider = "local"
		} else {
			cfg.Provider = "openrouter"
		}
	default:
		cfg.Provider = "local"
		cfg.Key = ""
	}
	return &Assistant{catalog: c, cfg: cfg}
}

func (s *Assistant) candidates(ctx context.Context, user int) (a.Pool, []int, []int, error) {
	var pool a.Pool
	snapshot, err := s.catalog.Snapshot(ctx, user)
	if err != nil {
		return pool, nil, nil, err
	}
	saved, applied, err := s.catalog.DialogueActions(ctx, user)
	if err != nil {
		return pool, nil, nil, err
	}
	favorites, err := s.catalog.Favorites(ctx, user)
	if err != nil {
		return pool, nil, nil, err
	}
	pool.Household = rec.ProfileLifestyle(snapshot)
	eligible := rec.Eligible(snapshot)
	seen := map[int]bool{}
	add := func(c a.Candidate) {
		p := c.Pet
		if p.Status != "available" || p.OwnerID == user || seen[p.ID] || slices.Contains(applied, p.ID) || !eligible(p) {
			return
		}
		seen[p.ID] = true
		pool.Entries = append(pool.Entries, c)
	}
	for _, item := range rec.Recommend(snapshot).Items {
		ex := item.Recommendation
		// Only keep the preference evidence here. Lifestyle-specific statements
		// get recomputed using the current dialogue to avoid stale explanations.
		reasons, warnings := []string{}, []string{}
		skip := map[string]bool{}
		if ex.Compatibility != nil {
			for _, f := range ex.Compatibility.Factors {
				skip[f.Reason] = true
			}
		}
		for _, v := range ex.Reasons {
			if !skip[v] {
				reasons = append(reasons, v)
			}
		}
		for _, v := range ex.Warnings {
			if !skip[v] {
				warnings = append(warnings, v)
			}
		}
		add(a.Candidate{Pet: item.Pet, Base: ex.RankScore, Reasons: reasons, Warnings: warnings})
	}
	for _, b := range favorites {
		if b.RequestStatus == "" {
			add(a.Candidate{Pet: b.Pet, Base: 40, Saved: true})
		}
	}
	for _, e := range snapshot.Events {
		if e.Kind == "skip" {
			add(a.Candidate{Pet: e.Pet, Base: 25, Skipped: true})
		}
	}
	return pool, saved, applied, nil
}

// An explicit revision enables persistent history. Calls from older 4.x
// clients remain stateless. The server never trusts a supplied assistant role
// to set private memory or establish rights.
func (s *Assistant) Ask(ctx context.Context, user int, messages []a.Message, expected *int64) (a.Result, error) {
	var d conversation
	var rev int64
	var err error
	if expected != nil {
		d, rev, err = s.read(ctx, user, expected)
		if err != nil {
			return a.Result{}, err
		}
		messages = messages[len(messages)-1:]
	}
	pool, saved, applied, err := s.candidates(ctx, user)
	if err != nil {
		return a.Result{}, err
	}
	if expected == nil && len(messages) > 1 {
		pets := pool.Pets()
		for _, m := range messages[:len(messages)-1] {
			if m.Role == "user" {
				d.State = a.Advance(d.State, m.Content, pets, "")
				continue
			}
			d.State.Last = nil
			for _, id := range m.PetIDs {
				if slices.ContainsFunc(pets, func(p model.Pet) bool { return p.ID == id }) {
					d.State.Last = append(d.State.Last, id)
					d.State.Shown = append(d.State.Shown, id)
				}
			}
		}
	}
	result, next := a.Answer(ctx, s.cfg, messages, d.State, pool)
	result.SavedIDs = saved
	result.AppliedIDs = applied
	if expected != nil {
		d.State = next
		result.Revision = rev + 1
		d.record(messages[len(messages)-1].Content, result)
		if err = s.write(ctx, user, rev, d); err != nil {
			return a.Result{}, err
		}
	}
	return result, nil
}
