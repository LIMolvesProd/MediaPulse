package config

import (
	"os"
	"testing"
)

func TestLoad_requiresDatabaseURL(t *testing.T) {
	t.Setenv("DATABASE_URL", "")

	_, err := Load()
	if err == nil {
		t.Fatal("expected error when DATABASE_URL is missing")
	}
}

func TestLoad_ok(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://user:pass@localhost:5432/payments?sslmode=disable")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.HTTPPort != "8080" {
		t.Fatalf("HTTPPort = %q, want 8080", cfg.HTTPPort)
	}
	if !cfg.RunMigrations {
		t.Fatal("RunMigrations should default to true")
	}
}

func TestMain(m *testing.M) {
	_ = os.Unsetenv("HTTP_PORT")
	os.Exit(m.Run())
}