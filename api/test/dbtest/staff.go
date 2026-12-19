package dbtest

import (
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Check the effective connection settings before bootstrap or fixture writes.
func staffSandboxConfig(t *testing.T) *pgxpool.Config {
	t.Helper()
	dsn := os.Getenv(URLEnv)
	if dsn == "" {
		t.Skip("disposable staff database not configured")
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal("invalid staff test database configuration")
	}
	c := cfg.ConnConfig
	local := (c.Port == 5547 && c.Database == "om_staff_test") || (c.Port == 5548 && c.Database == "openmentor_test")
	ci := c.Port == 5432 && c.Database == "openmentor_test" && onGitHubActions()
	if c.Host != "127.0.0.1" || (!local && !ci) {
		t.Skip("requires a disposable loopback staff sandbox on port 5547 or 5548, or API CI")
	}
	for _, fallback := range c.Fallbacks {
		if fallback.Host != c.Host || fallback.Port != c.Port {
			t.Fatal("staff tests may not fall back to a different PostgreSQL server")
		}
	}
	return cfg
}

// StaffPool permits only the staff sandbox and the disposable API CI service.
func StaffPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	// The suite asserts global administrator counts. A fresh database keeps
	// fixtures in concurrently running packages out of those counts.
	return freshDatabase(t, staffSandboxConfig(t))
}
