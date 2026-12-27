package persistence

import (
	"errors"
	"testing"
)

func TestConfigFromEnvironmentRequiresDatabaseURL(t *testing.T) {
	t.Setenv(DatabaseURLEnv, "")
	_, err := ConfigFromEnvironment()
	if !errors.Is(err, ErrDatabaseURLMissing) {
		t.Fatalf("expected missing URL error, got %v", err)
	}
}

func TestConfigFromEnvironmentDoesNotExposeOrTransformDSN(t *testing.T) {
	const dsn = "postgres://local:example@127.0.0.1:5432/trading_gate?sslmode=disable"
	t.Setenv(DatabaseURLEnv, dsn)
	cfg, err := ConfigFromEnvironment()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.DSN != dsn {
		t.Fatalf("DSN changed: got %q", cfg.DSN)
	}
	if cfg.MaxOpenConns <= 0 || cfg.MaxIdleConns <= 0 {
		t.Fatalf("invalid pool defaults: %+v", cfg)
	}
}
