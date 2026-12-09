-- +goose Up
-- One-to-one conversations. user_a < user_b, so a pair has one row.
CREATE TABLE messages.conversations (
    id               uuid PRIMARY KEY,
    user_a           uuid        NOT NULL,
    user_b           uuid        NOT NULL,
    created_at       timestamptz NOT NULL DEFAULT now(),
    last_message_at  timestamptz NOT NULL DEFAULT now(),
    CHECK (user_a < user_b),
    UNIQUE (user_a, user_b)
);
CREATE INDEX conversations_a_idx ON messages.conversations (user_a, last_message_at DESC, id DESC);
CREATE INDEX conversations_b_idx ON messages.conversations (user_b, last_message_at DESC, id DESC);

CREATE TABLE messages.messages (
    id               uuid PRIMARY KEY,
    conversation_id  uuid        NOT NULL REFERENCES messages.conversations (id),
    sender_id        uuid        NOT NULL,
    body             text        NOT NULL CHECK (char_length(body) BETWEEN 1 AND 1000),
    created_at       timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX messages_conversation_idx ON messages.messages (conversation_id, created_at DESC, id DESC);

-- How far each member has read.
CREATE TABLE messages.reads (
    conversation_id  uuid        NOT NULL REFERENCES messages.conversations (id),
    user_id          uuid        NOT NULL,
    last_read_at     timestamptz NOT NULL,
    PRIMARY KEY (conversation_id, user_id)
);

-- +goose Down
DROP TABLE messages.reads;
DROP TABLE messages.messages;
DROP TABLE messages.conversations;
