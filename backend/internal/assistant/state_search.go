package assistant

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/tkachevamaria/petmatch/backend/internal/model"
)

var (
	clauseBreak   = regexp.MustCompile(`[,.;!?]| (?:но|зато|а вот|а еще|однако|главное|только|обязательно) `)
	optionalWords = regexp.MustCompile(`(?:^|\s)(?:желательно|если можно|если получится|по возможности|лучше|в идеале|предпочитаю|предпочтительно|хотелось бы|можно и|скорее|хорошо бы|по душе)(?:\s|$)`)
	householdCats = regexp.MustCompile(`(?:^|[^\pL])(?:кошк[а-я]*|кошек|кошеч[а-я]*|кот(?:а|ов|ы|ом|ами|ик[а-я]*|ен[а-я]*|ят[а-я]*)?)(?:$|[^\pL])`)
	householdDogs = regexp.MustCompile(`(?:^|[^\pL])(?:соба[а-я]+|пес|песик[а-я]*|пса|псы|псом|псов|щен[а-я]+)(?:$|[^\pL])`)
	wants         = regexp.MustCompile(`(?:^|\s)(?:ищу|хочу|подбери|ищем|нужна|нужен|нужно|хотим|нужны|рассмотрю|возьму|надо|давай|теперь|покажи|найди|выбираю|а можно)(?:\s|$)`)
	homeClause    = regexp.MustCompile(`(?:^|\s)(?:у меня уже|у нас уже|у меня есть|у нас есть|живут|живет|дома уже|у меня дома|в семье|дома есть|с нами|есть дома|лад[а-я]+ с|ужив[а-я]+ с|друж[а-я]+ с|совместим[а-я]* с|общ[а-я]+ с|терп[а-я]+|дома|нет|без)\s+`)
	houseContext  = regexp.MustCompile(`(?:дома|у нас|в доме|в семье|у меня|есть|жив[еуа][а-я]+|растет|держу|с нами|имею|завели|ладит|ладила|ладил|дружит|ужив|совместим|с котом|с кошк|с соба|с псом|с котами)`)
	homeNegated   = regexp.MustCompile(`(?:нет\s+(?:ни\s+)?|без\s+|не имею\s+|не живут\s+)(?:других\s+)?(?:кош[а-я]*|кот[а-я]*|собак[а-я]*|псов|пса|щенк[а-я]*|детей|ребенка|питомцев|животных)`)
	childrenAny   = regexp.MustCompile(`(?:^|[^\pL])(?:реб[её]н[а-я]+|дети|детей|детьми|детям|детк[а-я]*|сын|сыну|дочь|дочке|дочка|дочери|ребят[а-я]*)(?:[^\pL]|$)`)
	childrenNo    = regexp.MustCompile(`(?:без|нет|нет маленьких|не будет)\s+(?:детей|ребенка)|(?:детей|ребенка)\s+(?:у нас |у меня |дома )?нет`)
	smallHome     = regexp.MustCompile(`(?:небольш|маленьк|больш|крупн|мал|средн|огромн|компактн)[а-я]*\s+(?:квартир|студи|дом[аеу]|участ|семь|ребен|сын|доч|дет|жил|комнат|опыт|детми)[а-я]*`)
	lifeActivity  = regexp.MustCompile(`(?:я |мы |у меня |веду |мой |моя активность[: ]+)?(активн|спокойн|умеренн|тих|подвижн)[а-я]* (?:ритм|человек|образ|жизн|семь|график|работ|люди|обстанов|комнат)[а-я]*`)
	walkValue     = regexp.MustCompile(`(\d{1,3})(?:\s*(?:-|–|—|до)\s*\d{1,3})?\s*(мин[а-я]*|час[а-я]*|ч\b)`)
	aloneValue    = regexp.MustCompile(`(?:\d+\s*[-–—]\s*)?(\d{1,2})\s*(час[а-я]*|ч\b)`)
)

func softAt(t string, at int) bool {
	if at < 0 || at > len(t) {
		return false
	}
	prefix := t[:at]
	if indexes := clauseBreak.FindAllStringIndex(prefix, -1); len(indexes) > 0 {
		prefix = prefix[indexes[len(indexes)-1][1]:]
	}
	return optionalWords.MatchString(prefix + " ")
}

var splitClause = regexp.MustCompile(`[,.;!?\n]| (?:но|зато|однако|поэтому|а теперь|а еще|а у меня|при этом|а также) `)

