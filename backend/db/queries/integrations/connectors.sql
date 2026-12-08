-- name: InsertConnector :one
INSERT INTO integrations.connectors (id, name, kind, created_by)
VALUES (sqlc.arg(id), sqlc.arg(name), sqlc.arg(kind), sqlc.arg(created_by))
RETURNING *;

-- name: ListConnectors :many
SELECT * FROM integrations.connectors
WHERE (sqlc.narg(after_at)::timestamptz IS NULL
       OR (created_at, id) > (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY created_at, id
LIMIT sqlc.arg(row_limit);

-- name: LockConnector :one
SELECT * FROM integrations.connectors WHERE id = sqlc.arg(id) FOR UPDATE;

-- name: NextVersionNumber :one
SELECT (COALESCE(max(number), 0) + 1)::integer AS next
FROM integrations.connector_versions WHERE connector_id = sqlc.arg(connector_id);

-- name: InsertConnectorVersion :one
INSERT INTO integrations.connector_versions (id, connector_id, number, state, base_url, settings, secret_refs, created_by)
VALUES (sqlc.arg(id), sqlc.arg(connector_id), sqlc.arg(number), 'draft', sqlc.arg(base_url), sqlc.arg(settings), sqlc.arg(secret_refs), sqlc.arg(created_by))
RETURNING *;
