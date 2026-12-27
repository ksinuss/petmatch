package app_test

import (
	"bytes"
	"fmt"
	"mime/multipart"
	"net/http/httptest"
	"testing"

	"github.com/tkachevamaria/petmatch/backend/internal/model"
)

func TestAllCategoriesAndPagedCatalog(t *testing.T) {
	h := newServer(t)
	o, u := newClient(t, h), newClient(t, h)
	o.register("owner@categories.test", "Приют", "shelter")
	u.register("user@categories.test", "Анна", "user")
	ids := map[int]string{}
	for typ, label := range model.PetCategoryLabels {
		code, p, _ := o.do("POST", "/pets", map[string]any{"name": label, "type": typ, "age": 1, "details": map[string]any{"species": "Вид", "habitat": "Подготовленное жилище"}})
		if code != 201 || p["type"] != typ || p["details"].(map[string]any)["habitat"] != "Подготовленное жилище" {
			t.Fatalf("create category %s: %d %v", typ, code, p)
		}
		ids[num(p, "id")] = typ
	}
	if len(ids) != 19 {
		t.Fatal("expected 19 supported categories")
	}
	seen := map[int]bool{}
	for offset := 0; offset < 19; offset += 7 {
		code, _, rows := u.do("GET", fmt.Sprintf("/pets/feed?limit=7&offset=%d", offset), nil)
		if code != 200 || len(rows) > 7 {
			t.Fatalf("page %d: %d %v", offset, code, rows)
		}
		for _, row := range rows {
			id := num(row.(map[string]any), "id")
			if seen[id] || ids[id] == "" {
				t.Fatalf("invalid result %d", id)
			}
			seen[id] = true
		}
	}
	if len(seen) != 19 {
		t.Fatalf("missing records: %d", len(seen))
	}
	for _, url := range []string{"/pets/feed?limit=101", "/pets/feed?limit=0", "/pets/feed?offset=-1", "/pets/feed?offset=abc"} {
		if code, _, _ := u.do("GET", url, nil); code != 400 {
			t.Fatalf("invalid query %s: %d", url, code)
		}
	}
	if code, _, _ := u.do("POST", "/preferences", map[string]any{"preferred_type": "reptile", "min_age": 0, "max_age": 5}); code != 200 {
		t.Fatalf("new type preferences: %d", code)
	}
}

func TestShelterGalleryAndProfile(t *testing.T) {
	h := newServer(t)
	o, u, other := newClient(t, h), newClient(t, h), newClient(t, h)
	oid := o.register("owner@gallery.test", "Приют", "shelter")
	u.register("user@gallery.test", "Анна", "user")
	other.register("other@gallery.test", "Другой приют", "shelter")
	path := fmt.Sprintf("/users/%d/photos", oid)
	upload := func(c *client, endpoint string, data []byte) (int, map[string]any) {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		fw, _ := mw.CreateFormFile("photo", "photo.png")
		fw.Write(data)
		mw.Close()
		req := httptest.NewRequest("POST", endpoint, &buf)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		req.Header.Set("Authorization", "Bearer "+c.token)
		code, obj, _ := c.serve(req)
		return code, obj
	}
	if code, _ := upload(u, "/me/photos", pngFile); code != 403 {
		t.Fatalf("non-owner role upload: %d", code)
	}
	if code, _ := upload(o, "/me/photos", []byte("not image")); code != 400 {
		t.Fatalf("invalid gallery image: %d", code)
	}
	code, avatar := upload(o, "/me/avatar", pngFile)
	if code != 201 {
		t.Fatalf("avatar: %d", code)
	}
	code, p := upload(o, "/me/photos", pngFile)
	if code != 201 {
		t.Fatalf("gallery: %d %v", code, p)
	}
	pid := num(p, "id")
	_, _, rows := u.do("GET", path, nil)
	if len(rows) != 1 || num(rows[0].(map[string]any), "id") != pid {
		t.Fatalf("public gallery: %v", rows)
	}
	_, pub, _ := u.do("GET", fmt.Sprintf("/users/%d", oid), nil)
	if pub["avatar_url"] != avatar["avatar_url"] {
		t.Fatal("gallery replaced avatar")
	}
	if code, _, _ := other.do("DELETE", fmt.Sprintf("/me/photos/%d", pid), nil); code != 404 {
		t.Fatalf("other can delete: %d", code)
	}
	if code, _, _ := o.do("DELETE", fmt.Sprintf("/me/photos/%d", pid), nil); code != 200 {
		t.Fatalf("delete: %d", code)
	}
	_, _, rows = u.do("GET", path, nil)
	if len(rows) != 0 {
		t.Fatal("deleted photo visible")
	}
	for i := 0; i < 8; i++ {
		if code, _ := upload(o, "/me/photos", pngFile); code != 201 {
			t.Fatalf("photo %d: %d", i, code)
		}
	}
	if code, _ := upload(o, "/me/photos", pngFile); code != 400 {
		t.Fatalf("gallery limit: %d", code)
	}
	if code, _, _ := o.do("PUT", "/me/details", map[string]string{"mission": "Забота", "public_address": "Публичный адрес", "public_adoption_process": "Знакомство", "private_notes": "Личное"}); code != 200 {
		t.Fatalf("shelter fields: %d", code)
	}
	_, pub, _ = u.do("GET", fmt.Sprintf("/users/%d", oid), nil)
	d := pub["details"].(map[string]any)
	if d["mission"] != "Забота" || d["public_address"] != "Публичный адрес" || d["public_adoption_process"] != "Знакомство" || d["private_notes"] != nil {
		t.Fatalf("shelter public info: %v", d)
	}
}
