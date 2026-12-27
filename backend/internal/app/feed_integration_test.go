package app_test

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/tkachevamaria/petmatch/backend/internal/recommendation"
	"github.com/tkachevamaria/petmatch/backend/internal/service"
)

// The tests exercise the API that the one-card UI calls, using an isolated
// migrated SQLite database per test. All mutations go through HTTP.
func feedUsers(t *testing.T) (owner, user *client) {
	t.Helper()
	h := newServer(t)
	owner, user = newClient(t, h), newClient(t, h)
	owner.register("shelter@feed40.test", "Дом друзей", "shelter")
	user.register("anna@feed40.test", "Анна", "user")
	return
}

func feedRequest(t *testing.T, c *client, method, path string, body any, want int) map[string]any {
	t.Helper()
	code, res, _ := c.do(method, path, body)
	if code != want {
		t.Fatalf("%s %s: got %d, want %d: %v", method, path, code, want, res)
	}
	return res
}

func feedRows(t *testing.T, c *client, path string, want int) []any {
	t.Helper()
	code, _, rows := c.do("GET", path, nil)
	if code != 200 || rows == nil || len(rows) != want {
		t.Fatalf("GET %s: want %d rows, got %d %v", path, want, code, rows)
	}
	return rows
}

func nextCard(t *testing.T, c *client, query string, total int) service.CardPage {
	t.Helper()
	data := feedRequest(t, c, "GET", "/recommendations/next"+query, nil, 200)
	raw, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	var page service.CardPage
	if err := json.Unmarshal(raw, &page); err != nil {
		t.Fatal(err)
	}
	if page.Total != total || page.Items == nil || len(page.Items) != min(total, 1) || page.Method != recommendation.Method {
		t.Fatalf("next %q: expected one card at most from %d eligible pets, got %s", query, total, raw)
	}
	if total > 0 && len(page.Items[0].Recommendation.Reasons) == 0 {
		t.Fatal("missing card explanation")
	}
	return page
}

func feedEvent(t *testing.T, c *client, kind string, id int, reason string, want int) map[string]any {
	t.Helper()
	return feedRequest(t, c, "POST", "/recommendations/event", map[string]any{"kind": kind, "pet_id": id, "reason": reason}, want)
}

func TestFeed40SingleCardFiltersAndSafety(t *testing.T) {
	owner, user := feedUsers(t)
	dog := recommendationPet(t, owner, "Рэй", "dog", map[string]any{"location": "Сочи"})
	for _, field := range []string{"children", "cats", "dogs"} {
		recommendationPet(t, owner, "Нельзя с "+field, "cat", map[string]any{"location": "Пермь", field: "no"})
	}
	unknown := recommendationPet(t, owner, "Луна", "cat", map[string]any{"location": "Казань"})
	known := feedRequest(t, owner, "POST", "/pets", map[string]any{
		"name": "Семён", "type": "cat", "breed": "Мейн-кун", "age": 0, "adoption_mode": "strict",
		"details": map[string]any{"location": "Москва", "age_months": 5, "sex": "male", "size": "small", "activity": "low",
			"vaccinated": "yes", "sterilized": "no", "children": "yes", "cats": "yes", "dogs": "yes"},
	}, 201)
	id := num(known, "id")
	code, photo := owner.uploadPhoto(id, pngFile)
	if code != 201 {
		t.Fatalf("upload: %d %v", code, photo)
	}
	profile := map[string]string{"preferred_type": "Кошка", "strict_type": "yes", "children": "Есть", "other_pets": "кошка и собака"}
	feedRequest(t, user, "PUT", "/me/details", profile, 200)
	page := nextCard(t, user, "", 2)
	if page.Items[0].ID != id || !slices.Equal(page.Items[0].Photos, []string{photo["url"].(string)}) ||
		!slices.Equal(page.Facets.Cities, []string{"Казань", "Москва"}) || !slices.Equal(page.Facets.Breeds, []string{"Беспородный", "Мейн-кун"}) {
		t.Fatalf("strict type, safety, facets or selected photo incorrect: %+v", page)
	}
	// A forced card still obeys safety, strict profile type and manual filters.
	nextCard(t, user, fmt.Sprintf("?type=dog&restore=%d", dog), 0)
	nextCard(t, user, "?children=no", 0)
	// Match tokens from name, category and owner despite different case and ё.
	query := "?type=cat&mode=strict&sex=male&size=small&activity=low&age=baby&vaccinated=yes&sterilized=no&children=yes&cats=yes&dogs=yes" +
		"&city=" + url.QueryEscape(" МОСКВА ") + "&breed=" + url.QueryEscape("мейн-кун") + "&query=" + url.QueryEscape("семен КОШКИ друзей")
	if got := nextCard(t, user, query, 1); got.Items[0].ID != id || len(got.Facets.Cities) != 2 {
		t.Fatalf("combined filters: %+v", got)
	}
	page = nextCard(t, user, fmt.Sprintf("?sex=unknown&restore=%d", id), 1)
	if page.Items[0].ID != unknown || len(page.Items[0].Recommendation.Warnings) == 0 {
		t.Fatal("unknown compatibility needs a warning")
	}
	feedRequest(t, user, "PUT", "/me/details", map[string]string{"strict_type": "no"}, 200)
	if nextCard(t, user, "?type=dog", 1).Items[0].ID != dog {
		t.Fatal("soft preference blocked manual choice")
	}
	feedRequest(t, user, "PUT", "/me/details", map[string]string{"strict_type": "invalid"}, 400)
	for _, bad := range []string{"?type=invalid", "?restore=0", "?restore=abc", "?query=" + url.QueryEscape(strings.Repeat("ж", 201))} {
		feedRequest(t, user, "GET", "/recommendations/next"+bad, nil, 400)
	}
}

