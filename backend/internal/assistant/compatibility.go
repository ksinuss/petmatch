package assistant

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/tkachevamaria/petmatch/backend/internal/model"
)

// Filters are hard constraints. Unknown facts cannot satisfy a hard constraint.
type Filters struct {
	Type         string `json:"type,omitempty"`
	City         string `json:"city,omitempty"`
	Sex          string `json:"sex,omitempty"`
	Breed        string `json:"breed,omitempty"`
	Name         string `json:"name,omitempty"`
	MinAgeMonths *int   `json:"min_age_months,omitempty"`
	MaxAgeMonths *int   `json:"max_age_months,omitempty"`
	Size         string `json:"size,omitempty"`
	Activity     string `json:"activity,omitempty"`
	Vaccinated   string `json:"vaccinated,omitempty"`
	Sterilized   string `json:"sterilized,omitempty"`
	Children     bool   `json:"children,omitempty"`
	Cats         bool   `json:"cats,omitempty"`
	Dogs         bool   `json:"dogs,omitempty"`
}

// Lifestyle describes the user's stated preferences, not assumptions about them.
type Lifestyle struct {
	Housing     string `json:"housing,omitempty"`    // apartment, house
	Activity    string `json:"activity,omitempty"`   // low, medium, high
	Experience  string `json:"experience,omitempty"` // beginner, experienced
	AloneHours  *int   `json:"alone_hours,omitempty"`
	WalkMinutes *int   `json:"walk_minutes,omitempty"`
	Children    bool   `json:"children,omitempty"`
	Cats        bool   `json:"cats,omitempty"`
	Dogs        bool   `json:"dogs,omitempty"`
}

type SearchInput struct {
	Filters   Filters   `json:"filters"`
	Lifestyle Lifestyle `json:"lifestyle,omitempty"`
}

// Factor status is an exact, partial, adverse or unknown match under a transparent rule.
// Unknown data is never turned into a positive fact.
type Factor struct {
	Label  string `json:"label"`
	Status string `json:"status"`
	Weight int    `json:"weight"`
	Reason string `json:"reason"`
}
type Compatibility struct {
	PetID    int      `json:"pet_id"`
	Score    *int     `json:"score"`    // null if no known factor
	Coverage int      `json:"coverage"` // known weight / relevant requested weight, %
	Factors  []Factor `json:"factors"`
}
type scoredPet struct {
	Pet   model.Pet
	Match Compatibility
	rank  int // score weighted by coverage; unknown weight has neutral prior 0.35
}

// AssessCompatibility shares the same transparent rules between the AI tools
// and the recommendation feed. It does not filter pets or make external calls.
// Callers provide already validated, explicitly stated lifestyle values.
func AssessCompatibility(p model.Pet, s SearchInput) Compatibility {
	return calculate(p, s)
}

