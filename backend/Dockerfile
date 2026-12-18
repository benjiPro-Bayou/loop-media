# syntax=docker/dockerfile:1.7
# Images for core-api, migrate and media-worker. Multi-stage: build with the Go version
# in go.mod, run on distroless static as the non-root user (65532). The
# runtime image has no shell or package manager; run it with a read-only
# root filesystem.
#
#   docker build --target core-api -t loop/core-api backend
#   docker build --target migrate  -t loop/migrate  backend
#   docker build --target media-worker -t loop/media-worker backend

ARG GO_IMAGE=golang:1.26.12-alpine@sha256:e48d0fb2a2d1aa6959b08cc4424ac6ec0f166af3812b6beec13b56dfc401c674
ARG RUNTIME_IMAGE=gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab
# Statically linked ffmpeg and ffprobe (no shared libraries), so they run
# on distroless static. Built with libx264 (GPL): see ADR 0015.
ARG FFMPEG_IMAGE=mwader/static-ffmpeg:9.1@sha256:dd09509d8c2152bfa601c8c20e3dd166bde906d37951b9f7e8bbd922267f5ac9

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
    go build -ldflags="-s -w" -o /out/migrate ./cmd/migrate && \
    go build -ldflags="-s -w" -o /out/media-worker ./cmd/media-worker

# Development-only seeding tool (infra/compose/seed.sh). Built in its own
# stage so the core-api and migrate images never contain it.
FROM build AS build-dev-seed
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    go build -ldflags="-s -w" -o /out/dev-seed ./cmd/dev-seed

FROM ${RUNTIME_IMAGE} AS dev-seed
COPY --from=build-dev-seed /out/dev-seed /dev-seed
USER 65532:65532
ENTRYPOINT ["/dev-seed"]

# Development-only stand-in for Firebase Cloud Messaging (ADR 0031).
FROM build AS build-dev-fcm
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    go build -ldflags="-s -w" -o /out/dev-fcm ./cmd/dev-fcm

FROM ${RUNTIME_IMAGE} AS dev-fcm
COPY --from=build-dev-fcm /out/dev-fcm /dev-fcm
USER 65532:65532
EXPOSE 4004
ENTRYPOINT ["/dev-fcm"]

# Development-only checkout page of the fake payment provider (ADR 0034).
FROM build AS build-dev-pay
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    go build -ldflags="-s -w" -o /out/dev-pay ./cmd/dev-pay

FROM ${RUNTIME_IMAGE} AS dev-pay
COPY --from=build-dev-pay /out/dev-pay /dev-pay
USER 65532:65532
EXPOSE 4005
ENTRYPOINT ["/dev-pay"]

# Development-only stand-in for the visual classifier (ADR 0057).
FROM build AS build-dev-classifier
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    go build -ldflags="-s -w" -o /out/dev-classifier ./cmd/dev-classifier

FROM ${RUNTIME_IMAGE} AS dev-classifier
COPY --from=build-dev-classifier /out/dev-classifier /dev-classifier
USER 65532:65532
EXPOSE 4006
ENTRYPOINT ["/dev-classifier"]

FROM ${RUNTIME_IMAGE} AS migrate
COPY --from=build /out/migrate /migrate
USER 65532:65532
ENTRYPOINT ["/migrate"]

FROM ${FFMPEG_IMAGE} AS ffmpeg

FROM ${RUNTIME_IMAGE} AS media-worker
COPY --from=ffmpeg /ffmpeg /ffprobe /usr/local/bin/
COPY --from=build /out/media-worker /media-worker
USER 65532:65532
ENV LOOP_FFMPEG=/usr/local/bin/ffmpeg LOOP_FFPROBE=/usr/local/bin/ffprobe LOOP_WORK_DIR=/work
HEALTHCHECK --interval=10s --timeout=3s --start-period=20s --retries=3 CMD ["/media-worker", "healthcheck"]
ENTRYPOINT ["/media-worker"]

FROM ${RUNTIME_IMAGE} AS core-api
COPY --from=build /out/core-api /core-api
USER 65532:65532
EXPOSE 8080
HEALTHCHECK --interval=10s --timeout=3s --start-period=10s --retries=3 CMD ["/core-api", "healthcheck"]
ENTRYPOINT ["/core-api"]
