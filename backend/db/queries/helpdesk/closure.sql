-- name: EraseTicketMessages :exec
DELETE FROM helpdesk.messages m USING helpdesk.tickets t WHERE t.id = m.ticket_id AND t.requester_id = sqlc.arg(user_id);

-- name: EraseTickets :exec
DELETE FROM helpdesk.tickets WHERE requester_id = sqlc.arg(user_id);

-- name: ExportTickets :one
SELECT jsonb_build_object('support_tickets', (
    SELECT coalesce(jsonb_agg(jsonb_build_object('number', t.number, 'subject', t.subject, 'status', t.status, 'created_at', t.created_at,
        'messages', (SELECT coalesce(jsonb_agg(jsonb_build_object('from_support', m.from_agent, 'body', m.body, 'at', m.created_at) ORDER BY m.created_at), '[]')
                     FROM helpdesk.messages m WHERE m.ticket_id = t.id AND NOT m.internal)) ORDER BY t.created_at), '[]')
    FROM helpdesk.tickets t WHERE t.requester_id = sqlc.arg(user_id)))::jsonb AS data;
