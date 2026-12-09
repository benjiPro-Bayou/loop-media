-- name: InsertTicket :one
INSERT INTO helpdesk.tickets (id, requester_id, subject, category, channel, priority, sla_due_at)
VALUES (sqlc.arg(id), sqlc.arg(requester_id), sqlc.arg(subject), sqlc.arg(category), sqlc.arg(channel),
        sqlc.arg(priority), sqlc.arg(sla_due_at))
RETURNING *;

-- name: InsertMessage :one
INSERT INTO helpdesk.messages (id, ticket_id, author_id, from_agent, internal, body)
VALUES (sqlc.arg(id), sqlc.arg(ticket_id), sqlc.arg(author_id), sqlc.arg(from_agent), sqlc.arg(internal), sqlc.arg(body))
RETURNING *;

-- name: GetTicket :one
SELECT * FROM helpdesk.tickets WHERE id = sqlc.arg(id);

-- name: GetTicketForUpdate :one
SELECT * FROM helpdesk.tickets WHERE id = sqlc.arg(id) FOR UPDATE;

-- name: ListTicketsByRequester :many
SELECT * FROM helpdesk.tickets
WHERE requester_id = sqlc.arg(requester_id)
  AND (sqlc.narg(after_at)::timestamptz IS NULL
       OR (created_at, id) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(row_limit);

-- name: ListQueue :many
-- Views: mine (assigned to the agent, new or open), unassigned (new or
-- open), pending (waiting on the customer), solved. Soonest SLA first.
SELECT * FROM helpdesk.tickets
WHERE CASE sqlc.arg(view)::text
        WHEN 'mine'       THEN assignee_id = sqlc.arg(agent_id) AND status IN ('new', 'open')
        WHEN 'unassigned' THEN assignee_id IS NULL AND status IN ('new', 'open')
        WHEN 'pending'    THEN status = 'pending'
        WHEN 'solved'     THEN status = 'solved'
        ELSE false
      END
  AND (sqlc.narg(after_at)::timestamptz IS NULL
       OR (sla_due_at, id) > (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY sla_due_at, id
LIMIT sqlc.arg(row_limit);

-- name: QueueCounts :one
SELECT
  count(*) FILTER (WHERE assignee_id = sqlc.arg(agent_id) AND status IN ('new', 'open'))::bigint AS mine,
  count(*) FILTER (WHERE assignee_id IS NULL AND status IN ('new', 'open'))::bigint             AS unassigned,
  count(*) FILTER (WHERE status = 'pending')::bigint                                           AS pending,
  count(*) FILTER (WHERE status IN ('new', 'open') AND first_response_at IS NULL
                   AND sla_due_at < sqlc.arg(now))::bigint                                     AS breaching
FROM helpdesk.tickets
WHERE status <> 'solved';

-- name: UpdateTicket :one
UPDATE helpdesk.tickets
SET assignee_id = sqlc.narg(assignee_id), priority = sqlc.arg(priority), status = sqlc.arg(status),
    sla_due_at = sqlc.arg(sla_due_at), first_response_at = sqlc.narg(first_response_at),
    solved_at = sqlc.narg(solved_at), updated_at = now()
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: ListMessages :many
-- The whole conversation, oldest first, capped. Internal notes only when
-- asked for (agents).
SELECT * FROM helpdesk.messages
WHERE ticket_id = sqlc.arg(ticket_id) AND (sqlc.arg(include_internal)::boolean OR NOT internal)
ORDER BY created_at, id
LIMIT sqlc.arg(row_limit);

-- name: ListMacros :many
SELECT * FROM helpdesk.macros ORDER BY title;

-- name: CountMessages :one
SELECT count(*) FROM helpdesk.messages WHERE ticket_id = sqlc.arg(ticket_id);

-- name: CountUnsolvedByRequester :one
SELECT count(*) FROM helpdesk.tickets WHERE requester_id = sqlc.arg(requester_id) AND status <> 'solved';
