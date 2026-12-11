-- +goose Up
-- Message requests (OQ-N3 default, ADR 0013): a conversation is in a
-- member's Requests until that member accepts it. Opening a conversation,
-- sending in it, following the sender when they write, or accepting it
-- puts it in the inbox.
CREATE TABLE messages.acceptances (
    conversation_id  uuid        NOT NULL REFERENCES messages.conversations (id),
    user_id          uuid        NOT NULL,
    accepted_at      timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (conversation_id, user_id)
);
-- Conversations from before requests existed stay in both inboxes.
INSERT INTO messages.acceptances (conversation_id, user_id)
SELECT id, user_a FROM messages.conversations
UNION ALL
SELECT id, user_b FROM messages.conversations;

-- +goose Down
DROP TABLE messages.acceptances;
