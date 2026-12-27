package assistant

import (
	"fmt"
	"github.com/tkachevamaria/petmatch/backend/internal/model"
	"regexp"
	"strconv"
	"strings"
)

var cityRE = regexp.MustCompile(`город\s*:\s*([\pL][\pL\- ]{1,79})`)
var cityAliases = []struct{ alias, name string }{
	{"москв", "Москва"}, {"санкт-петербург", "Санкт-Петербург"}, {"петербург", "Санкт-Петербург"}, {"казан", "Казань"}, {"екатеринбург", "Екатеринбург"}, {"новосибирск", "Новосибирск"},
}

type Criteria struct {
	Type, Sex, Activity, Size string
	MaxMonths, MinMonths      int
	Name                      string
	Breed                     string
	City                      string
	Children, Cats, Dogs      bool
	Vaccinated, Sterilized    string
}

var monthRE = regexp.MustCompile(`([0-9]{1,2})\s*(месяц|мес)`)
var yearRE = regexp.MustCompile(`([0-9]{1,2})\s*(год|лет|года)`)

func has(s string, words ...string) bool {
	for _, w := range words {
		if strings.Contains(s, w) {
			return true
		}
	}
	return false
}
func parse(messages []Message, pets []model.Pet) Criteria {
	c := Criteria{MaxMonths: -1, MinMonths: -1}
	for _, m := range messages {
		if m.Role != "user" {
			continue
		}
		t := strings.ToLower(m.Content)
		intent := t
		// Distinguish the requested animal from an animal already living at home.
		for _, trigger := range []string{"хочу ", "ищу ", "нужна ", "нужен "} {
			if at := strings.LastIndex(intent, trigger); at > 0 {
				intent = intent[at:]
			}
		}
		for _, trigger := range []string{"у меня", "у нас", "в доме уже", "ладит с", "с кошками", "с собаками"} {
			if at := strings.Index(intent, trigger); at >= 0 {
				intent = intent[:at]
			}
		}
		if requested, found := requestedCategory(intent); found && !has(intent, "есть друг", "есть кош", "есть кот", "есть собак") {
			c.Type = requested
			c.Name = ""
			c.Breed = ""
		}
		if has(t, "мальчик", "самец", "самца", "кобел", "мужского", "кот-мальчик") {
			c.Sex = "male"
		}
		if has(t, "девочк", "самка", "самку", "сука", "женского", "кошечк") {
			c.Sex = "female"
		}
		if has(t, "пол не важ", "любой пол", "без разницы", "пол: не важно") {
			c.Sex = ""
		}
		if has(t, "спокойн", "неактивн", "тихого", "тихую") {
			c.Activity = "low"
		} else if has(t, "активн", "энергич", "бегать") {
			c.Activity = "high"
		}
		if has(t, "маленьк", "небольш", "миниатюр") && !has(t, "котён", "котен", "щен") && !has(t, "маленькая квартира", "маленькой квартире", "небольшая квартира", "небольшой квартире") {
			c.Size = "small"
		} else if has(t, "крупн", "большую", "большого") {
			c.Size = "large"
		}
		if has(t, "котён", "котен", "котят", "щенк", "щенка", "щенок", "до года", "младше года") {
			c.MaxMonths = 11
			c.MinMonths = -1
		}
		if has(t, "возраст не важ", "возраст: не важно", "любой возраст", "взросл") {
			c.MaxMonths = -1
			c.MinMonths = -1
			if has(t, "взросл") {
				c.MinMonths = 12
			}
		}
		if n := monthRE.FindStringSubmatch(t); len(n) > 1 {
			v, _ := strconv.Atoi(n[1])
			c.MaxMonths = v
			if has(t, "старше", "от ") && !has(t, "не старше") {
				c.MinMonths = v
				c.MaxMonths = -1
			}
		}
		if n := yearRE.FindStringSubmatch(t); len(n) > 1 {
			v, _ := strconv.Atoi(n[1])
			c.MaxMonths = v * 12
			if !has(t, "до ", "не старше", "младше", "максимум") {
				c.MaxMonths = v*12 + 11
			}
			if has(t, "старше", "от ") && !has(t, "не старше") {
				c.MinMonths = v * 12
				c.MaxMonths = -1
			}
		}
		if has(t, "нет детей", "детей нет", "без детей", "нет ребён", "нет ребен") {
			c.Children = false
		} else if has(t, "ребён", "ребен", "дети", "детей", "детьми", "ребят") {
			c.Children = true
		}
		if has(t, "нет кош", "нет кот", "кошек нет") {
			c.Cats = false
		} else if has(t, "есть кош", "есть кот", "с кошк", "с кот") {
			c.Cats = true
		}
		if has(t, "нет собак", "собак нет") {
			c.Dogs = false
		} else if has(t, "есть собак", "с собаками", "с собакой") {
			c.Dogs = true
		}
		if has(t, "не привит", "без привив") {
			c.Vaccinated = "no"
		} else if has(t, "привит", "вакцинирован", "с привив") {
			c.Vaccinated = "yes"
		}
		if has(t, "не стерилиз", "не кастрир") {
			c.Sterilized = "no"
		} else if has(t, "стерилизован", "кастрирован") {
			c.Sterilized = "yes"
		}
		if has(t, "город не важ", "любой город", "все города") {
			c.City = ""
		} else {
			if match := cityRE.FindStringSubmatch(t); len(match) > 1 {
				c.City = strings.TrimSpace(match[1])
			} else {
				for _, p := range pets {
					if loc := strings.TrimSpace(p.Details.Location); loc != "" && nameMention(t, loc) {
						c.City = loc
						break
					}
				}
				for _, city := range cityAliases {
					if has(t, city.alias) {
						c.City = city.name
						break
					}
				}
			}
		}
		for _, p := range pets {
			if nameMention(t, p.Name) && (p.Name != "Рада" || has(t, "по имени", "собаку рада", "анкету рада", "питомца рада")) {
				c.Name = p.Name
				c.Type = p.Type
				c.Breed = ""
			}
			if len([]rune(p.Breed)) > 3 && !has(strings.ToLower(p.Breed), "беспород", "метис") && strings.Contains(t, strings.ToLower(p.Breed)) {
				c.Breed = p.Breed
			}
		}
	}
	return c
}

