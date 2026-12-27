package assistant

import (
	"encoding/json"
	"maps"
	"slices"
	"testing"

	"github.com/tkachevamaria/petmatch/backend/internal/model"
)

func assertFields(t *testing.T, s State, want map[string]string) {
	t.Helper()
	got := s.Constraints()
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s expected %q, got %q; all %v clarification %q", k, v, got[k], got, s.Clarify)
		}
	}
}
func TestStatePending(t *testing.T) {
	for _, test := range []struct{ k, answer, v string }{
		{"sex", "Мальчик", "Мальчик"}, {"sex", "Девочка", "Девочка"},
		{"age", "До года", "До года"}, {"age", "От 1 до 3 лет", "1–3 года"}, {"age", "От 4 лет", "От 4 лет"},
		{"activity", "Умеренная активность", "Умеренная активность"}, {"activity", "Активный характер", "Высокая активность"}, {"activity", "Спокойный характер", "Спокойный характер"},
		{"size", "Небольшой размер", "Небольшой размер"}, {"size", "Средний размер", "Средний размер"}, {"size", "Крупный размер", "Крупный размер"},
	} {
		t.Run(test.answer, func(t *testing.T) {
			s := Advance(State{}, "Хочу собаку в Москве", nil, "")
			s.Pending = test.k
			x := Advance(s, test.answer, nil, "")
			if x.Clarify != "" {
				t.Error(x.Clarify)
			}
			assertFields(t, x, map[string]string{test.k: test.v, "type": "Собака", "city": "Москва"})
			waived := Advance(s, "Неважно", nil, "")
			if !slices.Contains(waived.Ignored, test.k) || waived.Constraints()[test.k] != "" {
				t.Errorf("missing waiver %v", waived)
			}
		})
	}
}
func TestStateUnderstanding(t *testing.T) {
	for _, test := range []struct {
		text  string
		slots map[string]string
	}{
		{"Хочу собаку от 2 до 5 лет", map[string]string{"type": "Собака", "age": "2–5 лет"}},
		{"Ищу котёнка-мальчика до 6 месяцев", map[string]string{"type": "Кошка", "age": "До 6 мес.", "sex": "Мальчик"}},
		{"Мне нужна только спокойная собака в Москве", map[string]string{"type": "Собака", "city": "Москва", "activity": "Спокойный характер"}},
		{"Я живу в Москве, у меня уже есть кот, хочу спокойную собаку", map[string]string{"type": "Собака", "cats": "Ладит с кошками", "dogs": "", "activity": "Спокойный характер"}},
		{"Я живу в Москве в небольшой квартире. Работаю из дома, у меня есть кошка. Хочу собаку от двух до пяти лет, желательно спокойную.", map[string]string{"type": "Собака", "city": "Москва", "age": "2–5 лет", "cats": "Ладит с кошками", "activity": "Желательно · Спокойный характер", "housing": "Живу в квартире", "size": ""}},
		{"Хочу небольшую собаку, желательно девочку, до трёх лет. Обязательно должна ладить с детьми.", map[string]string{"type": "Собака", "size": "Небольшой размер", "sex": "Желательно · Девочка", "age": "До 3 лет", "children": "Ладит с детьми"}},
		{"У меня маленький ребенок, ищу спокойную кошку", map[string]string{"type": "Кошка", "size": "", "children": "Ладит с детьми", "activity": "Спокойный характер"}},
		{"Я в маленькой квартире, работаю по 8 часов в день, у меня есть ребёнок. Хочу спокойную собаку небольшого размера.", map[string]string{"type": "Собака", "size": "Небольшой размер", "housing": "Живу в квартире", "children": "Ладит с детьми", "activity": "Спокойный характер", "alone_hours": "Один до 8 ч"}},
		{"Детей нет, кошек нет, есть собака. Нужен кот.", map[string]string{"type": "Кошка", "dogs": "Ладит с собаками", "cats": "", "children": ""}},
		{"Дома уже живёт кот, хочу пса который ладит с кошками", map[string]string{"type": "Собака", "cats": "Ладит с кошками", "dogs": ""}},
		{"Не кошку, а собаку, не мальчика, а девочку", map[string]string{"type": "Собака", "sex": "Девочка"}},
		{"Ищу собаку, только не крупную", map[string]string{"type": "Собака", "size": "Исключить · Крупный размер"}},
		{"Гулять могу от 30 до 60 минут, работаю по 8 часов. Ищу собаку.", map[string]string{"type": "Собака", "walk_minutes": "Прогулки 30 мин", "alone_hours": "Один до 8 ч"}},
		{"Могу гулять 1 час, питомец будет один 4 часа", map[string]string{"walk_minutes": "Прогулки 60 мин", "alone_hours": "Один до 4 ч"}},
		{"Сыну 3 года, хочу кошку в Питере", map[string]string{"type": "Кошка", "city": "Санкт-Петербург", "age": "", "children": "Ладит с детьми"}},
		{"Хочу кошку, не привитую и не стерилизованную", map[string]string{"vaccinated": "Без прививок", "sterilized": "Без стерилизации"}},
		{"Ищу взрослую собаку, живу в квартире, опыта нет", map[string]string{"age": "От года", "housing": "Живу в квартире", "experience": "Без опыта", "type": "Собака"}},
		{"Я веду активный образ жизни и хочу спокойную кошку", map[string]string{"type": "Кошка", "activity": "Спокойный характер", "lifestyle_activity": "Я активный человек"}},
		{"У меня нет опыта, ищу кошку для ребёнка", map[string]string{"type": "Кошка", "children": "Ладит с детьми", "experience": "Без опыта"}},
		{"Хочу крупную собаку, которая ладит с котами", map[string]string{"type": "Собака", "size": "Крупный размер", "cats": "Ладит с кошками"}},
		{"Мне нужна кошка из Казани от 4 месяцев до 2 лет", map[string]string{"type": "Кошка", "age": "4–35 мес.", "city": "Казань"}},
		{"Ищу взрослого кота в Новосибирске, желательно с прививками", map[string]string{"type": "Кошка", "age": "От года", "city": "Новосибирск", "vaccinated": "Желательно · С прививками"}},
		{"Хочу не активную, а спокойную собаку", map[string]string{"type": "Собака", "activity": "Спокойный характер"}},
		{"Хочу кошку в Санкт-Петербурге, желательно небольшую", map[string]string{"type": "Кошка", "city": "Санкт-Петербург", "size": "Желательно · Небольшой размер"}},
	} {
		t.Run(test.text, func(t *testing.T) {
			s := Advance(State{}, test.text, nil, "")
			if s.Clarify != "" {
				t.Errorf("Unexpected clarification: %s", s.Clarify)
			}
			assertFields(t, s, test.slots)
		})
	}
}
func TestStateReferences(t *testing.T) {
	pets := []model.Pet{{ID: 7, Name: "Нора"}, {ID: 4, Name: "Роза"}, {ID: 1, Name: "Рыжик"}, {ID: 21, Name: "Луна"}}
	p := Advance(State{}, "Покажи из избранного", pets, "")
	p.Shown = []int{9, 7, 4, 1, 21}
	p.Last = []int{7, 4, 1, 21}
	raw, _ := json.Marshal(p)
	for _, x := range []struct {
		q, action string
		ids       []int
	}{
		{"Сравни первых двух", "compare_pets", []int{7, 4}},
		{"Сравни вторую и третью", "compare_pets", []int{4, 1}},
		{"Сравни второго и последнего", "compare_pets", []int{4, 21}},
		{"Сравни последних питомцев", "compare_pets", p.Last},
		{"Сравни Нору и Луну", "compare_pets", []int{7, 21}},
		{"Сравни 2 и 4", "compare_pets", []int{4, 21}},
		{"Покажи еще", "show_more", nil},
		{"Открой анкету №21", "get_details", []int{21}},
		{"Покажи первого", "get_details", []int{7}},
		{"Подробнее о втором", "get_details", []int{4}},
		{"Расскажи подробнее про Рыжика", "get_details", []int{1}},
		{"Покажи владельца первого", "get_shelter", []int{7}},
		{"Почему ты выбрал вторую?", "explain_recommendation", []int{4}},
		{"Подготовь заявку на вторую", "prepare_request", []int{4}},
		{"С ним хочу познакомиться", "clarify", nil},
		{"Не понравился первый", "negative_feedback", []int{7}},
	} {
		t.Run(x.q, func(t *testing.T) {
			s := Advance(p, x.q, pets, "")
			if s.Action != x.action || !slices.Equal(s.Selected, x.ids) || s.Scope != "favorites" || !slices.Equal(s.Shown, p.Shown) {
				t.Errorf("got %+v", s)
			}
			check, _ := json.Marshal(p)
			if string(check) != string(raw) {
				t.Fatal("mutated previous state")
			}
		})
	}
}
func TestStateCorrections(t *testing.T) {
	p := Advance(State{}, "Нужна собака в Москве от 2 до 5 лет, желательно спокойная", nil, "")
	p.Shown = []int{9, 10}
	p = Advance(p, "Хотя можно и помоложе", nil, "")
	if len(p.Shown) != 0 || p.Hard.Filters.MinAgeMonths != nil || p.Hard.Filters.MaxAgeMonths == nil || *p.Hard.Filters.MaxAgeMonths != 71 {
		t.Fatal(p)
	}
	p = Advance(p, "А давай теперь девочку", nil, "")
	assertFields(t, p, map[string]string{"sex": "Девочка", "city": "Москва", "type": "Собака", "activity": "Желательно · Спокойный характер"})
	p = Advance(p, "Убрать условие: city", nil, "")
	assertFields(t, p, map[string]string{"sex": "Девочка", "city": "", "type": "Собака"})
	p = Advance(p, "Пол не важен", nil, "")
	assertFields(t, p, map[string]string{"sex": "", "type": "Собака"})
	if x := Advance(p, "А от 6 до 2 лет?", nil, ""); x.Clarify == "" {
		t.Fatal("bad age not detected")
	}
	if x := Advance(p, "Спасибо", nil, "prepare_request"); x.Action == "prepare_request" {
		t.Fatal("untrusted intent caused action")
	}
	if x := Advance(p, "Спасибо", nil, "reset_search"); x.Action == "reset_search" {
		t.Fatal("untrusted intent reset")
	}
	if x := Advance(p, "Давай начнем сначала", nil, ""); x.Action != "reset_search" || len(x.Constraints()) > 0 {
		t.Fatal(x)
	}
}

