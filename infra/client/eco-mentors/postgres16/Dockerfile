FROM golang:1.26.12-alpine@sha256:4d2cf55d41880773be5cf6ad35fbdd53d3555d44e476a7892594482eac973bbe AS gosu-build
RUN GOBIN=/out CGO_ENABLED=0 GOTOOLCHAIN=local \
    go install -trimpath github.com/tianon/gosu@29b939aa5bd4dc588af765b8248f6e39150d2565

FROM postgres:16-alpine@sha256:e7642ac3e515e24afb33f63eb6a21f3326e4c0ae6110129f5ef206ee48502c93
RUN apk upgrade --no-cache busybox busybox-binsh ssl_client
COPY --from=gosu-build --chmod=0755 /out/gosu /usr/local/bin/gosu
RUN postgres --version && test "$(gosu postgres id -un)" = postgres
