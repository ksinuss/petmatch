package assistant

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/tkachevamaria/petmatch/backend/internal/model"
)

func resetWords(t string) bool {
	if has(t, "не сбрасы", "не начина", "не очищ", "не удаля") {
		return false
	}
	return t == "сброс" || t == "сначала" || t == "заново" || t == "новый поиск" || has(t, "сбрось поиск", "сбросить поиск", "сбросить фильтр", "сбрось фильтр", "очисти историю чата", "сбрось все", "забудь все", "новый диалог", "начать сначала", "давай сначала") ||
		(has(t, "начнем сначала", "начнем заново", "начать заново") && !has(t, "ищу", "хочу", "найди", "покажи"))
}

var (
	numberOrdinal = regexp.MustCompile(`(?:^|\s)([1-4])(?:-(?:ю|го|й|я|ый|ое))?(?:$|\s|,|\.|\?)`)
	ordinalWord   = regexp.MustCompile(`(?:^|[^\pL])((?:перв|втор|трет|четверт|последн)[а-я]+)(?:$|[^\pL])`)
	nameDelim     = regexp.MustCompile(`[^\pL\d]+`)
)

func uniqueAppend(list []int, id int) []int {
	if id > 0 && !slices.Contains(list, id) {
		return append(list, id)
	}
	return list
}

// Name references use original names and common Russian inflections. Several
// equally plausible pets must be disambiguated rather than selected silently.
func mentioned(t, name string) bool {
	n := normalized(name)
	if n == "" || len([]rune(n)) < 2 {
		return false
	}
	if !has(t, "по имени", "по кличке", "кличка", "зовут") {
		for _, label := range model.PetCategoryLabels {
			if normalized(label) == n {
				return false
			}
		}
	}
	if (n == "том" || n == "рада" || n == "ума" || n == "мира" || n == "мила" || n == "макс") && !has(t, "по имени", "кличк", "про ", "анкет", "питомц", "сравн", "владельц", "заявк", "познаком") {
		return false
	}
	wanted := []string{n}
	if len([]rune(n)) > 2 {
		switch {
		case strings.HasSuffix(n, "а"):
			base := strings.TrimSuffix(n, "а")
			wanted = append(wanted, base+"у", base+"ы", base+"и", base+"ой", base+"е")
		case strings.HasSuffix(n, "я"):
			base := strings.TrimSuffix(n, "я")
			wanted = append(wanted, base+"ю", base+"и", base+"ей", base+"е")
		case !strings.ContainsRune("оиуюэе", []rune(n)[len([]rune(n))-1]):
			wanted = append(wanted, n+"а", n+"у", n+"ом", n+"е")
		}
	}
	full := " " + strings.Join(nameDelim.Split(t, -1), " ") + " "
	for _, w := range wanted {
		if strings.Contains(full, " "+w+" ") {
			return true
		}
	}
	return false
}
func referenceIDs(t string, prev State, pets []model.Pet, compare bool) ([]int, bool) {
	var selected []int
	var invalid bool
	last := prev.Last
	addIndex := func(i int) {
		if i < 0 || i >= len(last) {
			invalid = true
			return
		}
		selected = uniqueAppend(selected, last[i])
	}
	for _, m := range explicitID.FindAllStringSubmatch(t, -1) {
		id, _ := strconv.Atoi(m[1])
		selected = uniqueAppend(selected, id)
	}
	if len(selected) == 0 {
		switch {
		case compare && has(t, "первых двух", "первые две", "первые два", "первых 2", "первые 2", "первых двоих", "первых 2-х"):
			addIndex(0)
			addIndex(1)
		case compare && has(t, "последних двух", "последние две", "последние 2", "последних 2", "двух последних"):
			addIndex(len(last) - 2)
			addIndex(len(last) - 1)
		case compare && has(t, "первых трех", "первые три", "первых 3"):
			addIndex(0)
			addIndex(1)
			addIndex(2)
		default:
			for _, w := range strings.FieldsFunc(t, func(r rune) bool { return !unicode.IsLetter(r) }) {
				switch {
				case strings.HasPrefix(w, "перв"):
					addIndex(0)
				case strings.HasPrefix(w, "втор"):
					addIndex(1)
				case strings.HasPrefix(w, "трет"):
					addIndex(2)
				case strings.HasPrefix(w, "четверт"):
					addIndex(3)
				case strings.HasPrefix(w, "последн") && !compare || compare && has(w, "последнего", "последнюю", "последний"):
					addIndex(len(last) - 1)
				}
			}
			if !has(t, "год", "лет", "месяц", "мес.", "час", "минут") && ageRangeRE.FindString(t) == "" {
				for _, m := range numberOrdinal.FindAllStringSubmatch(t, -1) {
					i, _ := strconv.Atoi(m[1])
					addIndex(i - 1)
				}
			}
		}
	}
	if len(selected) == 0 && !invalid {
		for _, p := range pets {
			if mentioned(t, p.Name) {
				selected = uniqueAppend(selected, p.ID)
			}
		}
		if len(selected) > 1 {
			recent := []int{}
			for _, id := range last {
				if slices.Contains(selected, id) {
					recent = append(recent, id)
				}
			}
			if len(recent) > 0 && !compare || len(recent) >= 2 && compare {
				selected = recent
			}
		}
	}
	if len(selected) == 0 && !invalid {
		if compare {
			selected = slices.Clone(last)
		} else if len(prev.Selected) == 1 {
			selected = slices.Clone(prev.Selected)
		} else if len(last) == 1 {
			selected = slices.Clone(last)
		}
	}
	return selected, invalid
}