func person(s *State, t, pending string) string {
	f, l := &s.Hard.Filters, &s.Hard.Lifestyle
	if childrenNo.MatchString(t) {
		f.Children = false
		l.Children = false
	} else if childrenAny.MatchString(t) {
		f.Children = true
	}
	if has(t, "нет животных", "нет других животных", "животных нет", "без животных", "других питомцев нет", "нет питомцев", "питомцев нет", "других животных нет") {
		f.Cats, f.Dogs, l.Cats, l.Dogs = false, false, false, false
	}
	switch {
	case has(t, "квартир", "студии", "студия", "апартамент", "общежит"):
		l.Housing = "apartment"
	case has(t, "частный дом", "в доме", "в частном доме", "за городом", "загородном доме", "свой дом", "жилье: дом", "живу в коттедже"):
		l.Housing = "house"
	}
	switch {
	case has(t, "нет опыта", "без опыта", "опыта нет", "не было питом", "никогда не", "впервые", "первый питомец", "первого питомца", "первая собака", "первую собаку", "первую кошку", "первая кошка", "нович", "первый раз", "нет опыт", "неопытн"):
		l.Experience = "beginner"
	case has(t, "есть опыт", "был питомец", "опытный", "опытная", "уже держал", "опыт есть", "есть большой опыт", "много лет держ"):
		l.Experience = "experienced"
	}
	numeric := wordsToNumbers(t)
	switch {
	case has(t, "всегда дома", "почти никогда один", "почти никогда не", "не остается один", "один: почти никогда", "весь день дома", "постоянно дома"):
		l.AloneHours = intPtr(0)
	case has(t, "полный рабочий день"):
		l.AloneHours = intPtr(8)
	}
	for _, part := range splitClause.Split(numeric, -1) {
		walk := strings.Index(part, "гуля")
		if walk < 0 {
			walk = strings.Index(part, "прогул")
		}
		if walk >= 0 {
			if has(part, "не могу гулять", "нет времени на прогул", "без прогулок") {
				l.WalkMinutes = intPtr(0)
			} else if has(part, "полтора часа", "полутора часов") {
				l.WalkMinutes = intPtr(90)
			} else if v := walkValue.FindStringSubmatch(part[walk:]); len(v) > 0 {
				n, _ := strconv.Atoi(v[1])
				if strings.HasPrefix(v[2], "ч") {
					n *= 60
				}
				if n <= 1440 {
					l.WalkMinutes = intPtr(n)
				}
			} else if has(part[walk:], "час в день", "по часу") {
				l.WalkMinutes = intPtr(60)
			}
		}
		if has(part, "один", "одна", "отсутств", "вне дома", "в одиночестве", "работаю", "остается", "без меня", "нет дома", "будет 1", "1 дома", "1 без меня", "1:", "1 до", "часа 1", "часов 1", "час 1", "бываю дома") || pending == "alone" || pending == "alone_hours" {
			v := aloneValue.FindStringSubmatchIndex(part)
			if v != nil && (walk < 0 || v[0] < walk) {
				n, _ := strconv.Atoi(part[v[2]:v[3]])
				if n <= 24 {
					l.AloneHours = intPtr(n)
				} else {
					s.ask("alone_hours", "Сколько часов в сутки питомец будет оставаться дома один?")
				}
			}
		}
	}
	if has(t, "активный образ", "активная жизнь", "моя активность: высокая", "занимаюсь спортом", "много гуляю", "бегаю") {
		l.Activity = "high"
	}
	if has(t, "спокойный образ", "спокойная жизнь", "моя активность: спокойная", "домосед") {
		l.Activity = "low"
	}
	if has(t, "моя активность: умеренная", "умеренный образ") {
		l.Activity = "medium"
	}
	t = lifeActivity.ReplaceAllStringFunc(t, func(fragment string) string {
		switch {
		case has(fragment, "активн", "подвижн"):
			l.Activity = "high"
		case has(fragment, "умеренн"):
			l.Activity = "medium"
		default:
			l.Activity = "low"
		}
		return " "
	})
	return smallHome.ReplaceAllString(t, " ")
}