func TestFeed40EventsTargetedReasonsAndUndo(t *testing.T) {
	owner, user := feedUsers(t)
	first := recommendationPet(t, owner, "Рэми", "dog", map[string]any{"size": "large", "location": "Казань"})
	second := recommendationPet(t, owner, "Джек", "dog", map[string]any{"size": "large", "location": "Москва"})
	cat := recommendationPet(t, owner, "Мия", "cat", nil)
	code, photo := owner.uploadPhoto(first, pngFile)
	if code != 201 {
		t.Fatal(photo)
	}
	before := nextCard(t, user, "", 3)
	if before.Items[0].ID != first || before.Summary.Impressions != 0 || before.Summary.Views != 0 {
		t.Fatal("GET must not record interactions")
	}
	for i := 0; i < 2; i++ {
		feedEvent(t, user, "impression", first, "", 200)
	}
	page := nextCard(t, user, "", 3)
	if page.Summary.Impressions != 1 || page.Items[0].ID != cat || page.Summary.Mode != "discovery" {
		t.Fatalf("impression dedup or diversity failed: %+v", page)
	}
	for i := 0; i < 2; i++ {
		feedEvent(t, user, "view", first, "", 200)
	}
	if nextCard(t, user, "", 3).Summary.Views != 1 {
		t.Fatal("profile views duplicated")
	}
	skip := func(id int) {
		t.Helper()
		feedRequest(t, user, "POST", "/swipes", map[string]any{"pet_id": id, "is_like": false}, 200)
	}
	skip(first)
	feedEvent(t, user, "reason", first, "distance", 200)
	feedEvent(t, user, "reason", first, "size", 200)
	page = nextCard(t, user, "", 2)
	if page.LastSkip == nil || page.LastSkip.ID != first || page.LastSkip.Reason != "size" || page.Summary.Skips != 1 || page.Summary.Views != 0 ||
		len(page.Summary.Interests) != 1 || page.Summary.Interests[0].Dimension != "size" || page.Items[0].ID != cat {
		t.Fatalf("reason should replace the previous reason and override the weaker view: %+v", page)
	}
	if feedRequest(t, user, "GET", fmt.Sprintf("/pets/%d", first), nil, 200)["skipped"] != true {
		t.Fatal("missing skipped flag")
	}
	skip(second)
	feedEvent(t, user, "undo", first, "", 409)
	feedEvent(t, user, "reason", first, "type", 409)
	feedEvent(t, user, "undo", second, "", 200)
	restored := feedEvent(t, user, "undo", first, "", 200)
	if num(restored, "id") != first || !reflect.DeepEqual(restored["photos"], []any{photo["url"]}) {
		t.Fatalf("undo returned wrong card: %v", restored)
	}
	page = nextCard(t, user, fmt.Sprintf("?restore=%d", first), 3)
	if page.Items[0].ID != first || page.LastSkip != nil || page.Summary.Skips != 0 || len(page.Summary.Interests) != 0 || page.Summary.Views != 1 {
		t.Fatalf("undo must restore eligibility and remove only the skip signal: %+v", page)
	}
	feedEvent(t, user, "undo", first, "", 404)
	skip(first)
	if last := nextCard(t, user, "", 2).LastSkip; last == nil || last.Reason != "" {
		t.Fatal("cancelled reason reappeared on a new skip")
	}
	feedRows(t, user, "/adoption-requests", 0)
	feedRows(t, user, "/matches", 0)
}

