package recommendation

import (
	"math"
	"sort"
	"time"

	"github.com/tkachevamaria/petmatch/backend/internal/model"
)

// Only allow discrete reasons: free text and sensitive user details never
// become model features. Empty and "other" mean a generic skip.
func ValidReason(reason string) bool {
	switch reason {
	case "", "other", "distance", "type", "age", "size", "activity", "breed", "care":
		return true
	}
	return false
}

func priority(kind string) int {
	switch kind {
	case "like":
		return 4
	case "skip":
		return 3
	case "favorite":
		return 2
	case "view":
		return 1
	}
	return 0
}

// One pet contributes at most one signal. A like plus an application, a
// favorite plus a like or repeated profile opens cannot amplify the score.
func activeEvents(in Input) []Event {
	byID := map[int]Event{}
	accept := func(e Event) {
		if e.Pet.ID <= 0 || e.Pet.OwnerID == in.UserID || priority(e.Kind) == 0 {
			return
		}
		old := byID[e.Pet.ID]
		if priority(e.Kind) > priority(old.Kind) || (e.Kind == old.Kind && !e.At.Before(old.At)) {
			byID[e.Pet.ID] = e
		}
	}
	for _, h := range in.History {
		kind := "skip"
		if h.Like {
			kind = "like"
		}
		accept(Event{Pet: h.Pet, Kind: kind})
	}
	for _, e := range in.Events {
		accept(e)
	}
	events := make([]Event, 0, len(byID))
	for _, e := range byID {
		events = append(events, e)
	}
	sort.Slice(events, func(i, j int) bool {
		if events[i].At.Equal(events[j].At) {
			return events[i].Pet.ID > events[j].Pet.ID
		}
		return events[i].At.After(events[j].At)
	})
	return events
}

func ageBucket(p model.Pet) int {
	n := petAgeMonths(p)
	switch {
	case n <= 0:
		return -1
	case n < 12:
		return 0
	case n < 48:
		return 1
	case n < 96:
		return 2
	default:
		return 3
	}
}

func knownBreed(value string) bool {
	switch value {
	case "", "unknown", "неизвестно", "неизвестна", "неизвестен", "не указано", "не указана", "не указан":
		return false
	}
	return true
}

var ages = [...]string{"baby", "young", "mature", "senior"}
var labels = map[string]map[string]string{
	"type":     model.PetCategoryLabels,
	"size":     {"small": "Небольшой размер", "medium": "Средний размер", "large": "Крупный размер"},
	"activity": {"low": "Спокойные", "medium": "Умеренно активные", "high": "Активные"},
	"sex":      {"female": "Девочки", "male": "Мальчики"},
	"age":      {"baby": "До года", "young": "1–3 года", "mature": "4–7 лет", "senior": "От 8 лет"},
}

// Aggregate by feature once per snapshot instead of comparing every
// candidate to every historical pet. Type is the namespace for traits,
// except that a declined city applies to all categories.
type key struct{ kind, dimension, value string }
type traits struct {
	fields         [6]key
	distance, care key
}

var coefficients = [...]float64{.45, .15, .1, .1, .1, .1}

func extract(p model.Pet) traits {
	t := traits{}
	add := func(i int, dim, value string) {
		if p.Type != "" && value != "" && (dim == "breed" || labels[dim][value] != "") {
			t.fields[i] = key{p.Type, dim, value}
		}
	}
	add(0, "type", p.Type)
	if b := normal(p.Breed); knownBreed(b) {
		add(1, "breed", b)
	}
	add(2, "size", p.Details.Size)
	add(3, "activity", p.Details.Activity)
	add(4, "sex", p.Details.Sex)
	if i := ageBucket(p); i >= 0 {
		add(5, "age", ages[i])
	}
	if city := normal(p.Details.Location); knownBreed(city) {
		t.distance = key{"", "distance", city}
	}
	if care := normal(p.Details.SpecialCare); knownBreed(care) && care != "нет" && care != "не требуется" {
		t.care = key{p.Type, "care", care}
	}
	return t
}

func (t traits) target(reason string) key {
	switch reason {
	case "distance":
		return t.distance
	case "care":
		return t.care
	}
	for _, f := range t.fields {
		if f.dimension == reason {
			return f
		}
	}
	return key{}
}

func overlap(a, b traits) float64 {
	sum := 0.
	for i, k := range a.fields {
		if k.value != "" && k == b.fields[i] {
			sum += coefficients[i]
		}
	}
	return min(sum, 1)
}