// Separate the requested pet from household facts before reading sex, age,
// size and activity. An existing small dog should not make a new cat small.
func targetText(s *State, t string) string {
	f, l := &s.Hard.Filters, &s.Hard.Lifestyle
	var target []string
	for _, part := range splitClause.Split(t, -1) {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		for _, neg := range homeNegated.FindAllString(part, -1) {
			if householdCats.MatchString(neg) {
				f.Cats, l.Cats = false, false
			}
			if householdDogs.MatchString(neg) {
				f.Dogs, l.Dogs = false, false
			}
		}
		part = homeNegated.ReplaceAllString(part, " ")
		if has(part, "кошек нет", "кошки нет", "котов нет", "кота нет") {
			f.Cats, l.Cats = false, false
			continue
		}
		if has(part, "собак нет", "собаки нет", "пса нет") {
			f.Dogs, l.Dogs = false, false
			continue
		}
		part = strings.TrimSpace(part)
		if !houseContext.MatchString(part) || strings.HasPrefix(part, "а есть ") || has(part, "есть ли ", "у вас есть", "есть еще", "есть вариант", "хочу познакомиться с") {
			target = append(target, part)
			continue
		}
		// Prefer splitting on a direct request following a household clause.
		home, request := part, ""
		if want := wants.FindStringIndex(part); want != nil {
			home, request = part[:want[0]], part[want[0]:]
			check := request
			if i := strings.Index(check, "познакомиться с "); i >= 0 {
				check = strings.ReplaceAll(check, "познакомиться с ", "познакомиться ")
			}
			if j := homeClause.FindStringIndex(check); j != nil {
				home += " " + check[j[0]:]
				request = check[:j[0]]
			}
		} else if j := homeClause.FindStringIndex(part); j != nil && j[0] > 0 {
			home, request = part[j[0]:], part[:j[0]]
		} else if !(strings.HasPrefix(part, "у меня") || strings.HasPrefix(part, "у нас") || strings.HasPrefix(part, "есть ") || strings.HasPrefix(part, "дома") || strings.HasPrefix(part, "со мной") || strings.HasPrefix(part, "жив") || strings.HasPrefix(part, "с ") || has(part, "уже есть", "живет ", "живут ", "есть кош", "есть кот", "есть собак", "ладит ", "ладил", "ужив", "совместим")) {
			target = append(target, part)
			continue
		}
		cats, dogs := householdCats.MatchString(home), householdDogs.MatchString(home)
		if cats {
			f.Cats = true
		}
		if dogs {
			f.Dogs = true
		}
		if !cats && !dogs && !childrenAny.MatchString(home) && request == "" {
			target = append(target, part)
		} else {
			target = append(target, request)
		}
	}
	return strings.Join(target, ", ")
}

type slotPattern struct {
	key, value string
	pattern    *regexp.Regexp
}

func pattern(k, v, re string) slotPattern {
	return slotPattern{k, v, regexp.MustCompile(`(?:^|[^\pL])(?:` + re + `)`)}
}

var criteriaRE = []slotPattern{
	pattern("sex", "male", `мальчик|самец|самц[а-я]*|кобел|мужского пола|мальчиш`),
	pattern("sex", "female", `девочк|самк|девч|сука|женского пола|кошечк`),
	pattern("activity", "low", `спокойн|неактивн|тих(?:ую|ий|ого|ая|им|ие)|уравновешенн|малоподвижн|нетороплив`),
	pattern("activity", "medium", `умеренн|средн[а-я]* активн|в меру активн`),
	pattern("activity", "high", `активн|энергич|подвижн|игрив|очень бодр`),
	pattern("size", "small", `маленьк|небольш|миниатюр|мелк|некрупн|малого размер|компактн`),
	pattern("size", "medium", `средн[а-я]*(?: размер| габарит| величин| роста|ую|его|ий|яя)`),
	pattern("size", "large", `крупн|больш(?:ую|ого|ой|ая|их)|гигантск`),
	pattern("vaccinated", "yes", `привит|вакцинирован|с привив|с вакцин|прививк[а-я]* обязательн`),
	pattern("vaccinated", "no", `без привив|без вакцин|непривит|невакцинирован`),
	pattern("sterilized", "yes", `стерилизован|кастрирован|стерилизац[а-я]* обязательн`),
	pattern("sterilized", "no", `без стерилизац|без кастрац|нестерилизован|некастрирован`),
}
var negBefore = regexp.MustCompile(`(?:^|\s)(?:не|не хочу|не нужна|не нужен|не нужно|кроме|исключи|только не|не очень|не слишком|не хочу слишком)\s+$`)
var clearWords = map[string][]string{
	"type":       {"любой вид", "любого вида", "вид не важ", "вид неваж", "категория не важ", "неважно кто", "все виды", "все категории"},
	"city":       {"город не важ", "город неваж", "любой город", "любом городе", "все города", "город любой", "город: не важно", "без привязки к городу", "без ограничения по городу", "в любом городе"},
	"size":       {"размер любой", "любой размер", "любого размера", "размер не важ", "размер неваж", "без разницы размер", "размер: не важно", "без ограничений по размеру"},
	"sex":        {"пол не важ", "пол неваж", "любой пол", "пол любой", "без разницы пол", "пол: не важно", "пол без разницы", "любого пола", "неважно какого пола", "можно и мальчика и девочку", "можно и девочку и мальчика", "мальчика или девочку", "девочку или мальчика"},
	"activity":   {"любая активность", "любой характер", "любого характера", "активность не важ", "активность неваж", "характер не важ", "характер неваж", "активность любая"},
	"breed":      {"порода не важ", "порода неваж", "любая порода", "любой породы", "порода любая", "без разницы порода"},
	"vaccinated": {"прививки не важ", "прививки неваж", "прививки необяз", "вакцинация не важ", "вакцинация неваж"},
	"sterilized": {"стерилизация не важ", "стерилизация неваж", "стерилизация необяз"},
}

