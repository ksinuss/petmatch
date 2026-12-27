package app_test

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

// These tests exercise the real HTTP handler, repositories and in-memory SQLite.
// The small catalog is a deterministic test fixture, not a measured dataset.
func recommendationPet(t *testing.T, owner *client, name, category string, details map[string]any) int {
	t.Helper()
	code, body, _ := owner.do("POST", "/pets", map[string]any{
		"name": name, "type": category, "age": 2, "breed": "Беспородный",
		"description": "Анкета для проверки рекомендаций", "details": details,
	})
	if code != 201 {
		t.Fatalf("create recommendation fixture: %d %v", code, body)
	}
	return num(body, "id")
}

func recommendationGet(t *testing.T, c *client, query string) ([]map[string]any, map[string]any, map[string]any) {
	t.Helper()
	code, body, _ := c.do("GET", "/recommendations"+query, nil)
	if code != 200 {
		t.Fatalf("recommendations: %d %v", code, body)
	}
	raw, ok := body["items"].([]any)
	if !ok {
		t.Fatalf("items must be an array, even when empty: %v", body)
	}
	summary, ok := body["summary"].(map[string]any)
	if !ok || summary["message"] == "" {
		t.Fatalf("missing recommendation summary: %v", body)
	}
	if method, ok := body["method"].(string); !ok || method == "" {
		t.Fatalf("missing versioned method: %v", body)
	}
	items := make([]map[string]any, 0, len(raw))
	seen := map[int]bool{}
	for _, value := range raw {
		item := value.(map[string]any)
		id := num(item, "id")
		if seen[id] {
			t.Fatalf("duplicate recommendation %d", id)
		}
		seen[id] = true
		explanation, ok := item["recommendation"].(map[string]any)
		if !ok {
			t.Fatalf("missing explanation for %d: %v", id, item)
		}
		score, ok := explanation["rank_score"].(float64)
		if !ok || score < 0 || score > 100 {
			t.Fatalf("rank index outside 0..100: %v", explanation)
		}
		if reasons, ok := explanation["reasons"].([]any); !ok || len(reasons) == 0 {
			t.Fatalf("recommendation has no reasons: %v", explanation)
		}
		if _, ok := explanation["warnings"].([]any); !ok {
			t.Fatalf("warnings must be an array: %v", explanation)
		}
		if item["status"] != "available" {
			t.Fatalf("unavailable pet recommended: %v", item)
		}
		items = append(items, item)
	}
	return items, summary, body
}

func recommendationIndex(items []map[string]any, id int) int {
	for i, item := range items {
		if num(item, "id") == id {
			return i
		}
	}
	return -1
}

func TestRecommendationsAuthorizationPaginationAndEmptyCatalog(t *testing.T) {
	h := newServer(t)
	anonymous := newClient(t, h)
	if code, _, _ := anonymous.do("GET", "/recommendations", nil); code != 401 {
		t.Fatalf("recommendations must require authentication: %d", code)
	}
	user := newClient(t, h)
	user.register("rec-empty@test.ru", "Анна", "user")
	req := httptest.NewRequest("GET", "/recommendations", nil)
	req.Header.Set("Authorization", "Bearer "+user.token)
	response := httptest.NewRecorder()
	h.ServeHTTP(response, req)
	if response.Code != 200 || response.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatalf("personal recommendations must not enter a shared cache: %d %v", response.Code, response.Header())
	}
	items, summary, body := recommendationGet(t, user, "")
	if len(items) != 0 || num(body, "total") != 0 || summary["mode"] != "discovery" {
		t.Fatalf("empty catalog: %v", body)
	}
	for _, query := range []string{
		"?limit=0", "?limit=-1", "?limit=101", "?limit=abc", "?limit=1.5",
		"?offset=-1", "?offset=abc", "?offset=100001", "?offset=999999999999999999999999",
	} {
		if code, _, _ := user.do("GET", "/recommendations"+query, nil); code != 400 {
			t.Errorf("invalid pagination %q: got %d", query, code)
		}
	}
	owner := newClient(t, h)
	owner.register("rec-pages@test.ru", "Приют", "shelter")
	for _, name := range []string{"Кот А", "Кот Б", "Кот В"} {
		recommendationPet(t, owner, name, "cat", nil)
	}
	all, _, _ := recommendationGet(t, user, "?limit=100&offset=0")
	first, _, a := recommendationGet(t, user, "?limit=2&offset=0")
	second, _, b := recommendationGet(t, user, "?limit=2&offset=2")
	if len(first) != 2 || len(second) != 1 || num(a, "total") != 3 || num(b, "total") != 3 || num(b, "offset") != 2 || num(a, "limit") != 2 {
		t.Fatalf("incorrect pagination: %v / %v", a, b)
	}
	if !reflect.DeepEqual(append(first, second...), all) {
		t.Fatal("pagination changed recommendation order")
	}
	last, _, body := recommendationGet(t, user, "?offset=100000")
	if len(last) != 0 || num(body, "total") != 3 {
		t.Fatalf("offset beyond catalog: %v", body)
	}
}

