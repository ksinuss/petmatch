package recommendation

import (
	"strings"
	"unicode"

	"github.com/tkachevamaria/petmatch/backend/internal/assistant"
	"github.com/tkachevamaria/petmatch/backend/internal/model"
)

type requestProfile struct {
	typeID, breed, city, sex, size string
	minMonths, maxMonths           int
	ageRequested, adultRequested   bool
	lifestyle                      assistant.Lifestyle
	signals                        int
	warnings                       []string
}

var dashes = strings.NewReplacer("–", "-", "—", "-")

func normal(s string) string {
	s = strings.ReplaceAll(strings.ToLower(strings.TrimSpace(s)), "ё", "е")
	s = dashes.Replace(s)
	return strings.Join(strings.Fields(s), " ")
}

func category(value string) string {
	v := normal(value)
	if model.IsPetCategory(v) {
		return v
	}
	for id, label := range model.PetCategoryLabels {
		if v == normal(label) {
			return id
		}
	}
	return ""
}

func option(v string, options map[string]string) string { return options[normal(v)] }
func number(n int) *int                                 { return &n }

func parseProfile(in Input) requestProfile {
	p := requestProfile{warnings: []string{}}
	d, pref := in.Profile, in.Preferences
	p.typeID = category(pref.PreferredType)
	if p.typeID == "" {
		p.typeID = category(d["preferred_type"])
	}
	p.breed = normal(pref.PreferredBreed)
	if !knownBreed(p.breed) {
		p.breed = ""
	}
	p.city = normal(pref.PreferredLocation)
	if p.city == "" {
		p.city = normal(in.Location)
	}
	p.sex = option(d["preferred_sex"], map[string]string{"мальчик": "male", "девочка": "female", "male": "male", "female": "female"})
	p.size = option(d["preferred_size"], map[string]string{"небольшой": "small", "средний": "medium", "крупный": "large", "small": "small", "medium": "medium", "large": "large"})
	if pref.MinAge >= 0 && pref.MinAge <= 150 && pref.MaxAge >= 0 && pref.MaxAge <= 150 && (pref.MaxAge == 0 || pref.MaxAge >= pref.MinAge) && (pref.MinAge > 0 || pref.MaxAge > 0) {
		p.ageRequested = true
		p.minMonths = pref.MinAge * 12
		if pref.MaxAge > 0 {
			p.maxMonths = pref.MaxAge*12 + 11
		}
	} else {
		switch normal(d["preferred_age"]) {
		case "до года":
			p.ageRequested, p.minMonths, p.maxMonths = true, 1, 11
		case "1-3 года":
			p.ageRequested, p.minMonths, p.maxMonths = true, 12, 47
		case "взрослый":
			// There is no universal maturity threshold across 19 categories.
			// Preserve the request as an unknown age preference, not a false fact.
			p.adultRequested = true
			p.warnings = append(p.warnings, "Стадию взросления нужно уточнить у владельца: для разных видов она наступает в разном возрасте.")
		}
	}
	p.lifestyle.Housing = option(d["housing"], map[string]string{"квартира": "apartment", "частный дом": "house", "apartment": "apartment", "house": "house"})
	p.lifestyle.Activity = option(d["activity"], map[string]string{"спокойная": "low", "умеренная": "medium", "высокая": "high", "low": "low", "medium": "medium", "high": "high"})
	p.lifestyle.Experience = option(d["experience"], map[string]string{"нет опыта": "beginner", "был питомец": "experienced", "есть опыт ухода": "experienced", "beginner": "beginner", "experienced": "experienced"})
	p.lifestyle.Children = normal(d["children"]) == "есть" || normal(d["children"]) == "yes"
	p.lifestyle.Cats, p.lifestyle.Dogs = householdPets(d["other_pets"])
	if v := normal(d["other_pets"]); v != "" && !knownEmptyHousehold(v) {
		p.warnings = append(p.warnings, "Другие питомцы дома указаны в свободной форме; все виды и особенности знакомства нужно обсудить с владельцем.")
	}
	switch normal(d["time_alone"]) {
	case "почти никогда":
		p.lifestyle.AloneHours = number(0)
	case "до 2 часов":
		p.lifestyle.AloneHours = number(2)
	case "2-4 часа":
		p.lifestyle.AloneHours = number(4)
	case "4-8 часов":
		p.lifestyle.AloneHours = number(8)
	case "более 8 часов":
		p.warnings = append(p.warnings, "Вы указали отсутствие более 8 часов; точную допустимую длительность нужно согласовать с владельцем.")
	}
	switch normal(d["walk_time"]) {
	case "не актуально":
		p.lifestyle.WalkMinutes = number(0)
	case "1-2 часа":
		p.lifestyle.WalkMinutes = number(60)
	case "более 2 часов":
		p.lifestyle.WalkMinutes = number(120)
	case "до часа в день":
		// An upper bound is not a promise of at least 60 minutes.
		p.warnings = append(p.warnings, "Для прогулок указан диапазон «до часа»; точное необходимое время нужно уточнить.")
	}
	for _, value := range []string{p.typeID, p.breed, p.city, p.sex, p.size, p.lifestyle.Housing, p.lifestyle.Activity, p.lifestyle.Experience} {
		if value != "" {
			p.signals++
		}
	}
	for _, value := range []bool{p.ageRequested, p.lifestyle.Children, p.lifestyle.Cats, p.lifestyle.Dogs, p.lifestyle.AloneHours != nil, p.lifestyle.WalkMinutes != nil} {
		if value {
			p.signals++
		}
	}
	return p
}

