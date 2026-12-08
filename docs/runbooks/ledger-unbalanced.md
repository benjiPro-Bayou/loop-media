# Ledger unbalanced or payouts failing

**Signal:** payout requests or approvals return 500; core-api logs show
`ledger rows are append-only` or `journal entry ... is not balanced`; or this query
returns rows:

```sh
$DC exec -T postgres psql -U postgres -d loop -c "SELECT journal_entry_id, currency, sum(amount_minor) FROM payments.postings GROUP BY 1,2 HAVING sum(amount_minor) <> 0"
```

**What it means:** the database refuses unbalanced entries at commit and
refuses changes to ledger rows. An unbalanced entry in the table therefore
means someone bypassed the triggers. A 500 on payouts usually means a
request tried to write something the triggers reject (a bug).

## Checks

1. `$DC logs --tail 100 core-api | grep -i -E 'ledger|payout'`, with the
   `X-Request-ID` the client saw.
2. Run the query above. Empty means the ledger is balanced and the problem
   is in the request path.
3. For a stuck payout:
   `SELECT id, status, requested_by, approved_by, created_at FROM payments.payouts WHERE id = '<id>'`.
   `pending_approval` needs a second finance user; sending to a bank is not
   built yet, so `approved` is the last status today.
4. Check the audit log for the payout: `SELECT * FROM audit.events WHERE subject_id = '<id>'`.

## Fix

- Never UPDATE or DELETE ledger rows. Corrections are new, balanced journal
  entries (a reversal), written through code that records an audit row.
  There is no reversal endpoint yet: raise it with the backend lead.
- Unbalanced rows present: treat like [audit-chain-broken.md](audit-chain-broken.md)
  (preserve evidence, security engineer).

**Escalate to:** backend lead and the finance owner; security engineer if
rows were changed.
