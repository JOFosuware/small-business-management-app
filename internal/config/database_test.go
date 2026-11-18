package config

import (
	"net/url"
	"testing"
)

func TestDatabaseDSNUsesDatabaseURL(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://db.example.test/app")

	dsn, err := DatabaseDSN(true, "", 0, "", "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if dsn != "postgres://db.example.test/app" {
		t.Fatalf("unexpected DSN: %q", dsn)
	}
}

func TestDatabaseDSNRequiresProductionURL(t *testing.T) {
	t.Setenv("DATABASE_URL", "")

	_, err := DatabaseDSN(true, "localhost", 5432, "app", "user", "secret", "require")
	if err == nil {
		t.Fatal("expected production configuration error")
	}
}

func TestDatabaseDSNEncodesDevelopmentCredentials(t *testing.T) {
	t.Setenv("DATABASE_URL", "")

	dsn, err := DatabaseDSN(false, "localhost", 5432, "app", "db user", "p@ss word", "require")
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := url.Parse(dsn)
	if err != nil {
		t.Fatalf("parse generated DSN: %v", err)
	}
	if parsed.User.Username() != "db user" {
		t.Fatalf("username was not preserved: %q", parsed.User.Username())
	}
	password, ok := parsed.User.Password()
	if !ok || password != "p@ss word" {
		t.Fatal("password was not safely encoded")
	}
	if parsed.Query().Get("sslmode") != "require" {
		t.Fatal("ssl mode was not preserved")
	}
}
