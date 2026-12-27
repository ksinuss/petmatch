package app_test

import (
	"crypto/rand"
	"github.com/tkachevamaria/petmatch/backend/internal/app"
	"github.com/tkachevamaria/petmatch/backend/internal/config"
	"github.com/tkachevamaria/petmatch/backend/internal/database"
	"testing"
)

func TestDemoScopeAndAnalyticsFailure(t *testing.T) {
	db, err := database.InitDB(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = database.Migrate(db); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{SeedDemo: true, AuthSecret: rand.Text(), TokenTTLHrs: 1, UploadDir: t.TempDir(), CORSOrigins: []string{"http://localhost:3000"}}
	h, err := app.New(cfg, db)
	if err != nil {
		t.Fatal(err)
	}
	c := newClient(t, h)
	role := map[string]string{"role": "shelter"}
	if code, _, _ := c.do("POST", "/auth/demo", map[string]string{"role": "admin"}); code != 400 {
		t.Fatal(code)
	}
	code, res, _ := c.do("POST", "/auth/demo", role)
	if code != 200 {
		t.Fatal(code)
	}
	c.token = res["token"].(string)
	code, res, _ = c.do("GET", "/shelter/analytics", nil)
	if code != 200 || res["pets_total"] != float64(47) {
		t.Fatal(code, res)
	}
	cfg.SeedDemo = false
	other, err := app.New(cfg, db)
	if err != nil {
		t.Fatal(err)
	}
	if code, _, _ := newClient(t, other).do("POST", "/auth/demo", role); code != 404 {
		t.Fatal(code)
	}
	if _, err = db.Exec("DROP TABLE matches"); err != nil {
		t.Fatal(err)
	}
	code, res, _ = c.do("GET", "/shelter/analytics", nil)
	if code != 500 || res["code"] != "internal" || res["pets_total"] != nil {
		t.Fatal(code, res)
	}
}
