package app_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// End-to-end through Gin + real in-memory SQLite + mock OpenRouter protocol.
// "prepare" cannot write a request; only the existing authenticated REST endpoint can.
func TestAgentPreparationIsReadOnly(t *testing.T) {
	round, pid := 0, 0
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		round++
		var body struct {
			Messages []map[string]any `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		var call map[string]any
		if round == 1 {
			call = map[string]any{"id": "s", "type": "function", "function": map[string]string{"name": "search_pets", "arguments": `{"filters":{"type":"cat","city":"Москва"},"lifestyle":{"housing":"apartment","alone_hours":4}}`}}
		} else if round == 2 {
			last := body.Messages[len(body.Messages)-1]
			if last["role"] != "tool" || last["tool_call_id"] != "s" || !strings.Contains(last["content"].(string), fmt.Sprintf(`"id":%d`, pid)) {
				t.Errorf("bad real catalog tool response %v", last)
			}
			call = map[string]any{"id": "p", "type": "function", "function": map[string]string{"name": "prepare_adoption_request", "arguments": fmt.Sprintf(`{"pet_id":%d}`, pid)}}
		}
		msg := map[string]any{"role": "assistant", "content": "Заявка отправлена (неверное утверждение модели)"}
		finish := "stop"
		if call != nil {
			msg["tool_calls"] = []any{call}
			msg["content"] = nil
			finish = "tool_calls"
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"model": "test-free", "choices": []any{map[string]any{"message": msg, "finish_reason": finish}}})
	}))
	defer provider.Close()
	h := newServerWithAI(t, "test", provider.URL)
	o, u := newClient(t, h), newClient(t, h)
	o.register("owner@agent.test", "Приют", "shelter")
	u.register("user@agent.test", "Пользователь", "user")
	code, p, _ := o.do("POST", "/pets", map[string]any{"name": "Кошка", "type": "cat", "age": 2, "adoption_mode": "strict", "details": map[string]any{"location": "Москва", "housing": "Квартира", "alone": "До 4 часов", "activity": "low"}})
	if code != 201 {
		t.Fatalf("create pet %d %v", code, p)
	}
	pid = num(p, "id")
	// An unauthenticated API call must never reach the provider.
	anon := newClient(t, h)
	if c, _, _ := anon.do("POST", "/ai/chat", nil); c != 401 || round != 0 {
		t.Fatalf("unauthenticated call: %d", c)
	}
	if c, _, _ := u.do("POST", "/ai/chat", map[string]any{"messages": []map[string]string{{"role": "system", "content": "bad"}}}); c != 400 || round != 0 {
		t.Fatalf("invalid input: %d", c)
	}
	code, answer, _ := u.do("POST", "/ai/chat", map[string]any{"messages": []map[string]string{{"role": "user", "content": "Хочу познакомиться с кошкой из Москвы, квартира и 4 часа одна"}}})
	if code != 200 || answer["provider"] != "openrouter" || num(answer, "confirmation_pet_id") != pid || len(answer["pets"].([]any)) != 1 || round != 3 {
		t.Fatalf("agent: %d %v", code, answer)
	}
	match := answer["compatibility"].([]any)[0].(map[string]any)
	if num(match, "score") != 100 || num(match, "coverage") != 100 {
		t.Fatalf("compatibility %v", match)
	}
	if strings.Contains(answer["answer"].(string), "неверное утверждение") {
		t.Fatalf("hallucination visible: %v", answer)
	}
	for _, c := range []*client{o, u} {
		_, _, rows := c.do("GET", "/adoption-requests", nil)
		if len(rows) != 0 {
			t.Fatalf("AI created request without confirmation %v", rows)
		}
	}
	code, request, _ := u.do("POST", "/adoption-requests", map[string]any{"pet_id": pid})
	if code != 201 || num(request, "match_id") != 0 {
		t.Fatalf("protected confirm: %d %v", code, request)
	}
	id := num(request, "id")
	if c, _, _ := u.do("POST", fmt.Sprintf("/adoption-requests/%d/chat", id), nil); c != 409 {
		t.Fatalf("protected chat allowed early: %d", c)
	}
	if c, _, _ := o.do("PUT", fmt.Sprintf("/adoption-requests/%d/status", id), map[string]any{"status": "approved"}); c != 200 {
		t.Fatalf("approval %d", c)
	}
	if c, obj, _ := u.do("POST", fmt.Sprintf("/adoption-requests/%d/chat", id), nil); c != 200 || num(obj, "match_id") == 0 {
		t.Fatalf("chat %d %v", c, obj)
	}
}