func allowed(value string, values ...string) bool {
	if value == "" {
		return true
	}
	for _, v := range values {
		if value == v {
			return true
		}
	}
	return false
}
func intRange(p *int, max int) bool { return p == nil || (*p >= 0 && *p <= max) }
func (s SearchInput) validate() error {
	f, l := s.Filters, s.Lifestyle
	if f.Type != "" && !model.IsPetCategory(f.Type) {
		return fmt.Errorf("unknown pet category")
	}
	if !allowed(f.Sex, "male", "female") || !allowed(f.Size, "small", "medium", "large") || !allowed(f.Activity, "low", "medium", "high") || !allowed(f.Vaccinated, "yes", "no") || !allowed(f.Sterilized, "yes", "no") {
		return fmt.Errorf("invalid filter option")
	}
	if !allowed(l.Housing, "apartment", "house") || !allowed(l.Activity, "low", "medium", "high") || !allowed(l.Experience, "beginner", "experienced") {
		return fmt.Errorf("invalid lifestyle option")
	}
	if !intRange(f.MinAgeMonths, 1800) || !intRange(f.MaxAgeMonths, 1800) || !intRange(l.AloneHours, 24) || !intRange(l.WalkMinutes, 1440) {
		return fmt.Errorf("numeric option out of range")
	}
	if f.MinAgeMonths != nil && f.MaxAgeMonths != nil && *f.MinAgeMonths > *f.MaxAgeMonths {
		return fmt.Errorf("minimum age exceeds maximum")
	}
	for _, v := range []string{f.City, f.Name, f.Breed} {
		if utf8.RuneCountInString(v) > 100 {
			return fmt.Errorf("filter text too long")
		}
	}
	return nil
}
func normalized(s string) string {
	return strings.ReplaceAll(strings.ToLower(strings.TrimSpace(s)), "ё", "е")
}
func containsText(value, query string) bool {
	return query == "" || strings.Contains(normalized(value), normalized(query))
}
func ageMonths(p model.Pet) int { return p.Age*12 + p.Details.AgeMonths }
func (s SearchInput) matches(p model.Pet) bool {
	f, l, d := s.Filters, s.Lifestyle, p.Details
	if f.Type != "" && p.Type != f.Type || f.Sex != "" && d.Sex != f.Sex || f.Size != "" && d.Size != f.Size || f.Activity != "" && d.Activity != f.Activity {
		return false
	}
	if !containsText(d.Location, f.City) || !containsText(p.Breed, f.Breed) || !containsText(p.Name, f.Name) {
		return false
	}
	age := ageMonths(p)
	if f.MinAgeMonths != nil && (age == 0 || age < *f.MinAgeMonths) || f.MaxAgeMonths != nil && (age == 0 || age > *f.MaxAgeMonths) {
		return false
	}
	if f.Vaccinated != "" && d.Vaccinated != f.Vaccinated || f.Sterilized != "" && d.Sterilized != f.Sterilized {
		return false
	}
	// A child or another animal already at home is a mandatory safety constraint.
	if (f.Children || l.Children) && d.Children != "yes" || (f.Cats || l.Cats) && d.Cats != "yes" || (f.Dogs || l.Dogs) && d.Dogs != "yes" {
		return false
	}
	return true
}

var hoursPattern = regexp.MustCompile(`до\s*(\d{1,2})\s*(час|ч\b)`)
var dailyMinutesPattern = regexp.MustCompile(`(\d{1,3})\s*(минут[аы]?|мин)\s*(в день|ежедневно|в сутки)`)

