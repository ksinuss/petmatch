package assistant

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

func yearUnit(n int, afterPreposition bool) string {
	switch {
	case n%100 >= 11 && n%100 <= 14:
		return "лет"
	case n%10 == 1:
		if afterPreposition {
			return "года"
		}
		return "год"
	case !afterPreposition && n%10 >= 2 && n%10 <= 4:
		return "года"
	default:
		return "лет"
	}
}

// Full-year bands use completed years (2–5 = 24–71 months). A numerical
// limit such as «до 6 месяцев» is inclusive. «До года» means under 12 months.
func ageLabel(f Filters) string {
	a, b := f.MinAgeMonths, f.MaxAgeMonths
	switch {
	case a != nil && b != nil:
		if *a == *b {
			return fmt.Sprintf("%d мес.", *a)
		}
		if *a%12 == 0 && *b%12 == 11 {
			if *a/12 == *b/12 {
				return fmt.Sprintf("%d %s", *a/12, yearUnit(*a/12, false))
			}
			return fmt.Sprintf("%d–%d %s", *a/12, *b/12, yearUnit(*b/12, false))
		}
		return fmt.Sprintf("%d–%d мес.", *a, *b)
	case b != nil:
		if *b == 11 {
			return "До года"
		}
		if *b > 12 && *b%12 == 0 {
			return fmt.Sprintf("До %d %s", *b/12, yearUnit(*b/12, true))
		}
		return fmt.Sprintf("До %d мес.", *b)
	case a != nil:
		if *a == 12 {
			return "От года"
		}
		if *a > 12 && *a%12 == 0 {
			return fmt.Sprintf("От %d %s", *a/12, yearUnit(*a/12, true))
		}
		return fmt.Sprintf("От %d мес.", *a)
	}
	return ""
}

var numberWords = map[string]string{
	"одного": "1", "один": "1", "одну": "1", "одной": "1", "одна": "1", "годовалую": "1 год", "годовалого": "1 год",
	"два": "2", "две": "2", "двух": "2", "двумя": "2", "три": "3", "трех": "3", "четыре": "4", "четырех": "4",
	"пять": "5", "пяти": "5", "шесть": "6", "шести": "6", "семь": "7", "семи": "7", "восемь": "8", "восьми": "8",
	"девять": "9", "девяти": "9", "десять": "10", "десяти": "10", "одиннадцать": "11", "одиннадцати": "11", "двенадцать": "12", "двенадцати": "12",
	"полгода": "6 месяцев", "полугода": "6 месяцев", "полчаса": "30 минут",
}
var (
	letters     = regexp.MustCompile(`[\pL]+`)
	ageRangeRE  = regexp.MustCompile(`([0-9]{1,4})\s*(мес[а-я]*|лет|год[а-я]*)?\s*(?:-|–|—|до|по)\s*([0-9]{1,4})\s*(месяц[а-я]*|мес|лет[а-я]*|год[а-я]*)`)
	ageSingleRE = regexp.MustCompile(`(?:(не старше|не младше|не больше|не менее|старше|младше|моложе|меньше|минимум|максимум|до|от|после|ровно)\s*)?([0-9]{1,4})\s*-?\s*(лет[а-я]*|год[а-я]*|месяц[а-я]*|мес)`)
	childAgeRE  = regexp.MustCompile(`(?:ребен[а-я]*|доч[а-я]*|сын[а-я]*|мне|детям|мальчику|девочке)\s*(?:уже\s+)?\d+\s*(?:лет|год[а-я]*|мес[а-я]*)`)
)

