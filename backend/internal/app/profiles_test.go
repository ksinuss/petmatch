package app_test

import (
	"bytes"
	"fmt"
	"mime/multipart"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDetailedProfilesAndNavigation(t *testing.T) {
	h := newServer(t)
	owner, person, stranger := newClient(t, h), newClient(t, h), newClient(t, h)
	oid := owner.register("owner@profiles.test", "Приют", "shelter")
	uid := person.register("person@profiles.test", "Анна", "user")
	stranger.register("stranger@profiles.test", "Другой", "user")
	profilePath := fmt.Sprintf("/users/%d", uid)
	// Existing/private fields do not become public without permission.
	code, _, _ := person.do("PUT", "/me/details", map[string]string{"occupation": "Студент", "interests": "Животные", "housing": "Квартира", "time_alone": "До 2 часов", "private_notes": "Личное"})
	if code != 200 {
		t.Fatalf("profile save: %d", code)
	}
	code, u, _ := owner.do("GET", profilePath, nil)
	if code != 200 || u["display_name"] != "Анна" || u["email"] != nil || u["password_hash"] != nil {
		t.Fatalf("public profile: %d %v", code, u)
	}
	d := u["details"].(map[string]any)
	if d["occupation"] != "Студент" || d["housing"] != nil || d["private_notes"] != nil {
		t.Fatalf("private leak or missing public field: %v", d)
	}
	// A partial update retains fields already saved.
	code, _, _ = person.do("PUT", "/me/details", map[string]string{"share_lifestyle": "yes"})
	if code != 200 {
		t.Fatal(code)
	}
	_, u, _ = owner.do("GET", profilePath, nil)
	d = u["details"].(map[string]any)
	if d["housing"] != "Квартира" || d["time_alone"] != "До 2 часов" || d["private_notes"] != nil {
		t.Fatalf("sharing: %v", d)
	}
	_, mine, _ := person.do("GET", "/me/details", nil)
	if mine["private_notes"] != "Личное" || mine["occupation"] != "Студент" {
		t.Fatalf("own profile: %v", mine)
	}
	person.do("PUT", "/me/details", map[string]string{"share_lifestyle": "no"})
	_, u, _ = owner.do("GET", profilePath, nil)
	if u["details"].(map[string]any)["housing"] != nil {
		t.Fatal("sharing disabled but still public")
	}
	if code, _, _ := person.do("PUT", "/me/details", map[string]string{"invalid_field": "x"}); code != 400 {
		t.Fatalf("invalid field accepted: %d", code)
	}
	// Authenticated avatar upload: validated photo, persisted on self and public endpoints.
	upload := func(c *client, data []byte) (int, map[string]any) {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		fw, _ := mw.CreateFormFile("photo", "avatar.png")
		fw.Write(data)
		mw.Close()
		req := httptest.NewRequest("POST", "/me/avatar", &buf)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		req.Header.Set("Authorization", "Bearer "+c.token)
		code, obj, _ := c.serve(req)
		return code, obj
	}
	if code, _ := upload(person, []byte("<html>bad</html>")); code != 400 {
		t.Fatalf("invalid image: %d", code)
	}
	code, av := upload(person, pngFile)
	if code != 201 || !strings.HasPrefix(av["avatar_url"].(string), "/uploads/") {
		t.Fatalf("avatar: %d %v", code, av)
	}
	_, u, _ = owner.do("GET", profilePath, nil)
	if u["avatar_url"] != av["avatar_url"] {
		t.Fatal("public avatar missing")
	}
	_, me, _ := person.do("GET", "/me", nil)
	if me["avatar_url"] != av["avatar_url"] {
		t.Fatal("own avatar missing")
	}
	// Create and edit complete pet record. A change does not replace the identity or application.
	payload := map[string]any{"name": "Тишка", "type": "cat", "age": 0, "description": "Демонстрационная анкета", "adoption_mode": "strict", "details": map[string]any{"age_months": 3, "coat": "Короткая", "vet_passport": "yes", "toilet": "Приучен к лотку", "alone": "До 2 часов", "ideal_family": "Спокойная семья", "special_care": "Нет особых потребностей"}}
	code, p, _ := owner.do("POST", "/pets", payload)
	if code != 201 {
		t.Fatalf("create: %d %v", code, p)
	}
	pid := num(p, "id")
	petPath := fmt.Sprintf("/pets/%d", pid)
	_, p, _ = person.do("GET", petPath, nil)
	pd := p["details"].(map[string]any)
	if num(p, "owner_id") != oid || pd["coat"] != "Короткая" || pd["toilet"] != "Приучен к лотку" || pd["vet_passport"] != "yes" {
		t.Fatalf("pet fields missing: %v", p)
	}
	_, _, pets := person.do("GET", fmt.Sprintf("/users/%d/pets", oid), nil)
	if len(pets) != 1 || num(pets[0].(map[string]any), "id") != pid {
		t.Fatalf("owner pets: %v", pets)
	}
	code, a, _ := person.do("POST", "/adoption-requests", map[string]any{"pet_id": pid})
	if code != 201 || num(a, "match_id") != 0 {
		t.Fatalf("strict request: %d %v", code, a)
	}
	payload["name"] = "Тишка новый"
	payload["adoption_mode"] = "open"
	payload["details"].(map[string]any)["special_care"] = "Нужен уход"
	if code, _, _ := stranger.do("PUT", petPath, payload); code != 403 {
		t.Fatalf("stranger edit: %d", code)
	}
	code, p, _ = owner.do("PUT", petPath, payload)
	if code != 200 || num(p, "id") != pid || p["name"] != "Тишка новый" || p["details"].(map[string]any)["special_care"] != "Нужен уход" {
		t.Fatalf("edit: %d %v", code, p)
	}
	_, _, rows := owner.do("GET", "/adoption-requests", nil)
	r := rows[0].(map[string]any)
	if r["user_avatar"] != av["avatar_url"] || r["user_id"] != float64(uid) || r["adoption_mode"] != "strict" || r["chat_available"] != false || num(r, "id") != num(a, "id") {
		t.Fatalf("preserve strict request and avatar: %v", r)
	}
	payload["details"].(map[string]any)["special_care"] = strings.Repeat("x", 501)
	if code, _, _ := owner.do("PUT", petPath, payload); code != 400 {
		t.Fatalf("oversized details: %d", code)
	}
}
