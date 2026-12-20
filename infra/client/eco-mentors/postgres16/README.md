# EcoMentors PostgreSQL 16 maintenance image

This image keeps the upstream PostgreSQL 16 Alpine entrypoint, database format and paths. It updates the affected Alpine runtime packages and rebuilds the upstream `gosu` source from a pinned commit with the pinned Go toolchain. It is not a major PostgreSQL upgrade and does not apply schema migrations.

```sh
docker buildx build --platform linux/amd64 --load -t eco-mentors/postgres:16-candidate infra/client/eco-mentors/postgres16
```

The Alpine security packages are resolved from the upstream package repository at build time. Do not equate rebuilding the recipe with reproducing a previously accepted artifact: scan each new platform manifest, retain its digest, and exercise both forward startup and rollback on a disposable prior-version volume. Verify at least the database version, existing rows and bootstrap under the unchanged entrypoint. Restore a vetted backup separately. For production, use the exact scanned image and an image-only Compose override in each existing database project. Keep the prior image, validate volume identity and backups, and verify database and client-service health after each restart. No live database credentials or commits to mutable data belong in the repository.
