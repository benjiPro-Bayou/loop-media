# syntax=docker/dockerfile:1.7
# Frontend images. Build context: frontend/.
#
#   docker build --target web-client -t loop/web-client frontend
#   docker build --build-context backend=backend --target admin-portal   -t loop/admin-portal   frontend
#   docker build --build-context backend=backend --target finance-portal -t loop/finance-portal frontend
#
# Every image runs on distroless as the non-root user 65532 with a
# read-only root filesystem. web-client is the Next.js standalone server on
# distroless Node.js. The portals are static files served by
# backend/cmd/static-server on distroless static (no OS packages), which
# also renders their public settings and security headers from LOOP_*
# variables.

ARG NODE_IMAGE=node:24-alpine@sha256:c20202e30389495313c0525dea9595a486ff2b09dda6bdf40bf95706e2498a54
ARG NODE_RUNTIME_IMAGE=gcr.io/distroless/nodejs24-debian13:nonroot@sha256:205ca5a5517c7c6177471aa27774daa918e87e291796688877eded3b01e3f8b6
ARG GO_IMAGE=golang:1.26.11-alpine@sha256:ecb67f987aa1a57794c91d19ade7ae0209f2f0f5496aaef9e6ae85ddf92d02ab
ARG STATIC_IMAGE=gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5

FROM ${NODE_IMAGE} AS build
# A build behind a TLS-inspecting proxy can pass its CA as a build secret
# (--secret id=extra_ca,src=ca.crt). It stays in this stage only.
RUN --mount=type=secret,id=extra_ca,required=false \
    if [ -s /run/secrets/extra_ca ]; then cat /run/secrets/extra_ca >> /etc/ssl/certs/ca-certificates.crt; fi
ENV NODE_EXTRA_CA_CERTS=/etc/ssl/certs/ca-certificates.crt NEXT_TELEMETRY_DISABLED=1 CI=1
WORKDIR /src
COPY . .
# Only the workspaces these images need (the mobile app is not built here).
RUN --mount=type=cache,target=/root/.npm \
    npm ci --no-audit --no-fund \
      -w @loop/web-client -w @loop/admin-portal -w @loop/finance-portal -w @loop/helpdesk-portal -w @loop/business-portal

FROM build AS web-client-build
# Public settings are fixed at build time in Next.js (NEXT_PUBLIC_*).
ARG NEXT_PUBLIC_LOOP_API_URL=http://localhost:8080/v1
ARG NEXT_PUBLIC_LOOP_OIDC_AUTHORITY=http://localhost:8080/auth/realms/loop
ARG NEXT_PUBLIC_LOOP_OIDC_CLIENT_ID=web-client
ARG NEXT_PUBLIC_LOOP_WEB_ORIGIN=http://localhost:3000
RUN npm run build -w @loop/web-client && \
    cp -r apps/web-client/.next/static apps/web-client/.next/standalone/apps/web-client/.next/static

FROM ${NODE_RUNTIME_IMAGE} AS web-client
WORKDIR /app
COPY --from=web-client-build --chown=65532:65532 /src/apps/web-client/.next/standalone ./
USER 65532:65532
ENV NODE_ENV=production PORT=3000 HOSTNAME=0.0.0.0 NEXT_TELEMETRY_DISABLED=1
EXPOSE 3000
HEALTHCHECK --interval=10s --timeout=3s --start-period=10s --retries=3 \
  CMD ["/nodejs/bin/node", "-e", "fetch('http://127.0.0.1:3000/healthz').then(r=>process.exit(r.ok?0:1),()=>process.exit(1))"]
CMD ["apps/web-client/server.js"]

FROM build AS portals-build
RUN npm run build -w @loop/admin-portal && npm run build -w @loop/finance-portal && npm run build -w @loop/helpdesk-portal && npm run build -w @loop/business-portal && \
    rm apps/admin-portal/dist/config.json apps/finance-portal/dist/config.json apps/helpdesk-portal/dist/config.json apps/business-portal/dist/config.json

# The portals' file server, from the backend module (build context
# "backend"). Standard library only, so no download is needed.
FROM ${GO_IMAGE} AS static-server
ENV CGO_ENABLED=0 GOFLAGS=-trimpath GOTOOLCHAIN=local
WORKDIR /src
COPY --from=backend go.mod go.sum ./
COPY --from=backend cmd/static-server ./cmd/static-server
RUN go build -ldflags="-s -w" -o /out/static-server ./cmd/static-server

FROM ${STATIC_IMAGE} AS portal-base
COPY --from=static-server /out/static-server /static-server
USER 65532:65532
ENV LOOP_STATIC_ROOT=/srv \
    LOOP_LISTEN=:8080 \
    LOOP_API_BASE_URL=http://localhost:8080/v1 \
    LOOP_OIDC_AUTHORITY=http://localhost:8080/auth/realms/loop \
    LOOP_CONNECT_SRC=http://localhost:8080
EXPOSE 8080
HEALTHCHECK --interval=10s --timeout=3s --start-period=5s --retries=3 CMD ["/static-server", "healthcheck"]
ENTRYPOINT ["/static-server"]

FROM portal-base AS admin-portal
ENV LOOP_OIDC_CLIENT_ID=admin-portal \
    LOOP_MEDIA_SRC=http://localhost:8080
COPY --from=portals-build /src/apps/admin-portal/dist /srv

FROM portal-base AS finance-portal
ENV LOOP_OIDC_CLIENT_ID=finance-portal
COPY --from=portals-build /src/apps/finance-portal/dist /srv

FROM portal-base AS helpdesk-portal
ENV LOOP_OIDC_CLIENT_ID=helpdesk-portal
COPY --from=portals-build /src/apps/helpdesk-portal/dist /srv

FROM portal-base AS business-portal
ENV LOOP_OIDC_CLIENT_ID=business-portal \
    LOOP_MEDIA_SRC=http://localhost:8080
COPY --from=portals-build /src/apps/business-portal/dist /srv