func wordsToNumbers(t string) string {
	return letters.ReplaceAllStringFunc(t, func(word string) string {
		if v, ok := numberWords[word]; ok {
			return v
		}
		return word
	})
}
func years(unit string) bool {
	return strings.HasPrefix(unit, "год") || strings.HasPrefix(unit, "лет")
}
func months(n, unit string) int {
	i, _ := strconv.Atoi(n)
	if years(unit) {
		return 12 * i
	}
	return i
}
func (s *State) age(t string) {
	t = childAgeRE.ReplaceAllString(wordsToNumbers(t), " ")
	t = strings.ReplaceAll(t, "полутора лет", "18 месяцев")
	t = strings.ReplaceAll(t, "полтора года", "18 месяцев")
	if has(t, "возраст не важ", "возраст: не важ", "возраст любой", "неважен возраст", "любой возраст", "возраст неваж", "без ограничений по возраст", "любого возраста") {
		s.waive("age")
		return
	}
	soft := false
	var lo, hi *int
	if r := ageRangeRE.FindStringSubmatch(t); len(r) > 0 {
		if r[2] == "" {
			r[2] = r[4]
		}
		minV, maxV := months(r[1], r[2]), months(r[3], r[4])
		if years(r[4]) {
			maxV += 11
		}
		lo, hi = intPtr(minV), intPtr(maxV)
		soft = softAt(t, strings.Index(t, r[0]))
	} else if groups := ageSingleRE.FindAllStringSubmatch(t, -1); len(groups) > 0 {
		soft = softAt(t, strings.Index(t, groups[0][0]))
		// Explicit lower or upper bounds can be refined in subsequent turns.
		prior := s.Hard.Filters
		if soft {
			prior = s.Soft
		}
		for _, r := range groups {
			v := months(r[2], r[3])
			switch r[1] {
			case "от", "не младше", "минимум", "не менее", "старше", "после":
				if r[1] == "старше" || r[1] == "после" {
					v++
				}
				lo = intPtr(v)
				if hi == nil {
					hi = prior.MaxAgeMonths
				}
			case "до", "не старше", "не больше", "моложе", "младше", "меньше", "максимум":
				if r[1] == "моложе" || r[1] == "младше" || r[1] == "меньше" {
					v--
				}
				hi = intPtr(v)
				if lo == nil {
					lo = prior.MinAgeMonths
				}
			default:
				lo, hi = intPtr(v), intPtr(v)
				if years(r[3]) {
					hi = intPtr(v + 11)
				}
			}
		}
		if len(groups) == 1 && lo != nil && hi != nil && *lo > *hi {
			// A clearly restated age limit replaces a stale, conflicting bound.
			if lo == prior.MinAgeMonths {
				lo = nil
			} else if hi == prior.MaxAgeMonths {
				hi = nil
			}
		}
	} else {
		switch {
		case has(t, "не котен", "не щен", "не хочу щен", "не хочу котен", "не маленького котен", "взросл", "от года", "старше года"):
			lo = intPtr(12)
			if has(t, "старше года") {
				lo = intPtr(13)
			}
		case has(t, "помоложе", "моложе", "помладше"):
			old := s.Hard.Filters
			if old.MinAgeMonths != nil && *old.MinAgeMonths > 1 {
				hi = intPtr(*old.MinAgeMonths - 1)
			} else if old.MaxAgeMonths != nil && *old.MaxAgeMonths > 1 {
				hi = intPtr(*old.MaxAgeMonths / 2)
			} else {
				hi = intPtr(11)
			}
			if has(t, "можно и", "подойдет и", "можно помоложе") {
				hi = old.MaxAgeMonths
			}
		case has(t, "постарше"):
			if b := s.Hard.Filters.MaxAgeMonths; b != nil {
				lo = intPtr(*b + 1)
			} else {
				lo = intPtr(12)
			}
			if has(t, "можно и", "подойдет и", "можно постарше") {
				lo = s.Hard.Filters.MinAgeMonths
			}
		case has(t, "котен", "котят", "щен", "до года", "младше года", "детеныш"):
			hi = intPtr(11)
		case has(t, "пожил", "возрастного", "возрастную"):
			lo = intPtr(96)
		default:
			return
		}
		if i := ageKeyword.FindStringIndex(t); i != nil {
			soft = softAt(t, i[0])
		}
	}
	if (lo != nil && (*lo < 0 || *lo > 1800)) || (hi != nil && (*hi < 1 || *hi > 1800)) || (lo != nil && hi != nil && *lo > *hi) {
		s.ask("age", "Возраст указан неоднозначно. Какой диапазон подойдёт, например «от 2 до 5 лет»?")
		return
	}
	s.clear("age")
	f := &s.Hard.Filters
	if soft {
		f = &s.Soft
	}
	f.MinAgeMonths, f.MaxAgeMonths = lo, hi
}

var ageKeyword = regexp.MustCompile(`котен|котят|щен|взросл|до года|от года|пожил`)
