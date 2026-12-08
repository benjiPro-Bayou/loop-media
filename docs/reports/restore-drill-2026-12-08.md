# Restore drill, 8 December 2026

- Where: development Compose stack on the build sandbox (one host), main at
  64898a1 plus the backup and restore scripts from this PR.
- Who: Claude (engineering agent), for the product owner.
- Scenario: the PostgreSQL and MinIO volumes are lost; Vault and Keycloak
  survive.

## Timeline (UTC)

| Time | Step | Output |
| --- | --- | --- |
| 20:10:07 | `bash infra/compose/backup.sh backups/drill` | `postgres: 64K`, `minio: 15 objects`, `done in 2s` |
| 20:10:1x | `bash infra/compose/dev-credit.sh <payee> USD 999` (a write after the backup) | journal entries 13 to 14 |
| 20:10:14 | Disaster: `compose stop`; `compose rm -f postgres minio migrate minio-init`; `docker volume rm loop_postgres-data loop_minio-data` | volumes removed |
| | `compose up -d --wait vault vault-agent` | healthy |
| | `bash infra/compose/restore.sh backups/drill` | `postgres restored`, `minio restored: 15 objects`, `stack up in 71s`, `restored data matches the manifest; audit chain intact`, `restore finished in 72s` |
| 20:11:39 | `bash infra/compose/smoke-test.sh` | `smoke test passed` (10 steps, including token rotation, audit chain and grants) |

## Manifest at backup time

```
videos=15
comments=6
journal_entries=13
payouts=6
connectors=6
audit_rows=4
audit_head=345e618b9dbf77af5079e383e7fabe312f2e59fbcf9c816c150fbddc77380c30
objects=15
```

After the restore the same query returned the same values, and
`core-api audit-verify` reported the chain intact.

## Results

| Measure | Value |
| --- | --- |
| RTO (disaster to verified stack) | 85 s (restore 82 s, smoke test 3 s) |
| RPO | Data written after the backup is lost: journal entries went 14 to 13 after the restore. RPO equals the time since the last backup |
| Data integrity | Row counts, object count and audit chain head match; ledger balanced (smoke test and audit-verify) |

## Findings

1. The first backup attempt copied 0 objects without failing: `mc mirror`
   could not write to a folder owned by another user and still exited 0.
   Fixed: the mc container runs as the invoking user, and both scripts now
   compare object counts and fail on a mismatch.
2. The data set is small. Repeat with production-sized data before
   agreeing RTO and RPO targets.
3. Vault and Keycloak restores were not part of this drill. They are
   volume copies (documented in the backup guide) and need their own drill.

Handover acceptance asks that the receiving team restores a backup from
the drill without help; that is still to be done by them.
