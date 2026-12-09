-- +goose Up
-- Customer support tickets (design board "Support desk"). A ticket belongs
-- to the user who filed it; agents with the support role answer it.
-- Requester and agent ids point into users without cross-module keys.
CREATE TABLE helpdesk.tickets (
    id                 uuid PRIMARY KEY,
    number             bigint      NOT NULL GENERATED ALWAYS AS IDENTITY (START WITH 10001) UNIQUE,
    requester_id       uuid        NOT NULL,
    subject            text        NOT NULL CHECK (char_length(subject) BETWEEN 1 AND 120),
    category           text        NOT NULL CHECK (category IN ('account', 'payments', 'content', 'safety', 'other')),
    channel            text        NOT NULL CHECK (channel IN ('app', 'web')),
    priority           text        NOT NULL DEFAULT 'normal' CHECK (priority IN ('low', 'normal', 'high', 'urgent')),
    status             text        NOT NULL DEFAULT 'new' CHECK (status IN ('new', 'open', 'pending', 'solved')),
    assignee_id        uuid,
    created_at         timestamptz NOT NULL DEFAULT now(),
    updated_at         timestamptz NOT NULL DEFAULT now(),
    first_response_at  timestamptz,
    solved_at          timestamptz,
    -- When the first agent reply is due (set from the priority).
    sla_due_at         timestamptz NOT NULL,
    CHECK ((status = 'solved') = (solved_at IS NOT NULL))
);
CREATE INDEX tickets_queue_idx ON helpdesk.tickets (status, sla_due_at, id);
CREATE INDEX tickets_assignee_idx ON helpdesk.tickets (assignee_id, status, sla_due_at, id);
CREATE INDEX tickets_requester_idx ON helpdesk.tickets (requester_id, created_at DESC, id DESC);

-- The conversation. Internal notes are written by agents and never shown
-- to the requester.
CREATE TABLE helpdesk.messages (
    id          uuid PRIMARY KEY,
    ticket_id   uuid        NOT NULL REFERENCES helpdesk.tickets (id),
    author_id   uuid        NOT NULL,
    from_agent  boolean     NOT NULL,
    internal    boolean     NOT NULL DEFAULT false,
    body        text        NOT NULL CHECK (char_length(body) BETWEEN 1 AND 5000),
    created_at  timestamptz NOT NULL DEFAULT now(),
    CHECK (from_agent OR NOT internal)
);
CREATE INDEX messages_ticket_idx ON helpdesk.messages (ticket_id, created_at, id);

-- Canned replies. Agents insert one into the reply box and edit it.
CREATE TABLE helpdesk.macros (
    id          uuid PRIMARY KEY,
    title       text        NOT NULL UNIQUE CHECK (char_length(title) BETWEEN 1 AND 60),
    body        text        NOT NULL CHECK (char_length(body) BETWEEN 1 AND 2000),
    created_at  timestamptz NOT NULL DEFAULT now()
);
INSERT INTO helpdesk.macros (id, title, body) VALUES
  ('6f1e0c3a-8b2d-4c5e-9f10-1a2b3c4d5e01', 'Account recovery',
   'Thanks for reaching out. To get you back into your account, sign out on every device, then use "Forgot password" on the sign-in screen. If the code does not arrive, reply here and we will check your account details.'),
  ('6f1e0c3a-8b2d-4c5e-9f10-1a2b3c4d5e02', 'Appeal status',
   'Thanks for your patience. Your report or appeal is with our Trust & Safety team. You will get a notification in the app as soon as there is a decision.'),
  ('6f1e0c3a-8b2d-4c5e-9f10-1a2b3c4d5e03', 'Payout timing',
   'Payouts are reviewed by our finance team before they are sent. Once approved, the money usually reaches your account within a few working days, depending on your bank.'),
  ('6f1e0c3a-8b2d-4c5e-9f10-1a2b3c4d5e04', 'Need more details',
   'Thanks for getting in touch. Could you tell us a little more, such as when it happened and what you see on screen? A screenshot helps too.');

-- +goose Down
DROP TABLE helpdesk.macros;
DROP TABLE helpdesk.messages;
DROP TABLE helpdesk.tickets;