// Use the UI's exact sequence. A recently shown cat is a diversity signal,
// yet the stronger explicit like should still promote the second cat.
func TestFeed40ImpressionThenLikeChangesNextCard(t *testing.T) {
	owner, user := feedUsers(t)
	first := recommendationPet(t, owner, "Барсик", "cat", nil)
	dog := recommendationPet(t, owner, "Барбос", "dog", nil)
	similar := recommendationPet(t, owner, "Рыжик", "cat", nil)
	if nextCard(t, user, "", 3).Items[0].ID != first {
		t.Fatal("unexpected cold start")
	}
	feedEvent(t, user, "impression", first, "", 200)
	if nextCard(t, user, "", 3).Items[0].ID != dog {
		t.Fatal("impression alone should provide variety")
	}
	feedRequest(t, user, "POST", "/swipes", map[string]any{"pet_id": first, "is_like": true}, 200)
	if page := nextCard(t, user, "", 2); page.Items[0].ID != similar || page.Summary.Likes != 1 {
		t.Fatalf("new preference did not affect the very next card: %+v", page)
	}
	if nextCard(t, user, "?type=dog", 1).Items[0].ID != dog {
		t.Fatal("manual filter must still take precedence")
	}
}

func TestFeed40FavoritesRequestsAndPersonalizationReset(t *testing.T) {
	owner, user := feedUsers(t)
	pet := recommendationPet(t, owner, "Ричи", "dog", nil)
	saved := recommendationPet(t, owner, "Луна", "cat", nil)
	skipped := recommendationPet(t, owner, "Джек", "dog", nil)
	viewed := recommendationPet(t, owner, "Соня", "cat", nil)
	code, photo := owner.uploadPhoto(pet, pngFile)
	if code != 201 {
		t.Fatal(photo)
	}
	fav := fmt.Sprintf("/favorites/%d", pet)
	detail := fmt.Sprintf("/pets/%d", pet)
	feedEvent(t, user, "view", pet, "", 200)
	for i := 0; i < 2; i++ {
		feedRequest(t, user, "PUT", fav, nil, 200)
	}
	page := nextCard(t, user, "?restore="+fmt.Sprint(pet), 3)
	if page.Items[0].ID == pet || page.FavoritesCount != 1 || page.Summary.Favorites != 1 || page.Summary.Views != 0 {
		t.Fatalf("duplicate, visible or double-counted favorite: %+v", page)
	}
	items, _, _ := recommendationGet(t, user, "")
	if recommendationIndex(items, pet) != -1 {
		t.Fatal("saved pet still in paginated recommendations")
	}
	bookmark := feedRows(t, user, "/favorites", 1)[0].(map[string]any)
	if num(bookmark, "id") != pet || bookmark["request_status"] != "" || !reflect.DeepEqual(bookmark["photos"], []any{photo["url"]}) {
		t.Fatalf("bookmark is missing state: %v", bookmark)
	}
	if feedRequest(t, user, "GET", detail, nil, 200)["is_favorite"] != true {
		t.Fatal("missing favorite marker")
	}
	feedRows(t, user, "/adoption-requests", 0)
	feedRows(t, user, "/matches", 0)
	feedRequest(t, user, "POST", "/swipes", map[string]any{"pet_id": pet, "is_like": false}, 409)
	for i := 0; i < 2; i++ {
		feedRequest(t, user, "DELETE", fav, nil, 200)
	}
	if page := nextCard(t, user, "?restore="+fmt.Sprint(pet), 4); page.Items[0].ID != pet || page.Summary.Favorites != 0 || page.Summary.Views != 1 {
		t.Fatal("unbookmark did not restore card")
	}
	feedRequest(t, user, "PUT", fav, nil, 200)
	like := feedRequest(t, user, "POST", "/swipes", map[string]any{"pet_id": pet, "is_like": true}, 200)
	request, match := num(like, "request_id"), num(like, "match_id")
	feedRequest(t, user, "POST", "/adoption-requests", map[string]any{"pet_id": pet}, 201)
	feedRequest(t, user, "POST", "/messages", map[string]any{"match_id": match, "text": "Когда можно познакомиться?"}, 201)
	feedRequest(t, owner, "PUT", fmt.Sprintf("/adoption-requests/%d/status", request), map[string]string{"status": "approved"}, 200)
	if feedRows(t, user, "/favorites", 1)[0].(map[string]any)["request_status"] != "approved" || feedRequest(t, user, "GET", detail, nil, 200)["request_status"] != "approved" {
		t.Fatal("bookmark and pet profile must reflect the owner's decision")
	}
	feedRequest(t, user, "PUT", "/favorites/"+fmt.Sprint(saved), nil, 200)
	feedRequest(t, user, "POST", "/swipes", map[string]any{"pet_id": skipped, "is_like": false}, 200)
	feedEvent(t, user, "reason", skipped, "type", 200)
	feedEvent(t, user, "view", viewed, "", 200)
	feedEvent(t, user, "impression", viewed, "", 200)
	page = nextCard(t, user, "", 1)
	s := page.Summary
	if s.Likes != 1 || s.Skips != 1 || s.Views != 1 || s.Impressions != 1 || s.Favorites != 1 || page.FavoritesCount != 2 {
		t.Fatalf("one strongest signal per pet expected: %+v", page)
	}
	feedEvent(t, user, "reset", 0, "", 200)
	page = nextCard(t, user, "", 2)
	s = page.Summary
	if page.LastSkip != nil || s.Mode != "discovery" || len(s.Interests) != 0 || s.Likes+s.Skips+s.Views+s.Impressions+s.Favorites != 0 || page.FavoritesCount != 2 {
		t.Fatalf("history not cleared or bookmarks lost: %+v", page)
	}
	feedRows(t, user, "/favorites", 2)
	for _, party := range []*client{user, owner} {
		app := feedRows(t, party, "/adoption-requests", 1)[0].(map[string]any)
		if num(app, "id") != request || num(app, "match_id") != match || app["status"] != "approved" {
			t.Fatalf("reset corrupted application: %v", app)
		}
		feedRows(t, party, "/matches", 1)
		feedRows(t, party, fmt.Sprintf("/matches/%d/messages", match), 1)
	}
	feedRequest(t, user, "DELETE", fav, nil, 200)
	nextCard(t, user, "", 2) // the application still hides that pet
	feedRequest(t, user, "PUT", fav, nil, 409)
	feedRequest(t, user, "POST", "/swipes", map[string]any{"pet_id": skipped, "is_like": true}, 200)
	if nextCard(t, user, "", 1).Summary.Likes != 1 {
		t.Fatal("reset must not disable later personalization")
	}
}