func similarity(a, b model.Pet) float64 { return overlap(extract(a), extract(b)) }

type window struct {
	positive, negative, targeted map[key]float64
	posMass, negMass             float64
}

func newWindow() window {
	return window{positive: map[key]float64{}, negative: map[key]float64{}, targeted: map[key]float64{}}
}

// With no stated reason, an isolated negative remains weak. With a reason,
// penalize only that known feature. Missing features never become matches.
func (w *window) add(e Event, t traits, decay float64) {
	bank := w.positive
	if e.Kind == "skip" {
		if ValidReason(e.Reason) && e.Reason != "" && e.Reason != "other" {
			if k := t.target(e.Reason); k.value != "" {
				w.targeted[k] += decay
			}
			return
		}
		bank = w.negative
		w.negMass += decay
	} else {
		switch e.Kind {
		case "favorite":
			decay *= .6
		case "view":
			decay *= .1
		}
		w.posMass += decay
	}
	for _, f := range t.fields {
		if f.value != "" {
			bank[f] += decay
		}
	}
}

func (w window) score(t traits) (float64, float64, float64) {
	pos, neg, specific := 0., 0., w.targeted[t.distance]+w.targeted[t.care]
	for i, k := range t.fields {
		if k.value == "" {
			continue
		}
		pos += coefficients[i] * w.positive[k]
		neg += coefficients[i] * w.negative[k]
		specific += w.targeted[k]
	}
	pos /= 1 + w.posMass
	// Repeated similar skips gradually raise the penalty, without banning
	// an entire category after one negative action.
	neg = (neg / (1 + w.negMass)) * (.4 + .5*neg/(neg+3))
	penalty := neg + specific/(specific+1)
	return max(0., min(100., 40+60*pos-40*penalty)), pos, specific
}

func decay(now, at time.Time, halfLife time.Duration) float64 {
	if now.IsZero() || at.IsZero() || !now.After(at) {
		return 1
	}
	return math.Exp2(-float64(now.Sub(at)) / float64(halfLife))
}

type behavior struct {
	long, short window
	mass        float64
	seen        map[int]bool
	likes       []model.Pet
}

func learn(in Input, s *Summary) behavior {
	b := behavior{long: newWindow(), short: newWindow(), seen: map[int]bool{}}
	counts := map[key]Interest{}
	for i, e := range activeEvents(in) {
		t := extract(e.Pet)
		d := decay(in.Now, e.At, 14*24*time.Hour)
		b.long.add(e, t, d)
		// The seven most recent distinct actions carry a shorter 48-hour half-life.
		if i < 7 {
			b.short.add(e, t, decay(in.Now, e.At, 48*time.Hour)*math.Pow(.8, float64(i)))
		}
		if e.Kind != "view" {
			b.seen[e.Pet.ID] = true
		}
		switch e.Kind {
		case "like":
			s.Likes++
			b.likes = append(b.likes, e.Pet)
			b.mass += d
		case "skip":
			s.Skips++
			b.mass += d
		case "favorite":
			s.Favorites++
			b.mass += .6 * d
		case "view":
			s.Views++
			b.mass += .1 * d
		}
		if e.Kind != "like" && e.Kind != "skip" {
			continue
		}
		for _, k := range t.fields {
			if k.value == "" || k.dimension == "breed" {
				continue
			}
			if e.Kind == "skip" && e.Reason != "" && e.Reason != "other" && e.Reason != k.dimension {
				continue
			}
			k.kind = "" // For insights, pool e.g. calm pets across all animal categories.
			value := counts[k]
			value.Dimension, value.Value, value.Label = k.dimension, k.value, labels[k.dimension][k.value]
			if e.Kind == "like" {
				value.Likes++
			} else {
				value.Skips++
			}
			counts[k] = value
		}
	}
	s.Interests = []Interest{}
	for _, v := range counts {
		v.Percent = int(math.Round(100 * float64(1+v.Likes) / float64(2+v.Likes+v.Skips)))
		s.Interests = append(s.Interests, v)
	}
	sort.Slice(s.Interests, func(i, j int) bool {
		a, b := s.Interests[i], s.Interests[j]
		if a.Percent != b.Percent {
			return a.Percent > b.Percent
		}
		if a.Dimension != b.Dimension {
			return a.Dimension < b.Dimension
		}
		return a.Value < b.Value
	})
	return b
}