// Specific categories are recognized locally before OpenRouter. Stems are
// matched as words so accidentally mentioning "кот" inside a different word cannot match.
func requestedCategory(s string) (string, bool) {
	matches := []string{}
	if has(s, "собак", "пёс", "пес", "щен", "пса", "псу", "псик") {
		matches = append(matches, "dog")
	}
	if regexp.MustCompile(`(^|[^\pL])(кош[\pL]*|кот(а|у|ом|ов|ы|ик[\pL]*|ён[\pL]*|ен[\pL]*|ят[\pL]*)?)($|[^\pL])`).MatchString(s) {
		matches = append(matches, "cat")
	}
	patterns := []struct{ id, pattern string }{
		{"rabbit", `кролик[\pL]*|крольчих[\pL]*`},
		{"guinea_pig", `морск[\pL]*[[:space:]]+свинк[\pL]*`},
		{"hamster", `хомяк[\pL]*|хомяч[\pL]*`},
		{"rat", `крыс[\pL]*`}, {"mouse", `мыш[\pL]*`},
		{"chinchilla", `шиншилл[\pL]*`}, {"degu", `дегу`},
		{"ferret", `хор[её]к[\pL]*|хорь[\pL]*`}, {"hedgehog", `[её]ж[\pL]*`},
		{"bird", `птиц[\pL]*|попуга[\pL]*|корелл[\pL]*|канарейк[\pL]*|амадин[\pL]*`},
		{"fish", `рыб[\pL]*|гуппи|неон[\pL]*`},
		{"turtle", `черепах[\pL]*`},
		{"reptile", `рептили[\pL]*|ящериц[\pL]*|геккон[\pL]*|эублефар[\pL]*|зме[йяюеи][\pL]*|полоз[\pL]*|агам[\pL]*`},
		{"amphibian", `земноводн[\pL]*|аксолотл[\pL]*|лягуш[\pL]*|тритон[\pL]*`},
		{"invertebrate", `беспозвоночн[\pL]*|улит[\pL]*|ахатин[\pL]*|паук[\pL]*|паука|палочник[\pL]*`},
		{"mini_pig", `мини[- ]пиг[\pL]*|мини[- ]свин[\pL]*|порос[её]н[\pL]*`},
	}
	for _, p := range patterns {
		if regexp.MustCompile(`(^|[^\pL])(` + p.pattern + `)($|[^\pL])`).MatchString(s) {
			matches = append(matches, p.id)
		}
	}
	if len(matches) == 1 {
		return matches[0], true
	}
	if len(matches) > 1 {
		return "", true
	}
	if has(s, "другого питомца", "другой питомец", "козу", "козочка") {
		return "other", true
	}
	return "", false
}
func nameMention(s, name string) bool {
	n := strings.ToLower(strings.TrimSpace(name))
	if n == "" {
		return false
	}
	re := regexp.MustCompile(`(^|[^\pL\pN])` + regexp.QuoteMeta(n) + `($|[^\pL\pN])`)
	return re.MatchString(s)
}