func TestFeed40IsolationAndValidation(t *testing.T) {
	owner, user := feedUsers(t)
	other, guest := newClient(t, user.handler), newClient(t, user.handler)
	other.register("other@feed40.test", "Алиса", "user")
	userID := num(feedRequest(t, user, "GET", "/me", nil, 200), "id")
	pet := recommendationPet(t, owner, "Мия", "cat", nil)
	skip := recommendationPet(t, owner, "Джек", "dog", nil)
	fav := fmt.Sprintf("/favorites/%d", pet)
	for _, req := range [][2]string{{"GET", "/recommendations/next"}, {"GET", "/favorites"}, {"POST", "/recommendations/event"}, {"PUT", fav}, {"DELETE", fav}} {
		feedRequest(t, guest, req[0], req[1], nil, 401)
	}
	feedRequest(t, owner, "PUT", fav, nil, 403)
	feedEvent(t, owner, "view", pet, "", 403)
	feedEvent(t, user, "view", 12345, "", 404)
	feedEvent(t, user, "view", 0, "", 400)
	feedEvent(t, user, "reason", pet, "personal text", 400)
	feedEvent(t, user, "impression", pet, "size", 400)
	feedEvent(t, user, "favorite", pet, "", 400)
	feedRequest(t, user, "PUT", fav, nil, 200)
	feedRequest(t, user, "POST", "/swipes", map[string]any{"pet_id": skip, "is_like": false}, 200)
	feedEvent(t, user, "reason", skip, "size", 200)
	spoof := fmt.Sprintf("?user_id=%d", userID)
	if nextCard(t, other, spoof, 2).FavoritesCount != 0 {
		t.Fatal("another user's bookmarks exposed")
	}
	feedRows(t, other, "/favorites"+spoof, 0)
	if feedRequest(t, other, "GET", fmt.Sprintf("/pets/%d", pet)+spoof, nil, 200)["is_favorite"] != false {
		t.Fatal("cross-account pet status leak")
	}
	feedRequest(t, other, "DELETE", fav+spoof, nil, 200)
	feedRequest(t, other, "POST", "/recommendations/event", map[string]any{"kind": "undo", "pet_id": skip, "user_id": userID}, 404)
	feedRequest(t, other, "POST", "/recommendations/event", map[string]any{"kind": "reset", "user_id": userID}, 200)
	if page := nextCard(t, user, "", 0); page.FavoritesCount != 1 || page.LastSkip == nil || page.LastSkip.Reason != "size" {
		t.Fatal("cross-user event modified the original user's state")
	}
	for _, path := range []string{"/recommendations/next", "/favorites", fmt.Sprintf("/pets/%d", pet)} {
		req := httptest.NewRequest("GET", path, nil)
		req.Header.Set("Authorization", "Bearer "+user.token)
		res := httptest.NewRecorder()
		user.handler.ServeHTTP(res, req)
		if res.Code != 200 || res.Header().Get("Cache-Control") != "private, no-store" {
			t.Fatalf("unsafe cache policy for %s", path)
		}
	}
}
