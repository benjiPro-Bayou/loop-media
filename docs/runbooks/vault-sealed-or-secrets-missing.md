# Vault sealed or secrets missing

**Signal:** `vault-agent` unhealthy; other services stay in `created`
because they wait for it; logs show missing files under `/run/secrets`.

**What it means:** the agent has not rendered every file in
`infra/compose/vault/agent-files.txt`. Usually Vault is sealed (after a
restart, until `vault-bootstrap` runs) or the agent's AppRole login expired.

## Checks

1. `$DC ps -a vault vault-bootstrap vault-agent`.
2. `$DC exec vault vault status` (as `VAULT_ADDR=http://127.0.0.1:8200`):
   `Sealed true` means sealed.
3. `$DC logs --tail 30 vault-agent`: `permission denied` or `invalid role
   or secret ID` means the AppRole login failed.
4. Which file is missing:
   `$DC exec vault-agent sh -c 'while read f; do [ -s /secrets/$f ] || echo missing $f; done </etc/vault-agent/agent-files.txt'`

## Fix

- Sealed: `$DC up -d --wait` runs `vault-bootstrap` again, which unseals
  with the key on the `vault-init` volume.
- AppRole failure: `$DC up -d --force-recreate vault-bootstrap vault-agent`
  issues a new secret ID.
- A secret path is missing in Vault (new service added): the bootstrap
  writes missing paths on every run; `$DC up -d --wait`.
- The `vault-init` volume is lost: Vault data cannot be unsealed. Restore
  `vault-init` and `vault-data` from the secrets backup
  ([backup-and-restore.md](../backup-and-restore.md)). Without a backup, the
  only way out is `$DC down -v` (all data lost).

**Done when:** `vault-agent` is healthy and the other services start.

**Escalate to:** platform engineer; security engineer if the unseal key or
root token may have leaked.