func intPtr(n int) *int { return &n }
func localInput(messages []Message, pets []model.Pet) SearchInput {
	c := parse(messages, pets)
	f := Filters{Type: c.Type, City: c.City, Name: c.Name, Breed: c.Breed, Sex: c.Sex, Size: c.Size, Activity: c.Activity, Children: c.Children, Cats: c.Cats, Dogs: c.Dogs, Vaccinated: c.Vaccinated, Sterilized: c.Sterilized}
	if c.MinMonths >= 0 {
		f.MinAgeMonths = intPtr(c.MinMonths)
	}
	if c.MaxMonths >= 0 {
		f.MaxAgeMonths = intPtr(c.MaxMonths)
	}
	l := Lifestyle{}
	for _, m := range messages {
		if m.Role != "user" {
			continue
		}
		t := normalized(m.Content)
		if has(t, "квартир") && has(t, "живу", "у меня", "жилье", "квартира", "в квартире", "в небольшой квартире", "в маленькой квартире") {
			l.Housing = "apartment"
		} else if has(t, "частный дом", "в доме", "в частном доме", "загородном доме") {
			l.Housing = "house"
		}
		if has(t, "нет опыта", "без опыта", "никогда не", "не было питом", "первый питомец") {
			l.Experience = "beginner"
		} else if has(t, "есть опыт", "был питомец", "опытный") {
			l.Experience = "experienced"
		}
		if has(t, "активный образ", "активная жизнь", "моя активность: высокая") {
			l.Activity = "high"
			if !has(t, "активную собак", "активного питомца") {
				f.Activity = ""
			}
		}
		if has(t, "спокойный образ", "спокойная жизнь", "моя активность: спокойная") {
			l.Activity = "low"
			if !has(t, "спокойную кош", "спокойную собак") {
				f.Activity = ""
			}
		}
		if has(t, "умеренная активность", "моя активность: умеренная") {
			l.Activity = "medium"
			if has(t, "моя активность") {
				f.Activity = ""
			}
		}
		if has(t, "почти никогда один", "почти никогда не", "не остается один", "один: почти никогда") {
			l.AloneHours = intPtr(0)
		}
		if has(t, "один", "одна", "отсутствую", "вне дома", "в одиночестве", "работаю", "остается") {
			if n := localHours.FindStringSubmatch(t); len(n) > 1 {
				hours, _ := strconv.Atoi(n[1])
				if hours <= 24 {
					l.AloneHours = intPtr(hours)
				}
			}
		}
		if has(t, "прогулк", "гулять", "выгули") {
			if n := localWalk.FindStringSubmatch(t); len(n) > 1 {
				v, _ := strconv.Atoi(n[1])
				if v <= 1440 {
					l.WalkMinutes = intPtr(v)
				}
			}
		}
	}
	return SearchInput{Filters: f, Lifestyle: l}
}

