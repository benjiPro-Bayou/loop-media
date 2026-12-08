// Public settings, fixed at build time (NEXT_PUBLIC_*). Defaults match the
// development stack (compose.dev.yml): gateway on localhost:8080.
export const config = {
  apiBaseUrl: process.env.NEXT_PUBLIC_LOOP_API_URL ?? "http://localhost:8080/v1",
  oidcAuthority: process.env.NEXT_PUBLIC_LOOP_OIDC_AUTHORITY ?? "http://localhost:8080/auth/realms/loop",
  oidcClientId: process.env.NEXT_PUBLIC_LOOP_OIDC_CLIENT_ID ?? "web-client",
  publicOrigin: process.env.NEXT_PUBLIC_LOOP_WEB_ORIGIN ?? "http://localhost:3000",
};