func handleReference(s *State, prev State, t string, pets []model.Pet, hint string) bool {
	compare := has(t, "сравн", "чем отлич", "разница между", "кого из них", "кто из них", "кто больше под", "кто лучше под", "что лучше", "кто мне больше", "кто мне лучше")
	more := has(t, "покажи еще", "покажи других", "покажи следующ", "дай еще", "давай еще", "есть еще", "кого еще", "какие еще", "другие вариант", "следующие анк", "следующего", "других питом", "что еще", "еще вариант") || t == "еще" || t == "дальше" || t == "другие"
	ref := ordinalWord.MatchString(t) || explicitID.MatchString(t)
	switch {
	case (ref || len(prev.Last) > 0) && has(t, "как с ним связаться", "как с ней связаться", "связаться с ним", "связаться с ней", "напиши владельцу", "связаться с хозяином", "как написать", "хочу написать", "с кем связаться"):
		s.Action = "get_shelter"
	case has(t, "как ухаж", "чем кормить", "как кормить", "что нужно куп", "что купить", "подготовить дом", "подготовить квартир", "как подготовить", "что нужно для", "как приуч", "адаптац", "какие документы", "сколько раз корм", "что подготовить", "как содержать", "как помочь привык", "что спросить", "первое время", "как подать заявку", "как оформить заявку", "как работает", "как взять из приюта", "как забрать", "как проходит знаком", "как перевозить", "как познакомить", "первый день", "к ветеринар", "заболел", "заболела", "срочная помощь"):
		s.Action = "care_advice"
		return true
	case compare:
		s.Action = "compare_pets"
	case has(t, "почему", "за что", "объясни", "на каком основании", "чем подход", "совместимость", "насколько подход", "подойдет ли", "подходит ли") && !has(t, "почему нет", "почему не наш"):
		s.Action = "explain_recommendation"
	case has(t, "владел", "владель", "приют", "хозяин", "хозяев", "куратор") && has(t, "кто", "где", "покажи", "расскажи", "связаться", "контакт", "профил", "перейти", "открой", "написать", "чей") && !has(t, "из приюта", "из приютов", "частного владельца"):
		s.Action = "get_shelter"
	case has(t, "не хочу знаком", "не отправ", "не надо заяв", "не подавай", "не оформляй"):
		s.ask("", "Заявка не отправлена. Продолжить подбор?")
		return true
	case has(t, "заявк", "познакомиться", "знакомство", "хочу взять", "хочу забрать", "напиши хозяину") && !has(t, "мои заявки", "есть заяв", "статус заявки", "отменить заяв"):
		s.Action = "prepare_request"
	case has(t, "не понрав", "не подходит", "не устраив", "не нрав", "пропусти эту", "пропусти его", "пропусти ее", "убери перв", "убери втор", "убери трет", "убери четвер"):
		s.Action = "negative_feedback"
	case has(t, "подробн", "расскажи про", "расскажи о ", "о нем", "о ней", "открой анкет", "информаци", "как зовут", "какой возраст у", "какого возраста", "сколько ему", "сколько ей", "что известно про", "покажи анкету", "что можешь сказать") ||
		ref && !has(t, "первый питомец", "первого питомца", "первая собака", "первую собаку", "первый раз", "первая кошка", "первую кошку", "первый кот", "первый опыт", "нет опыта", "без опыта", "впервые", "последних питомцев"):
		s.Action = "get_details"
	case more:
		if _, ok := requestedCategory(t); ok || ageSingleRE.MatchString(t) || has(t, "спокойн", "активн", "крупн", "небольш", "моложе", "младше", "старше", "мальчик", "девочк", "помладше", "постарше", "город", "москв", "казан", "питер") {
			return false
		}
		s.Action = "show_more"
		return true
	case hint == "care_advice" && !has(t, "хочу", "ищу", "найди", "подбери", "покажи", "необходим", "нужен", "нужна"):
		s.Action = "care_advice"
		return true
	default:
		return false
	}
	// A category such as «с кошкой» describes a search even if the previous
	// page had only one card or a pet happens to be named «Кошка».
	if !ref && (s.Action == "prepare_request" || s.Action == "get_details") && !has(t, "по имени", "по кличке", "заявк", "с ней", "с ним") {
		if _, ok := requestedCategory(t); ok && has(t, "хочу познакомиться с ", "хочу взять ", "хочу забрать ", "покажи анкету ") {
			return false
		}
	}
	ids, bad := referenceIDs(t, prev, pets, compare)
	if s.Action == "negative_feedback" {
		for _, id := range ids {
			s.ExcludedIDs = uniqueAppend(s.ExcludedIDs, id)
		}
		if len(ids) == 0 && !bad && has(t, "все", "никто", "никого", "ничего", "ни один", "ни одна") {
			for _, id := range prev.Last {
				s.ExcludedIDs = uniqueAppend(s.ExcludedIDs, id)
			}
		}
		if bad {
			s.ask("", "Какую анкету вы хотите пропустить? Уточните имя или номер.")
		}
		s.Selected = ids
		return true
	}
	if compare && len(ids) == 0 && s.Scope == "favorites" && has(t, "избранн") && !bad {
		return true
	}
	if bad || len(ids) == 0 || compare && (len(ids) < 2 || len(ids) > 4) || !compare && len(ids) > 1 {
		if compare {
			s.ask("", "Какие две–четыре анкеты сравнить? Уточните клички или номера карточек.")
		} else {
			s.ask("", "О ком из питомцев речь? Назовите кличку или номер карточки.")
		}
		return true
	}
	s.Selected = ids
	return true
}
