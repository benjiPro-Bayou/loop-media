-- name: ListRules :many
SELECT r.*, COALESCE(l.code, '')::text AS list_code,
  (SELECT count(*) FROM moderation.rule_hits h WHERE h.rule_id = r.id AND h.created_at > now() - interval '24 hours')::bigint AS hits_24h,
  (SELECT count(*) FROM moderation.rule_hits h JOIN moderation.reports p ON p.id = h.report_id
     WHERE h.rule_id = r.id AND p.status <> 'open' AND h.created_at > now() - interval '30 days')::bigint AS reviewed_30d,
  (SELECT count(*) FROM moderation.rule_hits h JOIN moderation.reports p ON p.id = h.report_id
     WHERE h.rule_id = r.id AND p.status = 'no_violation' AND h.created_at > now() - interval '30 days')::bigint AS no_violation_30d
FROM moderation.rules r
LEFT JOIN moderation.keyword_lists l ON l.id = r.list_id
ORDER BY r.code
LIMIT 500;

-- name: EnabledRules :many
SELECT r.id, r.code, r.kind, r.surfaces, r.action, COALESCE(l.code, '')::text AS list_code, COALESCE(l.terms, '{}')::text[] AS terms
FROM moderation.rules r
LEFT JOIN moderation.keyword_lists l ON l.id = r.list_id
WHERE r.enabled
ORDER BY r.code;

-- name: GetRule :one
SELECT * FROM moderation.rules WHERE id = sqlc.arg(id);

-- name: InsertRule :one
INSERT INTO moderation.rules (id, name, enabled, kind, list_id, surfaces, action, updated_by)
VALUES (sqlc.arg(id), sqlc.arg(name), sqlc.arg(enabled), sqlc.arg(kind), sqlc.narg(list_id), sqlc.arg(surfaces)::text[], sqlc.arg(action), sqlc.arg(updated_by))
RETURNING *;

-- name: UpdateRule :one
UPDATE moderation.rules
SET name = sqlc.arg(name), enabled = sqlc.arg(enabled), kind = sqlc.arg(kind), list_id = sqlc.narg(list_id),
    surfaces = sqlc.arg(surfaces)::text[], action = sqlc.arg(action), updated_by = sqlc.arg(updated_by), updated_at = now()
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: ListKeywordLists :many
SELECT * FROM moderation.keyword_lists ORDER BY code LIMIT 500;

-- name: GetKeywordList :one
SELECT * FROM moderation.keyword_lists WHERE id = sqlc.arg(id);

-- name: InsertKeywordList :one
INSERT INTO moderation.keyword_lists (id, code, name, terms, updated_by)
VALUES (sqlc.arg(id), sqlc.arg(code), sqlc.arg(name), sqlc.arg(terms)::text[], sqlc.arg(updated_by))
ON CONFLICT (code) DO NOTHING
RETURNING *;

-- name: UpdateKeywordList :one
UPDATE moderation.keyword_lists
SET name = sqlc.arg(name), terms = sqlc.arg(terms)::text[], updated_by = sqlc.arg(updated_by), updated_at = now()
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: CountKeywordLists :one
SELECT count(*) FROM moderation.keyword_lists;

-- name: ListBlockedDomains :many
SELECT * FROM moderation.blocked_domains
WHERE (sqlc.arg(query)::text = '' OR domain LIKE '%' || sqlc.arg(query)::text || '%')
  AND (sqlc.narg(after_at)::timestamptz IS NULL OR (created_at, id) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(row_limit);

-- name: AllBlockedDomains :many
SELECT domain FROM moderation.blocked_domains LIMIT 200000;

-- name: CountBlockedDomains :one
SELECT count(*) FROM moderation.blocked_domains;

-- name: InsertBlockedDomain :one
INSERT INTO moderation.blocked_domains (id, domain, reason, added_by)
VALUES (sqlc.arg(id), sqlc.arg(domain), sqlc.arg(reason), sqlc.arg(added_by))
ON CONFLICT (domain) DO UPDATE SET reason = EXCLUDED.reason
RETURNING *;

-- name: DeleteBlockedDomain :execrows
DELETE FROM moderation.blocked_domains WHERE domain = sqlc.arg(domain);

-- name: InsertRuleHit :exec
INSERT INTO moderation.rule_hits (id, rule_id, surface, author_id, target_type, target_id, report_id)
VALUES (sqlc.arg(id), sqlc.arg(rule_id), sqlc.arg(surface), sqlc.arg(author_id), sqlc.narg(target_type), sqlc.narg(target_id), sqlc.narg(report_id));

-- name: PurgeRuleHits :execrows
DELETE FROM moderation.rule_hits WHERE created_at < now() - interval '90 days';
