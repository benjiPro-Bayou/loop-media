# core-api not ready

**Signal:** `$DC ps` shows core-api `unhealthy` or restarting; the gateway
returns 502 on `/v1`; `curl localhost:8080/healthz` fails.

**What it means:** `/readyz` pings PostgreSQL. Not ready means core-api
cannot reach the database, or did not start (bad setting, missing secret
file, migration failed).

## Checks

1. `$DC logs --tail 50 core-api`. Look for a JSON line with `"level":"ERROR"`.
   - `config: missing or invalid [...]`: a setting is wrong (see the
     deployment guide's settings table).
   - `open /run/secrets/...: no such file`: secrets not rendered, go to
     [vault-sealed-or-secrets-missing.md](vault-sealed-or-secrets-missing.md).
   - `connect: ... password authentication failed`: the `loop_app` password
     in Vault differs from the database (after a rotation).
2. `$DC ps -a migrate`: it must have exited 0. If not,
   `$DC logs migrate` names the failing migration.
3. `$DC ps postgres redis`: both healthy?

## Fix

- Setting or secret: correct it, then `$DC up -d --wait core-api`.
- Migration failed: fix the migration in a new commit (never edit an applied
  one), rebuild migrate, `$DC up -d --wait`.
- Password mismatch: set the role's password to the Vault value as the
  `postgres` superuser (`ALTER ROLE loop_app PASSWORD '...'`), restart
  core-api.
- PostgreSQL down: `$DC logs postgres`; if the volume is damaged, restore
  ([backup-and-restore.md](../backup-and-restore.md)).

**Done when:** `$DC ps core-api` is healthy and the smoke test passes.

**Escalate to:** backend lead.
