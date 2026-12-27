package assistant

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/tkachevamaria/petmatch/backend/internal/model"
)

func fixtures() []model.Pet {
	return []model.Pet{
		{ID: 1, Name: "Тишка", Type: "cat", Age: 0, Details: model.PetDetails{AgeMonths: 3, Sex: "male", Size: "small", Activity: "high"}},
		{ID: 2, Name: "Мия", Type: "cat", Age: 1, Details: model.PetDetails{Sex: "female", Size: "small", Activity: "low"}},
		{ID: 3, Name: "Рич", Type: "dog", Age: 2, Details: model.PetDetails{Sex: "male", Size: "large", Activity: "high"}},
		{ID: 4, Name: "Персик", Type: "cat", Age: 0, Details: model.PetDetails{AgeMonths: 4, Sex: "male", Size: "small", Activity: "high"}},
	}
}
func TestCatalogFilters(t *testing.T) {
	for _, tc := range []struct {
		q    string
		want []int
	}{
		{"Хочу котёнка-мальчика до 6 месяцев", []int{1, 4}},
		{"Ищу спокойную кошку", []int{2}},
		{"Хочу собаку-мальчика", []int{3}},
		{"Хочу котёнка до 2 месяцев", []int{}},
		{"Хочу кошку-мальчика до года", []int{1, 4}},
		{"Хочу привитого котёнка", []int{}},
	} {
		r := Respond(context.Background(), Config{}, []Message{{Role: "user", Content: tc.q}}, fixtures())
		if len(r.Pets) != len(tc.want) {
			t.Fatalf("%s: got %+v", tc.q, r)
		}
		for i, p := range r.Pets {
			if p.ID != tc.want[i] {
				t.Fatalf("%s: unexpected pet %d", tc.q, p.ID)
			}
		}
	}
}
func TestFollowup(t *testing.T) {
	r := Respond(context.Background(), Config{}, []Message{{Role: "user", Content: "Хочу кошку"}, {Role: "assistant", Content: "Уточните пол"}, {Role: "user", Content: "Мальчика, до 6 месяцев"}}, fixtures())
	if len(r.Pets) != 2 || r.Pets[0].ID != 1 || r.Pets[1].ID != 4 {
		t.Fatalf("%+v", r)
	}
}
func TestTimeoutUsesCatalog(t *testing.T) {
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(100 * time.Millisecond)
		fmt.Fprint(w, "late")
	}))
	defer mock.Close()
	res := Respond(context.Background(), Config{Key: "test", BaseURL: mock.URL, Model: "openrouter/free", Timeout: 10 * time.Millisecond}, []Message{{Role: "user", Content: "Хочу собаку"}}, fixtures())
	if res.Provider != "catalog" || len(res.Pets) != 1 || res.Pets[0].ID != 3 {
		t.Fatalf("%+v", res)
	}
}

func TestExtendedCategories(t *testing.T) {
	for _, tc := range []struct{ q, typ string }{
		{"Хочу кролика", "rabbit"}, {"Ищу морскую свинку", "guinea_pig"}, {"Хочу хомячка", "hamster"}, {"Мне нужна декоративная крыса", "rat"}, {"Ищу мышку", "mouse"}, {"Хочу шиншиллу", "chinchilla"}, {"Ищу дегу", "degu"}, {"Хочу хорька", "ferret"}, {"Ищу ёжика", "hedgehog"}, {"Хочу попугая", "bird"}, {"Хочу рыбку", "fish"}, {"Ищу черепаху", "turtle"}, {"Хочу геккона", "reptile"}, {"Ищу аксолотля", "amphibian"}, {"Хочу улитку", "invertebrate"}, {"Хочу мини-пига", "mini_pig"}, {"Хочу другого питомца", "other"},
	} {
		got, found := requestedCategory(tc.q)
		if !found || got != tc.typ {
			t.Fatalf("%s: %s %t", tc.q, got, found)
		}
		data := append(fixtures(), model.Pet{ID: 91, Name: "Новый питомец", Type: tc.typ, Age: 1})
		result := Respond(context.Background(), Config{}, []Message{{Role: "user", Content: tc.q}}, data)
		if len(result.Pets) != 1 || result.Pets[0].ID != 91 {
			t.Fatalf("%s: %+v", tc.q, result)
		}
	}
}
