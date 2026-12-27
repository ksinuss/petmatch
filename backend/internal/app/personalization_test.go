package app_test

import (
	"crypto/rand"
	"fmt"
	"testing"

	"github.com/tkachevamaria/petmatch/backend/internal/app"
	"github.com/tkachevamaria/petmatch/backend/internal/config"
	"github.com/tkachevamaria/petmatch/backend/internal/database"
)

func TestAssistantRespectsPersonalScope(t *testing.T) {
	h := newServer(t)
	o, u := newClient(t, h), newClient(t, h)
	o.register("shelter@personal.test", "Приют", "shelter")
	u.register("user@personal.test", "София", "user")
	dog := recommendationPet(t, o, "Веста", "dog", map[string]any{})
	cat := recommendationPet(t, o, "Азиза", "cat", map[string]any{})
	saved := recommendationPet(t, o, "Стеша", "cat", map[string]any{})
	ask := func(query string, ids ...int) {
		t.Helper()
		code, r, _ := u.do("POST", "/ai/chat", map[string]any{"messages": []map[string]string{{"role": "user", "content": query}}})
		if code != 200 {
			t.Fatalf("ask %d: %v", code, r)
		}
		cards := r["pets"].([]any)
		if len(cards) != len(ids) {
			t.Fatalf("query %q expected %v, got %v", query, ids, cards)
		}
		for i, id := range ids {
			if num(cards[i].(map[string]any), "id") != id {
				t.Fatal(query, cards)
			}
		}
	}
	if code, _, _ := u.do("PUT", "/me/details", map[string]string{"preferred_type": "Кошка", "strict_type": "yes"}); code != 200 {
		t.Fatal(code)
	}
	if code, _, _ := u.do("PUT", fmt.Sprint("/favorites/", saved), nil); code != 200 {
		t.Fatal(code)
	}
	ask("Подбери по моему профилю", cat)
	ask("Покажи из избранного", saved)
	if code, _, _ := u.do("POST", "/swipes", map[string]any{"pet_id": cat, "is_like": false}); code != 200 {
		t.Fatal(code)
	}
	ask("Мои рекомендации")
	ask("Ищу кошку", cat)
	if code, _, _ := u.do("PUT", "/me/details", map[string]string{"preferred_type": "Кошка", "strict_type": "no"}); code != 200 {
		t.Fatal(code)
	}
	ask("Подбери по моему профилю", dog)
	if code, _, items := u.do("GET", "/adoption-requests", nil); code != 200 || len(items) != 0 {
		t.Fatal("recommendation created request")
	}
}

func TestAdditionalOwnersAndRestart(t *testing.T) {
	db, e := database.InitDB(":memory:")
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	cfg := config.Config{SeedDemo: true, AuthSecret: rand.Text(), TokenTTLHrs: 1, UploadDir: t.TempDir(), CORSOrigins: []string{"http://localhost:3000"}}
	for iteration := 0; iteration < 2; iteration++ {
		if e = database.Migrate(db); e != nil {
			t.Fatal(e)
		}
		h, e := app.New(cfg, db)
		if e != nil {
			t.Fatal(e)
		}
		c := newClient(t, h)
		code, health, _ := c.do("GET", "/health", nil)
		if code != 200 || len(health["demo_owners"].([]any)) != 10 {
			t.Fatal(health)
		}
		total := 0
		for i := 0; i < 10; i++ {
			code, r, _ := c.do("POST", "/auth/demo", map[string]any{"role": "shelter", "owner": i})
			if code != 200 {
				t.Fatal(i, r)
			}
			c.token = r["token"].(string)
			code, a, _ := c.do("GET", "/shelter/analytics", nil)
			if code != 200 || num(a, "pets_total") < 1 {
				t.Fatal(i, a)
			}
			total += num(a, "pets_total")
		}
		if total != 220 {
			t.Fatalf("after start %d, got %d demo cards", iteration+1, total)
		}
		if code, _, _ := c.do("POST", "/auth/demo", map[string]any{"role": "shelter", "owner": 10}); code != 400 {
			t.Fatal(code)
		}
		var species int
		if e := db.QueryRow("SELECT COUNT(DISTINCT type) FROM pets").Scan(&species); e != nil || species != 19 {
			t.Fatal(species, e)
		}
	}
}
