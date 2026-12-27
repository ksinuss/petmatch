package app_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func sendAgentTurn(t *testing.T, u *client, revision int, text string) map[string]any {
	t.Helper()
	code, r, _ := u.do("POST", "/ai/chat", map[string]any{"revision": revision, "messages": []map[string]any{{"role": "user", "content": text}}})
	if code != 200 || num(r, "revision") != revision+1 {
		t.Fatalf("%s revision %d returned %d %v", text, revision, code, r["error"])
	}
	return r
}

func TestAgentMemoryRevisionIsolationAndClear(t *testing.T) {
	h := newServer(t)
	o, u, v := newClient(t, h), newClient(t, h), newClient(t, h)
	for _, method := range []string{"GET", "DELETE"} {
		if code, _, _ := v.do(method, "/ai/session", nil); code != 401 {
			t.Fatal(method, code)
		}
	}
	o.register("owner@session.test", "Приют", "shelter")
	u.register("user@session.test", "Аня", "user")
	v.register("other@session.test", "Соня", "user")
	id := recommendationPet(t, o, "Ласка", "cat", map[string]any{"activity": "low", "location": "Казань"})
	recommendationPet(t, o, "Рик", "dog", map[string]any{"activity": "low", "location": "Казань"})
	recommendationPet(t, o, "Снежок", "cat", map[string]any{"activity": "high", "location": "Москва"})
	first := sendAgentTurn(t, u, 0, "Ищу кошку в Казани")
	if len(first["pets"].([]any)) != 1 || num(first["pets"].([]any)[0].(map[string]any), "id") != id {
		t.Fatal("city + species")
	}
	if c, _, _ := u.do("POST", "/ai/chat", map[string]any{"revision": 0, "messages": []map[string]any{{"role": "user", "content": "Ищу собаку"}}}); c != 409 {
		t.Fatal(c)
	}
	if c, _, _ := u.do("DELETE", "/ai/session?revision=-3", nil); c != 400 {
		t.Fatal(c)
	}
	if c, _, _ := u.do("DELETE", "/ai/session?revision=0", nil); c != 409 {
		t.Fatal(c)
	}
	if c, r, _ := v.do("GET", "/ai/session", nil); c != 200 || num(r, "revision") != 0 || len(r["turns"].([]any)) != 0 {
		t.Fatal("cross-account memory")
	}
	next := sendAgentTurn(t, u, 1, "Любой город")
	if len(next["pets"].([]any)) != 2 {
		t.Fatal("remove city lost type", next["constraints"])
	}
	r := sendAgentTurn(t, u, 2, "Сравни первых двух")
	if r["comparison"] != true {
		t.Fatal("compare")
	}
	second := num(r["pets"].([]any)[1].(map[string]any), "id")
	r = sendAgentTurn(t, u, 3, "Подробнее о втором")
	if len(r["pets"].([]any)) != 1 || num(r["pets"].([]any)[0].(map[string]any), "id") != second {
		t.Fatal("reference lost")
	}
	r = sendAgentTurn(t, u, 4, "Подготовь заявку на первого")
	if num(r, "confirmation_pet_id") != second {
		t.Fatal("wrong confirmation target")
	}
	if _, _, req := u.do("GET", "/adoption-requests", nil); len(req) > 0 {
		t.Fatal("unexpected write")
	}
	if code, _, _ := u.do("POST", "/adoption-requests", map[string]any{"pet_id": second}); code != 201 {
		t.Fatal(code)
	}
	if c, s, _ := u.do("GET", "/ai/session", nil); c != 200 || len(s["turns"].([]any)) != 5 || s["turns"].([]any)[4].(map[string]any)["result"].(map[string]any)["confirmation_pet_id"] != nil {
		t.Fatal("repeated confirmation")
	}
	if c, s, _ := u.do("DELETE", "/ai/session?revision=5", nil); c != 200 || num(s, "revision") != 6 || len(s["turns"].([]any)) != 0 {
		t.Fatal("clear")
	}
	if _, _, req := u.do("GET", "/adoption-requests", nil); len(req) != 1 {
		t.Fatal("clear altered requests")
	}
	if c, _, _ := u.do("POST", "/ai/chat", map[string]any{"revision": 5, "messages": []map[string]any{{"role": "user", "content": "Кошки"}}}); c != 409 {
		t.Fatal("resurrection", c)
	}
}

func TestAgentBoundedHistoryAndGroundedGuidance(t *testing.T) {
	h := newServer(t)
	u := newClient(t, h)
	u.register("user@guides.test", "Олеся", "user")
	for i := 0; i < 13; i++ {
		r := sendAgentTurn(t, u, i, "Как подготовить дом для кошки?")
		if r["intent"] != "care_advice" || len(r["sources"].([]any)) < 1 {
			t.Fatal(r["answer"])
		}
	}
	if c, r, _ := u.do("GET", "/ai/session", nil); c != 200 || num(r, "revision") != 13 || len(r["turns"].([]any)) != 12 {
		t.Fatal("history limit")
	}
	r := sendAgentTurn(t, u, 13, "Какую дозировку лекарства дать кошке?")
	if !strings.Contains(r["answer"].(string), "ветеринар") || len(r["pets"].([]any)) != 0 {
		t.Fatal("unsafe advice")
	}
	sendAgentTurn(t, u, 14, "Начать сначала")
	if _, s, _ := u.do("GET", "/ai/session", nil); len(s["turns"].([]any)) != 1 {
		t.Fatal("reset")
	}
}

func TestAgentProviderCannotBypassFilters(t *testing.T) {
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Messages []map[string]any `json:"messages"`
		}
		if e := json.NewDecoder(r.Body).Decode(&in); e != nil {
			t.Error(e)
			return
		}
		last := in.Messages[len(in.Messages)-1]
		answer := map[string]any{"role": "assistant", "content": "Я отправила заявку на Ракету"}
		if last["role"] == "user" {
			answer["tool_calls"] = []any{map[string]any{"id": "c1", "type": "function", "function": map[string]string{"name": "search_pets", "arguments": `{"filters":{}}`}}}
		} else if strings.Contains(fmt.Sprint(last["content"]), "Ракета") {
			t.Error("disallowed candidate sent to provider")
		}
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": answer, "finish_reason": "stop"}}})
	}))
	defer provider.Close()
	h := newServerWithAI(t, "test", provider.URL)
	u, o := newClient(t, h), newClient(t, h)
	u.register("user@filter.test", "Юля", "user")
	o.register("owner@filter.test", "Приют", "shelter")
	recommendationPet(t, o, "Ракета", "dog", map[string]any{"activity": "high"})
	cat := recommendationPet(t, o, "Мышка", "cat", map[string]any{"activity": "low"})
	r := sendAgentTurn(t, u, 0, "Хочу спокойную кошку")
	cards := r["pets"].([]any)
	if len(cards) != 1 || num(cards[0].(map[string]any), "id") != cat || strings.Contains(r["answer"].(string), "Ракет") {
		t.Fatal("unverified filter or answer", r["answer"])
	}
}
