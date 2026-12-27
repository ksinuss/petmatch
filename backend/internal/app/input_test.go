package app_test

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDecisionRequiresAnExplicitBoolean(t *testing.T) {
	h := newServer(t)
	o, u := newClient(t, h), newClient(t, h)
	o.register("owner@input.test", "Приют", "shelter")
	uid := u.register("user@input.test", "Аня", "user")
	code, p, _ := o.do("POST", "/pets", map[string]any{"name": "Барсик", "type": "cat", "adoption_mode": "strict"})
	if code != 201 {
		t.Fatal(code)
	}
	pid := num(p, "id")
	for _, bad := range []map[string]any{{"pet_id": pid}, {"pet_id": pid, "is_like": nil}} {
		if c, b, _ := u.do("POST", "/swipes", bad); c != 400 || b["code"] != "invalid_input" {
			t.Fatal(c, b)
		}
	}
	if c, b, _ := u.do("POST", "/swipes", map[string]any{"pet_id": pid, "is_like": true}); c != 200 || b["status"] != "new" {
		t.Fatal(c, b)
	}
	if c, b, _ := o.do("POST", "/owner-swipes", map[string]any{"pet_id": pid, "user_id": uid}); c != 400 || b["code"] != "invalid_input" {
		t.Fatal(c, b)
	}
	if c, b, _ := o.do("POST", "/owner-swipes", map[string]any{"pet_id": pid, "user_id": uid, "is_like": true}); c != 200 || b["status"] != "approved" {
		t.Fatal(c, b)
	}
}

func TestMalformedBodyCannotWriteProfile(t *testing.T) {
	u := newClient(t, newServer(t))
	u.register("user@body.test", "Аня", "user")
	for i, b := range []string{"null", `{"housing":"Дом"}{}`, `{"housing":"Дом"}oops`, `{}` + strings.Repeat(" ", 1<<20)} {
		req := httptest.NewRequest("PUT", "/me/details", strings.NewReader(b))
		req.Header.Set("Authorization", "Bearer "+u.token)
		req.Header.Set("Content-Type", "application/json")
		if c, v, _ := u.serve(req); c != 400 || v["code"] != "invalid_input" {
			t.Fatal(i, c, v)
		}
	}
	if c, v, _ := u.do("GET", "/me/details", nil); c != 200 || v["housing"] != nil {
		t.Fatal(c, v)
	}
}

func TestPasswordLengthCountsCharactersAndBytes(t *testing.T) {
	u := newClient(t, newServer(t))
	for i, pw := range []string{"кот", strings.Repeat("я", 37)} {
		if c, v, _ := u.do("POST", "/auth/register", map[string]string{"email": fmt.Sprintf("user%d@body.test", i), "password": pw, "role": "user", "display_name": "Анна"}); c != 400 || v["code"] != "invalid_input" {
			t.Fatal(c, v)
		}
	}
}