func scalarSlots(s *State, t string) {
	found := map[string]string{}
	position := map[string]int{}
	for _, p := range criteriaRE {
		at := p.pattern.FindStringIndex(t)
		if at == nil {
			continue
		}
		prefix := t[:at[0]]
		if p.key == "activity" && p.value == "high" && has(prefix, "умеренн", "в меру", "средняя", "средней", "среднюю") {
			continue
		}
		if p.key == "size" && p.value == "small" && has(t, "котен", "котят", "щен") && !has(t, "размер", "выраст", "небольшой пород") {
			continue
		}
		if p.key == "size" && p.value == "medium" && has(t, "среднюю актив", "средней актив", "средняя актив", "средний возраст", "среднего возраст") {
			continue
		}
		neg := negBefore.MatchString(strings.TrimSpace(prefix) + " ")
		value := p.value
		if neg {
			switch p.key {
			case "sex":
				if value == "male" {
					value = "female"
				} else {
					value = "male"
				}
				neg = false
			case "vaccinated", "sterilized":
				if value == "yes" {
					value = "no"
				} else {
					value = "yes"
				}
				neg = false
			}
		}
		if prev, ok := found[p.key]; ok && prev != value {
			if has(t, " а ", "вместо", "лучше", "нет,", "точнее", "вернее") {
				if position[p.key] > at[0] {
					continue
				}
			} else if !has(t, "или", " и ") {
				s.ask(p.key, "Я вижу разные пожелания. Какое из них оставить?")
				return
			} else {
				s.waive(p.key)
				continue
			}
		}
		found[p.key] = value
		position[p.key] = at[0]
		s.set(p.key, value, softAt(t, at[0]), neg)
	}
}

var (
	cityWords   = map[string]string{"питер": "Санкт-Петербург", "мск": "Москва", "спб": "Санкт-Петербург", "нижний новгород": "Нижний Новгород", "нижнем новгород": "Нижний Новгород", "самар": "Самара", "сочи": "Сочи", "краснодар": "Краснодар", "челябинск": "Челябинск", "омске": "Омск", "уфе": "Уфа", "воронеж": "Воронеж", "пермь": "Пермь", "перми": "Пермь", "ростов-на-дону": "Ростов-на-Дону", "томск": "Томск", "красноярск": "Красноярск"}
	descriptors = regexp.MustCompile(`ласков|добр|спутник|компаньон|пробеж|бегать|бега|бегу|любил|любящ|путешеств|гуля|прогул|тих[оуа]|нежн|ненавязчив|самостоятел|общител|дружелюб|друж[а-я]* с|гулят|диван|рядом|компьютер|ноутбук|колен|работ[а-я]* из дома|не треб|вниман|не шум|не лая|не мяук|не линя|рук[ахи]|за городом|в поход|играт|в движении|спортивн|охраня|походов|лотк|ходит в|шерст|рыж|черн[а-я]* |белую|без шерсти|стресс|повод[ок]|обним|дрессир|умн[а-я]* |на ручк|одиночеств`)
	typeNouns   = regexp.MustCompile(`(?:^|[^\pL])(кош[а-я]*|кот[а-я]*|щен[а-я]*|собак[а-я]*|пес|пса|кролик[а-я]*|птиц[а-я]*|хомяк[а-я]*)`)
)

