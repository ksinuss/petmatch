package config

import (
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ResolveSecret keeps sessions valid across restarts without sharing a default key.
func (cfg *Config) ResolveSecret() error {
	if cfg.AuthSecret != "" && cfg.AuthSecret != "change-me-to-a-long-random-string" && cfg.AuthSecret != "dev-insecure-secret-change-me" {
		if len(cfg.AuthSecret) < 32 {
			return fmt.Errorf("AUTH_SECRET: используйте минимум 32 байта или оставьте значение пустым для автогенерации")
		}
		return nil
	}
	name := cfg.DBPath + ".auth-key"
	if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
		return err
	}
	key, err := os.ReadFile(name)
	if errors.Is(err, os.ErrNotExist) {
		generated := rand.Text() + rand.Text()
		f, e := os.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil {
			return e
		}
		_, e = f.WriteString(generated)
		closeErr := f.Close()
		if e != nil {
			return e
		}
		if closeErr != nil {
			return closeErr
		}
		cfg.AuthSecret = generated
		return nil
	}
	if err != nil {
		return err
	}
	cfg.AuthSecret = strings.TrimSpace(string(key))
	if len(cfg.AuthSecret) < 32 {
		return fmt.Errorf("invalid key file %s", name)
	}
	return nil
}
