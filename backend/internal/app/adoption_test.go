package app_test

import (
	"fmt"
	"testing"
)

func TestUnifiedAdoptionWorkflow(t *testing.T) {
	h := newServer(t)
	owner, user, stranger := newClient(t, h), newClient(t, h), newClient(t, h)
	owner.register("shelter@flow.test", "Приют", "shelter")
	user.register("user@flow.test", "Анна", "user")
	stranger.register("stranger@flow.test", "Чужой", "user")
	for _, mode := range []string{"open", "strict"} {
		t.Run(mode, func(t *testing.T) {
			code, p, _ := owner.do("POST", "/pets", map[string]any{"name": "Тест " + mode, "type": "cat", "age": 0, "adoption_mode": mode, "details": map[string]any{"sex": "male", "age_months": 3, "activity": "low"}})
			if code != 201 {
				t.Fatalf("pet %d %v", code, p)
			}
			pid := num(p, "id")
			code, r, _ := user.do("POST", "/swipes", map[string]any{"pet_id": pid, "is_like": true})
			if code != 200 {
				t.Fatalf("like %d %v", code, r)
			}
			rid := num(r, "request_id")
			mid := num(r, "match_id")
			if (mode == "strict" && mid != 0) || (mode == "open" && mid == 0) {
				t.Fatalf("wrong match %v", r)
			}
			for _, c := range []*client{user, owner} {
				_, _, rows := c.do("GET", "/adoption-requests", nil)
				found := false
				for _, row := range rows {
					a := row.(map[string]any)
					if num(a, "id") == rid {
						found = true
						if num(a, "match_id") != mid {
							t.Fatalf("wrong list match %v", a)
						}
					}
				}
				if !found {
					t.Fatal("request not visible")
				}
			}
			path := fmt.Sprintf("/adoption-requests/%d/status", rid)
			chatPath := fmt.Sprintf("/adoption-requests/%d/chat", rid)
			if code, _, _ := stranger.do("POST", chatPath, nil); code != 404 {
				t.Fatalf("stranger opens application chat: %d", code)
			}
			for _, party := range []*client{user, owner} {
				got, res, _ := party.do("POST", chatPath, nil)
				if mode == "strict" {
					if got != 409 {
						t.Fatalf("protected chat opened before approval: %d %v", got, res)
					}
				} else if got != 200 || num(res, "match_id") != mid || res["chat_available"] != true {
					t.Fatalf("open application chat: %d %v", got, res)
				}
			}
			if code, _, _ := stranger.do("PUT", path, map[string]any{"status": "approved"}); code != 404 {
				t.Fatalf("stranger may approve: %d", code)
			}
			if mode == "strict" {
				if code, _, _ := owner.do("PUT", path, map[string]any{"status": "meeting"}); code != 409 {
					t.Fatalf("meeting before approval %d", code)
				}
				if code, _, _ := owner.do("PUT", fmt.Sprintf("/pets/%d/mode", pid), map[string]any{"adoption_mode": "open"}); code != 200 {
					t.Fatal("mode switch")
				}
				code, r, _ = user.do("POST", "/adoption-requests", map[string]any{"pet_id": pid})
				if code != 201 || num(r, "match_id") != 0 || num(r, "id") != rid {
					t.Fatalf("mode switch bypass %d %v", code, r)
				}
				code, r, _ = owner.do("PUT", path, map[string]any{"status": "approved"})
				if code != 200 || num(r, "match_id") == 0 {
					t.Fatalf("approval %d %v", code, r)
				}
				mid = num(r, "match_id")
			}
			for _, party := range []*client{user, owner} {
				for i := 0; i < 2; i++ {
					got, res, _ := party.do("POST", chatPath, nil)
					if got != 200 || num(res, "match_id") != mid {
						t.Fatalf("application chat %d %v", got, res)
					}
				}
			}
			code, r, _ = user.do("POST", "/adoption-requests", map[string]any{"pet_id": pid})
			if code != 201 || num(r, "id") != rid || num(r, "match_id") != mid {
				t.Fatalf("duplicate %d %v", code, r)
			}
			if code, _, _ := user.do("POST", "/messages", map[string]any{"match_id": mid, "text": "Здравствуйте"}); code != 201 {
				t.Fatalf("chat %d", code)
			}
			if code, _, _ := stranger.do("GET", fmt.Sprintf("/matches/%d/messages", mid), nil); code != 403 {
				t.Fatalf("stranger chat %d", code)
			}
			if code, _, _ := owner.do("PUT", path, map[string]any{"status": "declined"}); code != 200 {
				t.Fatalf("decline %d", code)
			}
			if code, _, _ := user.do("POST", chatPath, nil); code != 409 {
				t.Fatalf("declined application chat %d", code)
			}
			if code, _, _ := user.do("GET", fmt.Sprintf("/matches/%d/messages", mid), nil); code != 404 {
				t.Fatalf("declined chat %d", code)
			}
		})
	}
}
func TestAIApplicationAndAdoption(t *testing.T) {
	h := newServer(t)
	o, u := newClient(t, h), newClient(t, h)
	o.register("owner@ai.test", "Приют", "shelter")
	u.register("user@ai.test", "Анна", "user")
	_, p, _ := o.do("POST", "/pets", map[string]any{"name": "Котёнок", "type": "cat", "age": 0, "details": map[string]any{"sex": "male", "age_months": 3}})
	id := num(p, "id")
	// A prior pass must not hide an available animal from search.
	u.do("POST", "/swipes", map[string]any{"pet_id": id, "is_like": false})
	code, r, _ := u.do("POST", "/ai/chat", map[string]any{"messages": []map[string]string{{"role": "user", "content": "Хочу котёнка-мальчика до 6 месяцев"}}})
	if code != 200 || len(r["pets"].([]any)) != 1 {
		t.Fatalf("catalog after pass %d %v", code, r)
	}
	code, r, _ = u.do("POST", "/adoption-requests", map[string]any{"pet_id": id})
	if code != 201 || num(r, "match_id") == 0 {
		t.Fatalf("AI apply %d %v", code, r)
	}
	if code, _, _ := o.do("PUT", fmt.Sprintf("/adoption-requests/%d/status", num(r, "id")), map[string]any{"status": "adopted"}); code != 200 {
		t.Fatalf("adopt %d", code)
	}
	code, r, _ = u.do("POST", "/ai/chat", map[string]any{"messages": []map[string]string{{"role": "user", "content": "Хочу котёнка"}}})
	if code != 200 || len(r["pets"].([]any)) != 0 {
		t.Fatalf("adopted animal shown %d %v", code, r)
	}
}
