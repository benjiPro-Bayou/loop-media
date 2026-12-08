# Sign-in failing

**Signal:** users cannot sign in, or every API call returns 401; the smoke
test fails at step 1.

## Checks

1. `$DC ps keycloak keycloak-init`: Keycloak healthy, setup job exited 0.
2. `curl -s localhost:8080/auth/realms/loop/.well-known/openid-configuration | jq .issuer`
   must equal core-api's `LOOP_OIDC_ISSUER` (`http://localhost:8080/auth/realms/loop`
   in development). An issuer mismatch makes every token fail.
3. `$DC logs --tail 50 core-api | grep -i jwks`: core-api must reach
   `LOOP_OIDC_JWKS_URL`.
4. Clock skew: tokens live 10 minutes. Compare `date -u` on the host with
   the Keycloak container.
5. One user only: OTP lost or locked. Staff can be reset by an admin.

## Fix

- Keycloak down: `$DC up -d --wait keycloak keycloak-init`.
- Issuer or JWKS setting wrong: correct `compose.dev.yml` (or the
  deployment's settings) and recreate core-api.
- Signing keys rotated and the old key removed too early: wait 10 minutes
  (token lifetime) or ask users to sign in again.
- Reset a user's OTP (development): `bash infra/compose/dev-reset-otp.sh <user>`.
  Never for `creator` without `--no-enrol` (the smoke test signs in with a
  password only).

**Escalate to:** platform engineer (Keycloak), security engineer for
signing-key problems.
