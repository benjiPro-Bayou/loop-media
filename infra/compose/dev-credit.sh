#!/usr/bin/env bash
# Development only: records money owed to a payee with a balanced journal
# entry (debit gift revenue, credit payee liability), standing in for coin
# gift earnings until that module exists, so payouts can be exercised
# locally. Never part of a deployment.
#   bash infra/compose/dev-credit.sh <payee-user-id> <currency> <minor-units>
set -euo pipefail
[[ ${1:-} =~ ^[0-9a-f-]{36}$ ]] || { echo "not a user id: ${1:-}" >&2; exit 2; }
[[ ${2:-} =~ ^[A-Z]{3}$ ]] || { echo "not a currency code: ${2:-}" >&2; exit 2; }
[[ ${3:-} =~ ^[1-9][0-9]{0,14}$ ]] || { echo "not an amount in minor units: ${3:-}" >&2; exit 2; }
docker compose -f "${COMPOSE_FILE_PATH:-compose.dev.yml}" exec -T postgres \
  psql -v ON_ERROR_STOP=1 -U postgres -d loop -qtA \
  -v payee="$1" -v cur="$2" -v amt="$3" <<'SQL'
BEGIN;
INSERT INTO payments.accounts (id, code, owner_id, currency)
SELECT gen_random_uuid(), 'gift_revenue', NULL, :'cur'
WHERE NOT EXISTS (SELECT 1 FROM payments.accounts WHERE code = 'gift_revenue' AND owner_id IS NULL AND currency = :'cur');
WITH liab AS (
  INSERT INTO payments.accounts (id, code, owner_id, currency)
  VALUES (gen_random_uuid(), 'payee_liability', :'payee'::uuid, :'cur')
  ON CONFLICT (code, owner_id, currency) DO UPDATE SET code = EXCLUDED.code RETURNING id
), rev AS (
  SELECT id FROM payments.accounts WHERE code = 'gift_revenue' AND owner_id IS NULL AND currency = :'cur' LIMIT 1
), je AS (
  INSERT INTO payments.journal_entries (id, kind, reference, created_by)
  VALUES (gen_random_uuid(), 'dev_credit', gen_random_uuid(), :'payee'::uuid) RETURNING id
)
INSERT INTO payments.postings (id, journal_entry_id, account_id, amount_minor, currency)
SELECT gen_random_uuid(), je.id, rev.id, :'amt'::bigint, :'cur' FROM je, rev
UNION ALL
SELECT gen_random_uuid(), je.id, liab.id, -:'amt'::bigint, :'cur' FROM je, liab;
COMMIT;
SQL
echo "credited $3 $2 (minor units) to $1"
