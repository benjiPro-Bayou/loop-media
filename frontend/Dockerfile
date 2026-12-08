# syntax=docker/dockerfile:1.7
# Frontend images. Build context: frontend/.
#
#   docker build --target web-client     -t loop/web-client     frontend
#   docker build --target admin-portal   -t loop/admin-portal   frontend
#   docker build --target finance-portal -t loop/finance-portal frontend
#
# web-client runs the Next.js standalone server on distroless Node.js as
# the non-root user (65532). The portals are static files on
# nginx-unprivileged (user 101) with their runtime settings and security
# headers rendered from LOOP_* variables. Run with a read-only root
# filesystem (see compose.dev.yml for the tmpfs paths).

ARG NODE_IMAGE=node:22-alpine@sha256:4e5e4d771c83a7427bf92fa7706b43a3bb0e0374ff2583319a4af2e46e05e694
ARG NODE_RUNTIME_IMAGE=gcr.io/distroless/nodejs22-debian12:nonroot@sha256:13593b7570658e8477de39e2f4a1dd25db2f836d68a0ba771251572d23bb4f8e
ARG NGINX_IMAGE=nginxinc/nginx-unprivileged:1.29-alpine@sha256:0c79d56aee561a1d81c63f00eee5fb5fe29279560cdc55e91425133104c7fbe6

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
      -w @loop/web-client -w @loop/admin-portal -w @loop/finance-portal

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
RUN npm run build -w @loop/admin-portal && npm run build -w @loop/finance-portal && \
    rm apps/admin-portal/dist/config.json apps/finance-portal/dist/config.json

FROM ${NGINX_IMAGE} AS portal-base
COPY packages/config/nginx/portal.conf.template /etc/nginx/templates/default.conf.template
ENV LOOP_API_BASE_URL=http://localhost:8080/v1 \
    LOOP_OIDC_AUTHORITY=http://localhost:8080/auth/realms/loop \
    LOOP_OIDC_ORIGIN=http://localhost:8080 \
    LOOP_CONNECT_SRC=http://localhost:8080 \
    NGINX_ENVSUBST_FILTER=^LOOP_
EXPOSE 8080
HEALTHCHECK --interval=10s --timeout=3s --start-period=5s --retries=3 \
  CMD ["wget", "-q", "-O", "/dev/null", "http://127.0.0.1:8080/healthz"]

FROM portal-base AS admin-portal
ENV LOOP_OIDC_CLIENT_ID=admin-portal
COPY --from=portals-build /src/apps/admin-portal/dist /usr/share/nginx/html

FROM portal-base AS finance-portal
ENV LOOP_OIDC_CLIENT_ID=finance-portal
COPY --from=portals-build /src/apps/finance-portal/dist /usr/share/nginx/html
