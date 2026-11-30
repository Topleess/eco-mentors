#!/usr/bin/env bash
# Run the migration 33 PostgreSQL regressions without touching a shared database.
set -euo pipefail
cd "$(dirname "$0")/.."

scratch=$(mktemp -d)
container=
cleanup() {
    if [ -n "$container" ]; then
        docker rm -fv "$container" >/dev/null
    fi
    rm -rf "$scratch"
}
trap cleanup EXIT

image=postgres:16-alpine
if ! docker image inspect "$image" >/dev/null 2>&1; then
    docker pull "$image"
fi
arch=$(docker image inspect --format '{{.Architecture}}' "$image")
CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go test -c -o "$scratch/db.test" ./pkg/db
CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build -o "$scratch/migrate" ./cmd/migrate

failed=0
for test in OuterRollback ScopedUpgrade LateFailure; do
    container=$(docker run -d --network none --workdir /src/api/pkg/db \
        --mount "type=bind,src=$PWD/migrations,dst=/src/api/migrations,readonly" \
        --mount "type=bind,src=$scratch,dst=/m33,readonly" \
        -e POSTGRES_USER=bootstrap -e POSTGRES_DB=openmentor_m33_test \
        -e POSTGRES_HOST_AUTH_METHOD=trust "$image")
    for _ in $(seq 1 30); do
        if docker exec "$container" pg_isready -h 127.0.0.1 -U bootstrap -d openmentor_m33_test >/dev/null 2>&1; then
            break
        fi
        sleep 1
    done
    if ! docker exec "$container" pg_isready -h 127.0.0.1 -U bootstrap -d openmentor_m33_test; then
        docker logs "$container"
        exit 1
    fi
    docker exec \
        -e 'OPENMENTOR_MIGRATION_33_TEST_DATABASE_URL=postgres://bootstrap@127.0.0.1:5432/openmentor_m33_test?sslmode=disable' \
        -e OPENMENTOR_MIGRATION_33_TEST_BINARY=/m33/migrate \
        "$container" /m33/db.test -test.v -test.timeout=30s -test.run "^TestMigration33${test}$" || failed=1
    docker rm -fv "$container" >/dev/null
    container=
done
exit "$failed"
