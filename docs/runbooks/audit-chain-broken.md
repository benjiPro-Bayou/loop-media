# Audit chain broken

**Signal:** `$DC exec core-api /core-api audit-verify` exits 1 with
`audit chain broken` and `broken_at`, `reason` (the smoke test runs it).

**What it means:** a row in `audit.events` was changed, deleted or inserted
out of order by someone who bypassed the database triggers, which needs
superuser or table-owner rights. Treat it as a security incident until
proved otherwise. The application role cannot do this.

## Checks (read-only)

1. Note the output: rows, `broken_at` (sequence number), reason.
2. Do not restart, migrate or "fix" anything yet. Preserve evidence:
   `bash infra/compose/backup.sh backups/incident-$(date -u +%Y%m%dT%H%M%SZ)`.
3. Look at the rows around the break:
   `$DC exec -T postgres psql -U postgres -d loop -c "SELECT seq, occurred_at, actor_id, action, subject_type, subject_id, details FROM audit.events WHERE seq BETWEEN <n-2> AND <n+2> ORDER BY seq"`
4. Who could have done it: PostgreSQL superuser and `loop_migrator`
   sessions, and anyone with access to the host or the volume. Check
   PostgreSQL logs and host access logs for the time window.
5. Compare with the most recent backup's manifest (`audit_head`) and with
   the business tables (payouts, connectors) for the affected subjects.

## Fix

- Do not rewrite the chain to make it pass. The evidence is the broken
  chain.
- If a restore is decided, restore to a backup whose audit head verifies,
  then re-apply legitimate changes made since, through the API.
- Rotate the PostgreSQL superuser and `loop_migrator` passwords
  (security guide).

**Escalate to:** security engineer immediately, and the product owner.