func TestRecommendationsLearnFromRealLikesAndRespectExplicitPreferences(t *testing.T) {
	h := newServer(t)
	owner, user := newClient(t, h), newClient(t, h)
	owner.register("rec-learning-owner@test.ru", "Приют", "shelter")
	user.register("rec-learning-user@test.ru", "Анна", "user")
	base := map[string]any{"activity": "low", "size": "small", "sex": "female", "location": "Москва"}
	dog := recommendationPet(t, owner, "Собака", "dog", base)
	likedCat := recommendationPet(t, owner, "Кошка для лайка", "cat", base)
	similarCat := recommendationPet(t, owner, "Похожая кошка", "cat", base)
	before, summary, _ := recommendationGet(t, user, "")
	if len(before) != 3 || num(summary, "likes") != 0 || summary["mode"] != "discovery" {
		t.Fatalf("cold-start state: %v", summary)
	}
	if code, res, _ := user.do("POST", "/swipes", map[string]any{"pet_id": likedCat, "is_like": true}); code != 200 || num(res, "request_id") == 0 || num(res, "match_id") == 0 {
		t.Fatalf("like must retain the application/chat workflow: %d %v", code, res)
	}
	after, summary, _ := recommendationGet(t, user, "")
	if num(summary, "likes") != 1 || num(summary, "skips") != 0 || summary["mode"] != "personalized" {
		t.Fatalf("real like not used in personalization: %v", summary)
	}
	if recommendationIndex(after, likedCat) != -1 || recommendationIndex(after, similarCat) < 0 || recommendationIndex(after, similarCat) >= recommendationIndex(after, dog) {
		t.Fatalf("similar unseen cat should rank above dog: %v", after)
	}
	if code, body, _ := user.do("PUT", "/me/details", map[string]string{"preferred_type": "Собака"}); code != 200 {
		t.Fatalf("profile update: %d %v", code, body)
	}
	after, summary, _ = recommendationGet(t, user, "")
	if num(after[0], "id") != dog || num(summary, "profile_signals") == 0 {
		t.Fatalf("explicit profile should outweigh previous cat like: %v %v", after, summary)
	}
	if code, body, _ := user.do("POST", "/preferences", map[string]any{"preferred_type": "cat"}); code != 200 {
		t.Fatalf("saved preferences: %d %v", code, body)
	}
	after, _, _ = recommendationGet(t, user, "")
	if num(after[0], "id") != similarCat {
		t.Fatalf("explicit preference endpoint not used: %v", after)
	}
	if code, body, _ := user.do("PUT", "/me/details", map[string]string{"preferred_type": "Собака"}); code != 200 {
		t.Fatalf("profile preference update: %d %v", code, body)
	}
	after, _, _ = recommendationGet(t, user, "")
	if num(after[0], "id") != dog {
		t.Fatalf("editing the visible profile must clear an older hidden type override: %v", after)
	}
}

