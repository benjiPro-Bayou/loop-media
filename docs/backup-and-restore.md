# Backup and disaster recovery

Audience: operations. Covers the development and single-host Compose stack.
Production (two data-centre sites, RKE2) needs the additions in the last
section.

## What holds state

| Store | Volume | Holds | Backed up by |
| --- | --- | --- | --- |
| PostgreSQL | `loop_postgres-data` | Every module's data: users, videos, comments, ledger, payouts, connectors, audit log, outbox | `backup.sh` (pg_dump) |
| MinIO | `loop_minio-data` | Video files | `backup.sh` (mc mirror) |
| Vault | `loop_vault-data`, `loop_vault-init` | Every secret; the unseal key and root token (development) | Volume copy, below. Keep apart: these are secrets |
| Keycloak | `loop_keycloak-data` | Users, OTP enrolments, sessions, realm keys | Volume copy, below. Realm settings are also in `infra/compose/keycloak/loop-realm.json` |
| NATS, OpenSearch, Redis | `loop_nats-data`, `loop_opensearch-data`, none | Nothing that is not rebuilt: NATS holds events for 7 days after they are sent, OpenSearch indexes are rebuilt from PostgreSQL with `core-api search-reindex`, Redis holds rate-limit counters | Not backed up |

## Back up

```sh
bash infra/compose/backup.sh                 # writes backups/<UTC time>/
bash infra/compose/backup.sh /path/to/dir    # or a folder of your choice
```

It writes `postgres-loop.dump` (pg_dump custom format), `minio/<bucket>/`
and `manifest.txt` (row counts, object count and the audit chain head).
It fails if any object was not copied. The folder is created with owner-only
permissions; copy it off the host.

Vault and Keycloak, encrypted, with their own passphrase file:

```sh
LOOP_BACKUP_PASSPHRASE_FILE=~/loop-backup.pass bash infra/compose/backup-secrets.sh
```

It stops Vault and Keycloak for a consistent copy, writes
`vault-data`, `vault-init` and `keycloak-data` archives encrypted with
AES-256 (openssl, PBKDF2, 600,000 iterations) to `secrets-backup/<time>/`,
and starts the stack again. `vault-init` holds the unseal key and root
token: keep these archives apart from the data backups and the passphrase
apart from both.

## Restore

Into a stack whose PostgreSQL and MinIO volumes are empty (a new machine,
or the volumes were lost), with Vault holding the same secrets as when the
backup was taken (restore the Vault volumes first if they were lost too):

```sh
bash infra/compose/restore.sh backups/<folder>
bash infra/compose/smoke-test.sh
```

`restore.sh` starts PostgreSQL alone, refuses to restore over a database
that already has tables, restores the dump, starts MinIO and recreates
buckets and the core-api user, copies the objects back, starts everything
else, then checks the audit chain and compares row counts and the audit
head with the manifest.

To restore Vault and Keycloak:
`LOOP_BACKUP_PASSPHRASE_FILE=... bash infra/compose/restore-secrets.sh secrets-backup/<folder>`.
It checks every archive decrypts before replacing anything.

Drill for both (`bash infra/compose/secrets-drill.sh`), run 8 December 2026:
backup, delete the three volumes, restore. The secrets (compared by hash),
the realm signing keys and the issuer were unchanged and the smoke test
passed; **RTO 93 s**. A full drill of data and secrets together is
`restore-drill.sh` followed by `secrets-drill.sh`.

## Drill, 8 December 2026

Run on the development stack in the build sandbox. Full record:
[reports/restore-drill-2026-12-08.md](reports/restore-drill-2026-12-08.md).

| Step | Result |
| --- | --- |
| Backup (`backup.sh backups/drill`) | 2 s. 64 KB dump, 15 objects; 15 videos, 6 comments, 13 journal entries, 6 payouts, 6 connectors, 4 audit rows |
| Write after the backup | One more journal entry (a test credit): 14 entries |
| Disaster | Stack stopped; PostgreSQL and MinIO containers and volumes deleted |
| Restore (`restore.sh backups/drill`) | 72 s to a healthy stack, counts and audit head match the manifest, audit chain intact |
| Verify (`smoke-test.sh`) | Passed |
| **RTO measured** | **85 s** from disaster to a verified stack |
| **RPO measured** | Everything since the last backup is lost: the post-backup journal entry was gone (13 entries). RPO equals the backup interval |

This is a small data set on one host. Restore time grows with data size;
measure again with production-sized data before agreeing targets.

## What production needs (not built)

- **RPO targets are not agreed yet.** With nightly dumps, RPO is up to 24
  hours, which is not acceptable for the ledger. Use continuous WAL
  archiving (for example pgBackRest) to a second site for point-in-time
  recovery, plus a streaming replica.
- MinIO site replication or bucket replication to the second site.
- Vault: integrated storage (Raft) snapshots on a schedule, auto-unseal
  keys held in the second site's KMS or HSM.
- Keycloak in production mode on its own PostgreSQL database, backed up
  with the same WAL archiving.
- A scheduled restore test, at least quarterly, recording RTO and RPO here.
- Decide retention per data class (risk R-05, OQ-H1).