func calculate(p model.Pet, s SearchInput) Compatibility {
	d, l, f := p.Details, s.Lifestyle, s.Filters
	out := Compatibility{PetID: p.ID, Factors: []Factor{}}
	sum, known, total := 0, 0, 0
	add := func(label, status string, weight int, reason string) {
		out.Factors = append(out.Factors, Factor{Label: label, Status: status, Weight: weight, Reason: reason})
		total += weight
		if status != "unknown" {
			known += weight
			switch status {
			case "match":
				sum += 2 * weight
			case "partial":
				sum += weight
			}
		}
	}
	if l.Activity != "" {
		if !allowed(d.Activity, "low", "medium", "high") || d.Activity == "" {
			add("Активность", "unknown", 25, "Уровень активности питомца не указан.")
		} else if d.Activity == l.Activity {
			add("Активность", "match", 25, "Совпадает с вашим уровнем активности.")
		} else if d.Activity == "medium" || l.Activity == "medium" {
			add("Активность", "partial", 25, "Активность отличается на один уровень; уточните привычки питомца.")
		} else {
			add("Активность", "conflict", 25, "Уровни активности заметно различаются.")
		}
	}
	if l.Housing != "" {
		housing := normalized(d.Housing)
		apartment, house := strings.Contains(housing, "квартир"), has(housing, "частный дом", "загород", "дом", "домашнее хозяйство")
		// Only explicit statements in the questionnaire are used.
		switch {
		case l.Housing == "apartment" && apartment:
			add("Жильё", "match", 20, "В анкете указано, что питомцу подходит квартира.")
		case l.Housing == "house" && house:
			add("Жильё", "match", 20, "В анкете указан дом или загородное хозяйство.")
		case l.Housing == "apartment" && !apartment && has(housing, "загород", "частный дом", "дом с", "хозяйство"):
			add("Жильё", "conflict", 20, "Анкета указывает дом или хозяйство; квартира не подтверждена.")
		default:
			add("Жильё", "unknown", 20, "Совместимость ваших жилищных условий с анкетой нужно уточнить.")
		}
	}
	if l.AloneHours != nil && (p.Type == "dog" || p.Type == "cat") {
		alone := normalized(d.Alone)
		if *l.AloneHours == 0 {
			add("Время в одиночестве", "match", 25, "По вашим словам, питомец почти не останется один.")
		} else if m := hoursPattern.FindStringSubmatch(alone); len(m) > 1 {
			limit, _ := strconv.Atoi(m[1])
			if *l.AloneHours <= limit {
				add("Время в одиночестве", "match", 25, fmt.Sprintf("В анкете указано «до %d ч.», ваше время не превышает этот предел.", limit))
			} else {
				add("Время в одиночестве", "conflict", 25, fmt.Sprintf("В анкете указано «до %d ч.», вы планируете %d ч.", limit, *l.AloneHours))
			}
		} else if strings.Contains(alone, "тревож") {
			add("Время в одиночестве", "conflict", 25, "В анкете указана тревога при разлуке.")
		} else {
			add("Время в одиночестве", "unknown", 25, "В анкете нет проверенного допустимого времени в одиночестве.")
		}
	}
	if l.Experience != "" {
		req := normalized(strings.Join([]string{d.Requirements, d.IdealFamily, d.SpecialCare, p.Description}, " "))
		need := has(req, "нужен опыт", "нужны опыт", "требуется опыт", "нужен опытный", "опытный хозя", "опытном хозя", "опытного владельц", "владельца с опытом", "семья с опытом", "хозяин с опытом", "опытного хозя", "опыт содержания")
		novice := has(req, "подойдет нович", "подходит нович", "без опыта", "для начинающих", "первый питомец")
		if need && l.Experience == "beginner" {
			add("Опыт ухода", "conflict", 15, "В анкете указан запрос на опытного владельца.")
		} else if need && l.Experience == "experienced" {
			add("Опыт ухода", "match", 15, "Указанный в анкете запрос на опыт соответствует вашему профилю.")
		} else if novice && !need {
			add("Опыт ухода", "match", 15, "Анкета явно допускает владельца без опыта.")
		} else {
			add("Опыт ухода", "unknown", 15, "Требования к опыту не конкретизированы.")
		}
	}
	if l.WalkMinutes != nil && p.Type == "dog" {
		if m := dailyMinutesPattern.FindStringSubmatch(normalized(d.Walks)); len(m) > 1 {
			minutes, _ := strconv.Atoi(m[1])
			if *l.WalkMinutes >= minutes {
				add("Прогулки", "match", 15, "Ваше время не меньше указанного в анкете ежедневного времени прогулок.")
			} else {
				add("Прогулки", "conflict", 15, "Ваше время прогулок меньше указанного в анкете.")
			}
		} else {
			add("Прогулки", "unknown", 15, "В анкете не указано суммарное время прогулок за день.")
		}
	}
	for _, v := range []struct {
		active       bool
		label, value string
	}{{f.Children || l.Children, "Совместимость с детьми", d.Children}, {f.Cats || l.Cats, "Совместимость с кошками", d.Cats}, {f.Dogs || l.Dogs, "Совместимость с собаками", d.Dogs}} {
		if !v.active {
			continue
		}
		switch v.value {
		case "yes":
			add(v.label, "match", 20, "В анкете указана совместимость.")
		case "no":
			add(v.label, "conflict", 20, "Анкета прямо указывает несовместимость.")
		default:
			add(v.label, "unknown", 20, "Совместимость не подтверждена в анкете.")
		}
	}
	if known > 0 {
		score := (sum*100 + known) / (2 * known)
		out.Score = &score
	}
	if total > 0 {
		out.Coverage = (known*100 + total/2) / total
	}
	return out
}
func rankPets(pets []model.Pet, s SearchInput) []scoredPet {
	out := []scoredPet{}
	for _, p := range pets {
		if !s.matches(p) {
			continue
		}
		c := calculate(p, s)
		rank := 35 * 100 // all unknown: neutral prior; it is not shown as a score
		if c.Score != nil {
			rank = (*c.Score)*c.Coverage + 35*(100-c.Coverage)
		}
		out = append(out, scoredPet{Pet: p, Match: c, rank: rank})
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.rank != b.rank {
			return a.rank > b.rank
		}
		if a.Match.Coverage != b.Match.Coverage {
			return a.Match.Coverage > b.Match.Coverage
		}
		// Stable sort preserves the personalized order when compatibility ties.
		return false
	})
	return out
}