func knownEmptyHousehold(value string) bool {
	switch value {
	case "нет", "нет питомцев", "нет других питомцев", "пока нет", "никаких", "no", "none":
		return true
	}
	return false
}

// Only explicit species words are recognized. A clause with negation is not
// turned into a positive household fact. Unrecognized text remains uncertain.
func householdPets(text string) (cats, dogs bool) {
	text = normal(text)
	if knownEmptyHousehold(text) {
		return
	}
	clauses := strings.FieldsFunc(text, func(r rune) bool { return r == ',' || r == ';' || r == '.' || r == '\n' })
	for _, clause := range clauses {
		words := strings.FieldsFunc(clause, func(r rune) bool { return !unicode.IsLetter(r) })
		negated := false
		for _, w := range words {
			if w == "нет" || w == "без" || w == "не" || w == "no" || w == "without" || w == "not" {
				negated = true
			}
		}
		if negated {
			continue
		}
		for _, w := range words {
			switch w {
			case "кошка", "кошки", "кошек", "кошку", "кошечка", "кот", "кота", "коты", "котов", "котенок", "котята", "cat", "cats":
				cats = true
			case "собака", "собаки", "собак", "собаку", "собачка", "пес", "пса", "псы", "щенок", "щенки", "dog", "dogs":
				dogs = true
			}
		}
	}
	return
}

func petAgeMonths(p model.Pet) int {
	if p.Age < 0 || p.Age > 150 || p.Details.AgeMonths < 0 || p.Details.AgeMonths > 11 {
		return 0
	}
	return p.Age*12 + p.Details.AgeMonths
}

// A soft preference is a score, not a lexicographic veto. For a profile
// with sparse preferences, shrink the contribution of any one signal as
// additional evidence accumulates (floor grows from 40 to 100).
func (p requestProfile) preferenceFit(pet model.Pet, mass float64) (fit float64, reasons, warnings []string) {
	sum, total := 0, 0
	reasons, warnings = []string{}, []string{}
	add := func(w int, known, matches bool, reason, mismatch, unknown string) {
		total += w
		switch {
		case !known:

			warnings = append(warnings, unknown)
		case matches:
			sum += w
			reasons = append(reasons, reason)
		default:
			sum -= w

			warnings = append(warnings, mismatch)
		}
	}
	if p.typeID != "" {
		add(40, pet.Type != "", pet.Type == p.typeID, "Совпадает выбранный вами вид питомца.", "Вид питомца отличается от предпочтения в профиле.", "Вид питомца не указан.")
	}
	if p.breed != "" {
		add(15, knownBreed(normal(pet.Breed)), normal(pet.Breed) == p.breed, "Совпадает предпочитаемая порода.", "Порода отличается от вашего предпочтения.", "Порода питомца не указана.")
	}
	if p.city != "" {
		add(10, normal(pet.Details.Location) != "", normal(pet.Details.Location) == p.city, "Питомец находится в указанном вами городе.", "Питомец находится в другом городе; уточните возможность встречи.", "Город питомца не указан.")
	}
	if p.sex != "" {
		known := pet.Details.Sex == "male" || pet.Details.Sex == "female"
		add(10, known, pet.Details.Sex == p.sex, "Пол соответствует вашему предпочтению.", "Пол отличается от предпочтения в профиле.", "Пол питомца нужно уточнить.")
	}
	if p.size != "" {
		known := pet.Details.Size == "small" || pet.Details.Size == "medium" || pet.Details.Size == "large"
		add(10, known, pet.Details.Size == p.size, "Размер соответствует вашему предпочтению.", "Размер отличается от предпочтения в профиле.", "Размер питомца не указан.")
	}
	if p.ageRequested {
		age := petAgeMonths(pet)
		add(15, age > 0, age >= p.minMonths && (p.maxMonths == 0 || age <= p.maxMonths), "Возраст входит в выбранный вами диапазон.", "Возраст находится вне выбранного вами диапазона.", "Точный возраст питомца не указан.")
	}
	if total > 0 {
		fit = float64(sum) / max(float64(total), min(100., 40+3*mass))
	}
	return
}

// ProfileLifestyle is used privately for AI cards. No profile details are
// sent to a language model by this function.
func ProfileLifestyle(in Input) assistant.Lifestyle { return parseProfile(in).lifestyle }