func location(s *State, t string, pets []model.Pet) {
	best, city := -1, ""
	// Rightmost explicit location wins when the user corrects a city.
	try := func(alias, canonical string) {
		if alias == "" {
			return
		}
		pos := strings.LastIndex(t, alias)
		if pos >= 0 && pos > best {
			best, city = pos, canonical
		}
	}
	for _, p := range pets {
		place := strings.TrimSpace(p.Details.Location)
		if len([]rune(place)) > 2 {
			try(normalized(place), place)
		}
	}
	for _, c := range cityAliases {
		try(c.alias, c.name)
	}
	for alias, val := range cityWords {
		try(alias, val)
	}
	if city == "" {
		if m := cityRE.FindStringSubmatch(t); len(m) > 1 {
			city = strings.TrimSpace(m[1])
			best = strings.Index(t, city)
		}
	}
	if city != "" && best >= 0 {
		s.set("city", city, softAt(t, best), negBefore.MatchString(t[:best]) || strings.HasSuffix(t[:best], "не в "))
	}
}
func desiredKind(s *State, t string) {
	text := t
	if has(text, "не ", "вместо ", "лучше ", "передумал", "теперь ", "точнее ") {
		for _, sep := range []string{" а ", " лучше ", " теперь ", " точнее ", "на самом деле ", "нет, "} {
			if i := strings.Index(text, sep); i >= 0 {
				if _, ok := requestedCategory(text[i+len(sep):]); ok {
					text = text[i+len(sep):]
				}
			}
		}
	}
	typ, ok := requestedCategory(text)
	if !ok {
		return
	}
	if typ == "" {
		s.ask("type", "Какой вид питомца показать первым?")
		return
	}
	if s.Hard.Filters.Type != typ {
		s.clear("name")
		s.clear("breed")
		if s.Hard.Filters.Type != "" {
			s.clear("age")
			s.Semantic = ""
		}
	}
	soft, neg := false, false
	if i := typeNouns.FindStringSubmatchIndex(text); i != nil {
		soft = softAt(text, i[2])
		neg = negBefore.MatchString(text[:i[2]])
		if has(text[:i[2]], "желательно", "лучше", "в идеале") && !has(strings.TrimSpace(text[:i[2]]), "желательно именно") && len(strings.Fields(text[:i[2]])) > 1 {
			soft = false
		}
	}
	s.set("type", typ, soft, neg)
}
func identifiers(s *State, t string, pets []model.Pet) {
	directName := has(t, "по имени", "по кличке", "кличка", "с именем", "зовут", "найди ", "покажи ") || len(strings.Fields(t)) < 3
	var name, breed string
	for _, p := range pets {
		if directName && mentioned(t, p.Name) && len(p.Name) > len(name) {
			name = p.Name
		}
		b := normalized(p.Breed)
		if len([]rune(b)) >= 4 && !has(b, "беспород", "метис") && strings.Contains(t, b) && len(b) > len(breed) {
			breed = b
		}
	}
	if name != "" {
		s.set("name", name, false, false)
	}
	if breed != "" && breed != normalized(model.PetCategoryLabels[s.Hard.Filters.Type]) {
		at := strings.Index(t, breed)
		s.set("breed", breed, softAt(t, at), negBefore.MatchString(t[:at]))
	}
}
func applySlots(s *State, t string, pets []model.Pet, pending string) {
	cleaned := person(s, t, pending)
	location(s, t, pets)
	target := targetText(s, cleaned)
	desiredKind(s, target)
	if s.Clarify != "" {
		return
	}
	scalarSlots(s, target)
	if s.Clarify != "" {
		return
	}
	s.age(target)
	if s.Clarify != "" {
		return
	}
	identifiers(s, target, pets)
	for key, words := range clearWords {
		if has(t, words...) {
			s.waive(key)
		}
	}
	if descriptors.MatchString(t) && !has(t, "могу гулять", "готов гулять", "готова гулять", "часов в день", "работаю из дома", "гуляю по", "гулять могу") {
		s.Semantic = clip(t, 350)
	}
}