func TestRecommendationsUseProfileSafetyButDoNotInventUnknownFacts(t *testing.T) {
	h := newServer(t)
	owner, user := newClient(t, h), newClient(t, h)
	owner.register("rec-safe-owner@test.ru", "Приют", "shelter")
	user.register("rec-safe-user@test.ru", "Анна", "user")
	unsafe := recommendationPet(t, owner, "Без детей", "cat", map[string]any{"children": "no"})
	unknown := recommendationPet(t, owner, "Нужно уточнить", "cat", nil)
	safe := recommendationPet(t, owner, "Совместимость указана", "cat", map[string]any{"children": "yes"})
	if code, _, _ := user.do("PUT", "/me/details", map[string]string{"children": "Есть"}); code != 200 {
		t.Fatal("profile update failed")
	}
	items, _, _ := recommendationGet(t, user, "")
	if recommendationIndex(items, unsafe) != -1 || recommendationIndex(items, safe) < 0 || recommendationIndex(items, unknown) < 0 {
		t.Fatalf("known conflict must be excluded, unknown must remain explicit: %v", items)
	}
	item := items[recommendationIndex(items, unknown)]
	warnings := item["recommendation"].(map[string]any)["warnings"].([]any)
	if len(warnings) == 0 {
		t.Fatal("unknown child compatibility must produce a visible warning")
	}
	// Ordinary catalog remains available when the user explicitly chooses it.
	_, _, feed := user.do("GET", "/pets/feed", nil)
	if len(feed) != 3 {
		t.Fatal("personalized ranking must not change the ordinary catalog")
	}
}

func TestRecommendationsExcludeOwnSeenAppliedAndAdoptedWithoutDuplicateSignals(t *testing.T) {
	h := newServer(t)
	owner, user, adopter := newClient(t, h), newClient(t, h), newClient(t, h)
	owner.register("rec-exclude-owner@test.ru", "Приют", "shelter")
	user.register("rec-exclude-user@test.ru", "Анна", "user")
	adopter.register("rec-exclude-adopter@test.ru", "Пётр", "user")
	like := recommendationPet(t, owner, "Лайк", "cat", nil)
	skip := recommendationPet(t, owner, "Пропуск", "dog", nil)
	apply := recommendationPet(t, owner, "Заявка напрямую", "rabbit", nil)
	skipThenApply := recommendationPet(t, owner, "Пропуск и заявка", "bird", nil)
	adopted := recommendationPet(t, owner, "Нашёл дом", "hamster", nil)
	available := recommendationPet(t, owner, "Ещё доступен", "fish", nil)
	_ = recommendationPet(t, user, "Мой питомец", "cat", nil)
	for _, action := range []struct {
		pet  int
		like bool
	}{{like, true}, {skip, false}, {skipThenApply, false}} {
		if code, body, _ := user.do("POST", "/swipes", map[string]any{"pet_id": action.pet, "is_like": action.like}); code != 200 {
			t.Fatalf("swipe: %d %v", code, body)
		}
	}
	for _, id := range []int{apply, skipThenApply, apply} {
		if code, body, _ := user.do("POST", "/adoption-requests", map[string]any{"pet_id": id}); code != 201 {
			t.Fatalf("application: %d %v", code, body)
		}
	}
	code, request, _ := adopter.do("POST", "/adoption-requests", map[string]any{"pet_id": adopted})
	if code != 201 {
		t.Fatalf("adopter application: %d %v", code, request)
	}
	if code, body, _ := owner.do("PUT", fmt.Sprintf("/adoption-requests/%d/status", num(request, "id")), map[string]any{"status": "adopted"}); code != 200 {
		t.Fatalf("mark adoption: %d %v", code, body)
	}
	items, summary, _ := recommendationGet(t, user, "")
	if len(items) != 1 || num(items[0], "id") != available {
		t.Fatalf("eligible catalog: %v", items)
	}
	if num(summary, "likes") != 3 || num(summary, "skips") != 1 {
		t.Fatalf("one signal per pet; explicit application overrides earlier skip: %v", summary)
	}
}

