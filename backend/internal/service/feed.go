package service

import (
	"context"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"github.com/tkachevamaria/petmatch/backend/internal/model"
	rec "github.com/tkachevamaria/petmatch/backend/internal/recommendation"
)

type FeedRepository interface {
	NextSnapshot(context.Context, int, *model.FeedState) (rec.Input, error)
	Favorites(context.Context, int) ([]model.Bookmark, error)
	Activity(context.Context, int, int, string, string) (*model.Pet, error)
}

type Feed struct {
	repo FeedRepository
	pets *PetService
}

func NewFeed(repo FeedRepository, pets *PetService) *Feed { return &Feed{repo, pets} }

type Facets struct {
	Cities []string `json:"cities"`
	Breeds []string `json:"breeds"`
}

type CardPage struct {
	rec.Result
	model.FeedState
	Total  int    `json:"total"`
	Facets Facets `json:"facets"`
}

func normalized(s string) string {
	return strings.ReplaceAll(strings.ToLower(strings.TrimSpace(s)), "ё", "е")
}

var plurals = map[string]string{"dog": "собаки",
	"cat":          "кошки",
	"rabbit":       "кролики",
	"guinea_pig":   "морские свинки",
	"hamster":      "хомяки",
	"rat":          "декоративные крысы",
	"mouse":        "декоративные мыши",
	"chinchilla":   "шиншиллы",
	"degu":         "дегу",
	"ferret":       "хорьки",
	"hedgehog":     "домашние ежи",
	"bird":         "птицы",
	"fish":         "рыбки",
	"turtle":       "черепахи",
	"reptile":      "рептилии ящерицы змеи",
	"amphibian":    "земноводные",
	"invertebrate": "беспозвоночные",
	"mini_pig":     "мини-пиги",
	"other":        "другие питомцы",
}

func ageGroup(n int) string {
	switch {
	case n <= 0:
		return "unknown"
	case n < 6:
		return "baby"
	case n < 12:
		return "young"
	case n < 48:
		return "adult"
	case n < 96:
		return "mature"
	default:
		return "senior"
	}
}

func matches(p model.Pet, q url.Values, words []string) bool {
	d := p.Details
	// Keep the meanings of unknown values aligned with the filter controls.
	for _, field := range [...]struct{ key, value string }{
		{"age", ageGroup(12*p.Age + d.AgeMonths)}, {"mode", p.AdoptionMode},
		{"sex", d.Sex}, {"size", d.Size}, {"activity", d.Activity},
		{"vaccinated", d.Vaccinated}, {"sterilized", d.Sterilized},
		{"children", d.Children}, {"cats", d.Cats}, {"dogs", d.Dogs},
	} {
		key, v := field.key, field.value
		if v == "" {
			v = "unknown"
		}
		if f := q.Get(key); f != "" && f != v {
			return false
		}
	}
	if city := q.Get("city"); city != "" && normalized(city) != normalized(d.Location) {
		return false
	}
	if breed := q.Get("breed"); breed != "" && normalized(breed) != normalized(p.Breed) {
		return false
	}
	if len(words) > 0 {
		text := normalized(strings.Join([]string{p.Name, p.Breed, d.Species, d.Location, p.OwnerName, p.Description, model.PetCategoryLabels[p.Type], plurals[p.Type]}, " "))
		for _, word := range words {
			if !strings.Contains(text, word) {
				return false
			}
		}
	}
	return true
}

func choices(values map[string]string) []string {
	a := make([]string, 0, len(values))
	for k, v := range values {
		if k != "" {
			a = append(a, strings.TrimSpace(v))
		}
	}
	sort.Strings(a)
	return a
}

func (s *Feed) Next(ctx context.Context, user int, q url.Values) (CardPage, error) {
	var page CardPage
	if len([]rune(q.Get("query"))) > 200 {
		return page, invalid("Введите до 200 символов")
	}
	restore := 0
	if raw := q.Get("restore"); raw != "" {
		n, e := strconv.Atoi(raw)
		if e != nil || n <= 0 {
			return page, invalid("Некорректная анкета")
		}
		restore = n
	}
	kind := q.Get("type")
	if kind != "" && !model.IsPetCategory(kind) {
		return page, invalid("Неизвестный вид питомца")
	}
	in, e := s.repo.NextSnapshot(ctx, user, &page.FeedState)
	if e != nil {
		return page, e
	}
	words := strings.Fields(normalized(q.Get("query")))
	eligible := rec.Eligible(in)
	cities, breeds := map[string]string{}, map[string]string{}
	list := in.Candidates[:0]
	for _, p := range in.Candidates {
		if kind != "" && kind != p.Type || !eligible(p) {
			continue
		}
		cities[normalized(p.Details.Location)] = p.Details.Location
		breeds[normalized(p.Breed)] = p.Breed
		if matches(p, q, words) {
			list = append(list, p)
		}
	}
	page.Facets = Facets{choices(cities), choices(breeds)}
	in.Candidates = list
	in.OnlyFirst = true
	page.Result = rec.Recommend(in)
	page.Total = len(page.Items)
	if page.Total == 0 {
		return page, nil
	}
	selected := page.Items[0]
	if restore != 0 {
		for _, item := range page.Items {
			if item.ID == restore {
				selected = item
				break
			}
		}
	}
	// Only fetch photos for the actual card, never every page of the catalog.
	p, e := s.pets.GetPet(selected.ID)
	if e != nil {
		return page, e
	}
	if p.Status != "available" {
		return page, conflict("Доступность питомца изменилась. Обновите ленту.")
	}
	selected.Photos = p.Photos
	page.Items = []rec.Item{selected}
	return page, nil
}
