package dbtest

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// IsolatedPool uses only the suite's dedicated, explicitly configured fixture.
func IsolatedPool(t *testing.T, env string, port uint16, database string) *pgxpool.Pool {
	t.Helper()
	cfg := requireIsolatedConfig(t, env, port, database)
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	return migratedPool(ctx, t, cfg)
}

// FreshIsolatedPool leaves the configured fixture's data out of database-wide
// assertions by migrating a fresh database for each test.
func FreshIsolatedPool(t *testing.T, env string, port uint16, database string) *pgxpool.Pool {
	t.Helper()
	return freshDatabase(t, requireIsolatedConfig(t, env, port, database))
}

func requireIsolatedConfig(t *testing.T, env string, port uint16, database string) *pgxpool.Config {
	t.Helper()
	dsn := os.Getenv(env)
	if dsn == "" {
		if onGitHubActions() && os.Getenv(URLEnv) != "" {
			t.Fatalf("API database CI requires %s", env)
		}
		t.Skipf("%s is not set; requires disposable 127.0.0.1:%d/%s", env, port, database)
	}
	cfg, err := isolatedConfig(dsn, port, database)
	if err != nil {
		t.Fatalf("%s must target disposable 127.0.0.1:%d/%s: %v", env, port, database, err)
	}
	return cfg
}

func onGitHubActions() bool {
	return os.Getenv("GITHUB_ACTIONS") == "true"
}

func isolatedConfig(dsn string, port uint16, database string) (*pgxpool.Config, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, errors.New("invalid test database configuration")
	}
	c := cfg.ConnConfig
	if c.Host != "127.0.0.1" || c.Port != port || c.Database != database {
		return nil, errors.New("unexpected PostgreSQL destination")
	}
	for _, fallback := range c.Fallbacks {
		if fallback.Host != c.Host || fallback.Port != c.Port {
			return nil, errors.New("fallback points to a different PostgreSQL server")
		}
	}
	return cfg, nil
}

// Only call freshDatabase with a checked disposable fixture config.
func freshDatabase(t *testing.T, cfg *pgxpool.Config) *pgxpool.Pool {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	base := connectPool(ctx, t, cfg)

	// The per-database locks cannot coordinate migration 000012's cluster-wide
	// role DDL. Hold the common fixture lock until the child is fully migrated.
	lock, err := lockSchema(ctx, cfg.ConnConfig)
	if err != nil {
		t.Fatalf("lock the fixture database: %v", err)
	}
	defer closeSchemaConn(lock)

	name := "om_dbtest_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	ident := pgx.Identifier{name}.Sanitize()
	if _, err := lock.Exec(ctx, "CREATE DATABASE "+ident+" TEMPLATE template0"); err != nil {
		t.Fatalf("create test database: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if _, err := base.Exec(ctx, "DROP DATABASE "+ident); err != nil {
			t.Errorf("drop test database: %v", err)
		}
	})
	child := cfg.Copy()
	child.ConnConfig.Database = name
	return migratedPool(ctx, t, child)
}