var localHours = regexp.MustCompile(`(\d{1,2})\s*(час|ч\b)`)
var localWalk = regexp.MustCompile(`(\d{1,3})\s*(минут|мин)`)

func hasFilter(f Filters) bool {
	return f.Type != "" || f.City != "" || f.Sex != "" || f.Breed != "" || f.Name != "" || f.MinAgeMonths != nil || f.MaxAgeMonths != nil || f.Size != "" || f.Activity != "" || f.Vaccinated != "" || f.Sterilized != "" || f.Children || f.Cats || f.Dogs
}
func hasLifestyle(l Lifestyle) bool {
	return l.Housing != "" || l.Activity != "" || l.Experience != "" || l.AloneHours != nil || l.WalkMinutes != nil || l.Children || l.Cats || l.Dogs
}

// AsksBookmarks scopes a search to the authenticated person's saved cards.
func AsksBookmarks(messages []Message) bool {
	if len(messages) == 0 {
		return false
	}
	return has(normalized(messages[len(messages)-1].Content), "избранн", "закладк", "сохраненн")
}

// Personal suggestions omit skipped cards. A deliberate catalog search
// can still recover a previously skipped pet in a later conversation.
func AsksPersonal(messages []Message) bool {
	if len(messages) == 0 {
		return false
	}
	return has(normalized(messages[len(messages)-1].Content), "профил", "рекоменд", "понрави", "по истории", "моим предпочтени", "моих предпочтени", "для меня", "моим лайк")
}
func localRespond(messages []Message, pets []model.Pet, diagnostic string) Result {
	r := Result{Pets: []model.Pet{}, Compatibility: []Compatibility{}, Tools: []ToolEvent{}, Provider: "catalog", Mode: "fallback", Diagnostic: diagnostic}
	s := localInput(messages, pets)
	r.Applied = &s
	if len(pets) == 0 {
		r.Answer = "Не осталось подходящих новых анкет. Проверьте настройки профиля и избранное или загляните позже."
		if AsksBookmarks(messages) {
			r.Answer = "В избранном пока нет доступных анкет без заявки, подходящих под ограничения профиля."
		}
		return r
	}
	last := ""
	if len(messages) > 0 {
		last = normalized(messages[len(messages)-1].Content)
	}
	if has(last, "сравни", "сравнить", "сравнение") {
		byID := map[int]model.Pet{}
		for _, p := range pets {
			byID[p.ID] = p
		}
		ids := []int{}
		if AsksBookmarks(messages) {
			for _, item := range rankPets(pets, s) {
				ids = append(ids, item.Pet.ID)
			}
		}
		for i := len(messages) - 2; i >= 0 && len(ids) == 0; i-- {
			if messages[i].Role == "assistant" && len(messages[i].PetIDs) > 0 {
				ids = messages[i].PetIDs
				break
			}
		}
		seen := map[int]bool{}
		for _, id := range ids {
			if p, ok := byID[id]; ok && !seen[id] && len(r.Pets) < 4 {
				r.Pets = append(r.Pets, p)
				r.Compatibility = append(r.Compatibility, calculate(p, s))
				seen[id] = true
			}
		}
		if len(r.Pets) >= 2 {
			r.Comparison = true
			r.Answer = "Локальное сравнение ранее показанных анкет по известным характеристикам."
			return r
		}
		r.Pets = []model.Pet{}
		r.Compatibility = []Compatibility{}
		r.Answer = "Для сравнения нужно хотя бы два доступных питомца. Сначала подберите несколько анкет."
		return r
	}
	personal := AsksPersonal(messages)
	if !personal && !AsksBookmarks(messages) && !hasFilter(s.Filters) && !hasLifestyle(s.Lifestyle) {
		r.Answer = "Расскажите, кого вы хотите найти и в каком городе. Можно указать вид, возраст, характер, условия дома и опыт ухода."
		return r
	}
	if err := s.validate(); err != nil {
		r.Answer = "Уточните условия поиска: некоторые значения противоречат друг другу."
		return r
	}
	ranked := rankPets(pets, s)
	r.TotalMatches = len(ranked)
	for _, item := range ranked[:min(4, len(ranked))] {
		r.Pets = append(r.Pets, item.Pet)
		r.Compatibility = append(r.Compatibility, item.Match)
	}
	r.Answer = searchAnswer(r.TotalMatches, len(r.Pets), s)
	if len(r.Pets) == 1 && s.Filters.Name != "" && has(last, "познаком", "отправь заявку", "подать заявку", "оформи заявку") {
		r.ConfirmationPetID = r.Pets[0].ID
		r.Answer = "Подготовил анкету для знакомства. Заявка ещё не отправлена — подтвердите её кнопкой."
	}
	if diagnostic != "" {
		r.Answer = "AI-сервис временно недоступен. Использую локальный подбор. " + r.Answer
	} else {
		switch {
		case AsksBookmarks(messages):
			r.Answer = "Подбор из избранного. " + r.Answer
		case personal:
			r.Answer = "Локальный подбор по профилю и истории оценок. " + r.Answer
		default:
			r.Answer = "Локальный подбор по каталогу PetMatch. " + r.Answer
		}
	}
	return r
}
func filterDescription(s SearchInput) string {
	f := s.Filters
	parts := []string{}
	if f.Type != "" {
		parts = append(parts, model.PetCategoryLabels[f.Type])
	}
	if f.City != "" {
		parts = append(parts, f.City)
	}
	if f.Sex != "" {
		parts = append(parts, map[string]string{"male": "мальчик", "female": "девочка"}[f.Sex])
	}
	if f.MinAgeMonths != nil {
		parts = append(parts, fmt.Sprintf("возраст от %d мес.", *f.MinAgeMonths))
	}
	if f.MaxAgeMonths != nil {
		parts = append(parts, fmt.Sprintf("возраст до %d мес.", *f.MaxAgeMonths))
	}
	if f.Breed != "" {
		parts = append(parts, "порода: "+f.Breed)
	}
	if f.Name != "" {
		parts = append(parts, "кличка: "+f.Name)
	}
	if f.Size != "" {
		parts = append(parts, map[string]string{"small": "небольшой размер", "medium": "средний размер", "large": "крупный размер"}[f.Size])
	}
	if f.Activity != "" {
		parts = append(parts, map[string]string{"low": "спокойный", "medium": "умеренная активность", "high": "активный"}[f.Activity])
	}
	if f.Vaccinated != "" {
		parts = append(parts, map[string]string{"yes": "с прививками", "no": "без прививок"}[f.Vaccinated])
	}
	if f.Sterilized != "" {
		parts = append(parts, map[string]string{"yes": "стерилизован / кастрирован", "no": "не стерилизован / не кастрирован"}[f.Sterilized])
	}
	if f.Children || s.Lifestyle.Children {
		parts = append(parts, "ладит с детьми")
	}
	if f.Cats || s.Lifestyle.Cats {
		parts = append(parts, "ладит с кошками")
	}
	if f.Dogs || s.Lifestyle.Dogs {
		parts = append(parts, "ладит с собаками")
	}
	return strings.Join(parts, ", ")
}
func searchAnswer(count, shown int, input SearchInput) string {
	prefix := ""
	if conditions := filterDescription(input); conditions != "" {
		prefix = "Учтённые условия: " + conditions + ". "
	}
	if count == 0 {
		return prefix + "В доступных анкетах не нашлось питомца, который соответствует всем обязательным условиям. Не заменяю неизвестные сведения догадками. Какие условия готовы изменить?"
	}
	return prefix + fmt.Sprintf("Найдено подходящих анкет: %d. Показываю %d лучших вариантов по известным характеристикам. Откройте расчёт совместимости или полную анкету; познакомиться можно через заявку.", count, shown)
}
