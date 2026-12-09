# syntax=docker/dockerfile:1.7
# Images for core-api and migrate. Multi-stage: build with the Go version
# in go.mod, run on distroless static as the non-root user (65532). The
# runtime image has no shell or package manager; run it with a read-only
# root filesystem.
#
#   docker build --target core-api -t loop/core-api backend
#   docker build --target migrate  -t loop/migrate  backend

ARG GO_IMAGE=golang:1.26.11-alpine@sha256:ecb67f987aa1a57794c91d19ade7ae0209f2f0f5496aaef9e6ae85ddf92d02ab
ARG RUNTIME_IMAGE=gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab

FROM ${GO_IMAGE} AS build
# A build behind a TLS-inspecting proxy can pass its CA as a build secret
# (--secret id=extra_ca,src=ca.crt). It stays in this stage only.
RUN --mount=type=secret,id=extra_ca,required=false \
    if [ -s /run/secrets/extra_ca ]; then cat /run/secrets/extra_ca >> /etc/ssl/certs/ca-certificates.crt; fi
ENV CGO_ENABLED=0 GOFLAGS=-trimpath GOTOOLCHAIN=local
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    go build -ldflags="-s -w" -o /out/core-api ./cmd/core-api && \
    go build -ldflags="-s -w" -o /out/migrate ./cmd/migrate

# Development-only seeding tool (infra/compose/seed.sh). Built in its own
# stage so the core-api and migrate images never contain it.
FROM build AS build-dev-seed
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    go build -ldflags="-s -w" -o /out/dev-seed ./cmd/dev-seed

FROM ${RUNTIME_IMAGE} AS dev-seed
COPY --from=build-dev-seed /out/dev-seed /dev-seed
USER 65532:65532
ENTRYPOINT ["/dev-seed"]

FROM ${RUNTIME_IMAGE} AS migrate
COPY --from=build /out/migrate /migrate
USER 65532:65532
ENTRYPOINT ["/migrate"]

FROM ${RUNTIME_IMAGE} AS core-api
COPY --from=build /out/core-api /core-api
USER 65532:65532
EXPOSE 8080
HEALTHCHECK --interval=10s --timeout=3s --start-period=10s --retries=3 CMD ["/core-api", "healthcheck"]
ENTRYPOINT ["/core-api"]