func TestStateClearOneFilter(t *testing.T) {
	prev := Advance(State{}, "Ищу собаку девочку до 5 лет в Москве, небольшую и спокойную", nil, "")
	prev.Hard.Filters.Breed = "метис"
	prev.Shown = []int{9, 10}
	for k, prompt := range map[string]string{
		"age": "Любой возраст", "city": "Любой город", "breed": "Любая порода",
		"activity": "Активность не важна", "size": "Размер не важен", "sex": "Пол не важен",
	} {
		expect := prev.Constraints()
		if expect[k] == "" {
			t.Fatal(k, "missing from initial query")
		}
		delete(expect, k)
		got := Advance(prev, prompt, nil, "")
		if !maps.Equal(got.Constraints(), expect) || len(got.Shown) > 0 || got.Clarify != "" {
			t.Errorf("%s: %v, want %v", prompt, got, expect)
		}
	}
	if x := Advance(prev, "Начать сначала", nil, ""); x.Action != "reset_search" || len(x.Constraints()) > 0 {
		t.Fatal(x)
	}
}

func TestStateCategoryNotName(t *testing.T) {
	pets := []model.Pet{{ID: 8, Name: "Кошка", Type: "cat"}}
	for _, prev := range []State{{}, {Last: []int{8}}} {
		s := Advance(prev, "Хочу познакомиться с кошкой из Москвы, квартира и 4 часа одна", pets, "")
		if s.Action != "find_pet" || len(s.Selected) > 0 {
			t.Fatal(s)
		}
		assertFields(t, s, map[string]string{"type": "Кошка", "city": "Москва", "alone_hours": "Один до 4 ч", "housing": "Живу в квартире", "name": ""})
	}
}
