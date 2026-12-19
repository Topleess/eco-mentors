package dbtest

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestIsolatedConfigRejectsOtherDestinations(t *testing.T) {
	const prefix = "postgres://openmentor:ci@"
	for _, tt := range []struct {
		name, endpoint string
		allowed        bool
	}{
		{"dedicated", "127.0.0.1:5559/om_admin_logout_test?sslmode=disable", true},
		{"shared CI", "127.0.0.1:5432/openmentor_test?sslmode=disable", false},
		{"editing", "127.0.0.1:5544/om_admin_logout_test?sslmode=disable", false},
		{"wrong database", "127.0.0.1:5559/openmentor_test?sslmode=disable", false},
		{"host override", "127.0.0.1:5559/om_admin_logout_test?host=example.test", false},
		{"port override", "127.0.0.1:5559/om_admin_logout_test?port=5544", false},
		{"database override", "127.0.0.1:5559/om_admin_logout_test?dbname=openmentor_test", false},
		{"different fallback", "127.0.0.1:5559,example.test:5559/om_admin_logout_test?sslmode=disable", false},
		{"same host TLS fallback", "127.0.0.1:5559/om_admin_logout_test?sslmode=prefer", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := isolatedConfig(prefix+tt.endpoint, 5559, "om_admin_logout_test")
			if tt.allowed {
				require.NoError(t, err)
				require.NotNil(t, cfg)
			} else {
				require.Error(t, err)
				require.Nil(t, cfg)
			}
		})
	}
}

func TestFreshIsolatedPoolConcurrentLifecycle(t *testing.T) {
	const env, port, fixture = "OPENMENTOR_REQUEST_DELIVERY_TEST_DATABASE_URL", 5546, "om_request_delivery_test"
	cfg := requireIsolatedConfig(t, env, port, fixture)
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	base := connectPool(ctx, t, cfg)
	var names [4]string
	t.Run("concurrent fixtures", func(t *testing.T) {
		for i := range names {
			t.Run(strconv.Itoa(i), func(t *testing.T) {
				t.Parallel()
				pool := FreshIsolatedPool(t, env, port, fixture)
				var count int
				require.NoError(t, pool.QueryRow(ctx, `SELECT current_database(), count(*) FROM request_deliveries`).Scan(&names[i], &count))
				require.NotEqual(t, fixture, names[i])
				require.Zero(t, count)
			})
		}
	})
	seen := make(map[string]bool)
	for _, name := range names {
		require.NotEmpty(t, name)
		require.False(t, seen[name], "a test reused another test's database")
		seen[name] = true
		var exists bool
		require.NoError(t, base.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_database WHERE datname = $1)`, name).Scan(&exists))
		require.False(t, exists, "a test database remained after cleanup")
	}
}