func TestRecommendationsArePrivateIsolatedDeterministicAndReadOnly(t *testing.T) {
	h := newServer(t)
	owner, catUser, dogUser := newClient(t, h), newClient(t, h), newClient(t, h)
	owner.register("rec-private-owner@test.ru", "Приют", "shelter")
	catUser.register("rec-secret-cat@test.ru", "Анна", "user")
	dogID := dogUser.register("rec-secret-dog@test.ru", "Пётр", "user")
	cat := recommendationPet(t, owner, "Кошка", "cat", nil)
	dog := recommendationPet(t, owner, "Собака", "dog", nil)
	for _, x := range []struct {
		client *client
		kind   string
	}{{catUser, "Кошка"}, {dogUser, "Собака"}} {
		if code, _, _ := x.client.do("PUT", "/me/details", map[string]string{"preferred_type": x.kind, "private_notes": "PRIVATE-RECOMMENDATION-NOTE", "share_lifestyle": "no"}); code != 200 {
			t.Fatal("profile update failed")
		}
	}
	_, _, feedBefore := catUser.do("GET", "/pets/feed", nil)
	_, _, appsBefore := catUser.do("GET", "/adoption-requests", nil)
	_, _, chatsBefore := catUser.do("GET", "/matches", nil)
	cats, _, before := recommendationGet(t, catUser, "")
	dogs, _, _ := recommendationGet(t, dogUser, "")
	if num(cats[0], "id") != cat || num(dogs[0], "id") != dog {
		t.Fatalf("users must receive their own ranking: %v / %v", cats, dogs)
	}
	_, _, spoofed := recommendationGet(t, catUser, fmt.Sprintf("?user_id=%d", dogID))
	if !reflect.DeepEqual(before, spoofed) {
		t.Fatal("an unrelated query parameter must not select another user's profile")
	}
	for i := 0; i < 3; i++ {
		_, _, after := recommendationGet(t, catUser, "")
		if !reflect.DeepEqual(before, after) {
			t.Fatal("unchanged inputs must produce a deterministic result")
		}
		data, _ := json.Marshal(after)
		for _, forbidden := range []string{"PRIVATE-RECOMMENDATION-NOTE", "rec-secret", "password_hash", "profile_details", "neighbor_ids"} {
			if strings.Contains(string(data), forbidden) {
				t.Fatalf("private data in recommendation response: %s", forbidden)
			}
		}
	}
	_, public, _ := catUser.do("GET", fmt.Sprintf("/users/%d", dogID), nil)
	data, _ := json.Marshal(public)
	if strings.Contains(string(data), "PRIVATE-RECOMMENDATION-NOTE") || strings.Contains(string(data), "preferred_type") {
		t.Fatal("recommendation use must not publish the user's private lifestyle")
	}
	_, _, feedAfter := catUser.do("GET", "/pets/feed", nil)
	_, _, appsAfter := catUser.do("GET", "/adoption-requests", nil)
	_, _, chatsAfter := catUser.do("GET", "/matches", nil)
	if !reflect.DeepEqual(feedBefore, feedAfter) || !reflect.DeepEqual(appsBefore, appsAfter) || !reflect.DeepEqual(chatsBefore, chatsAfter) {
		t.Fatal("viewing recommendations must not create swipes, applications or chats")
	}
}

func TestRecommendationsCollaborativeSignalRequiresSufficientIndependentHistory(t *testing.T) {
	h := newServer(t)
	owner, target := newClient(t, h), newClient(t, h)
	owner.register("rec-cf-owner@test.ru", "Приют", "shelter")
	target.register("rec-cf-target@test.ru", "Анна", "user")
	first := recommendationPet(t, owner, "Общий лайк А", "cat", nil)
	second := recommendationPet(t, owner, "Общий лайк Б", "dog", nil)
	candidate := recommendationPet(t, owner, "Новый интерес", "rabbit", nil)
	for _, id := range []int{first, second} {
		if code, body, _ := target.do("POST", "/swipes", map[string]any{"pet_id": id, "is_like": true}); code != 200 {
			t.Fatalf("target like: %d %v", code, body)
		}
	}
	for peer := 0; peer < 3; peer++ {
		user := newClient(t, h)
		user.register(fmt.Sprintf("rec-cf-peer-%d@test.ru", peer), fmt.Sprintf("Участник %d", peer), "user")
		for _, id := range []int{first, second, candidate} {
			if code, body, _ := user.do("POST", "/adoption-requests", map[string]any{"pet_id": id}); code != 201 {
				t.Fatalf("peer application: %d %v", code, body)
			}
		}
		items, summary, _ := recommendationGet(t, target, "")
		if len(items) != 1 || num(items[0], "id") != candidate {
			t.Fatalf("candidate disappeared: %v", items)
		}
		wantCollaborative := peer == 2
		if summary["collaborative"] != wantCollaborative {
			t.Fatalf("collaborative threshold after %d peers: %v", peer+1, summary)
		}
		if wantCollaborative && summary["mode"] != "hybrid" {
			t.Fatalf("hybrid mode not reported: %v", summary)
		}
		data, _ := json.Marshal(items)
		if strings.Contains(string(data), "rec-cf-peer") || strings.Contains(string(data), "Участник") {
			t.Fatal("collaborative evidence must not expose other users")
		}
	}
}
