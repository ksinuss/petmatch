package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSecretPersistence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pet.db")
	a, b, c := Config{DBPath: path}, Config{DBPath: path}, Config{DBPath: path + "2"}
	for _, cfg := range []*Config{&a, &b, &c} {
		if err := cfg.ResolveSecret(); err != nil {
			t.Fatal(err)
		}
	}
	if len(a.AuthSecret) < 32 || a.AuthSecret != b.AuthSecret || a.AuthSecret == c.AuthSecret {
		t.Fatal("keys must persist per installation")
	}
	if err := os.WriteFile(path+".auth-key", nil, 0600); err != nil {
		t.Fatal(err)
	}
	d := Config{DBPath: path}
	if d.ResolveSecret() == nil {
		t.Fatal("accepted corrupt key")
	}
}
