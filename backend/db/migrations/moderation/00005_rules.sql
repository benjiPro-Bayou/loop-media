-- +goose Up
-- Automated rules and filters (ADR 0024): keyword lists and blocked link
-- domains screen captions, comments and direct messages before they are
-- saved. A matching rule either refuses the text (block) or lets it through
-- and files a report for moderators (review).
CREATE TABLE moderation.keyword_lists (
    id          uuid PRIMARY KEY,
    code        text        NOT NULL UNIQUE CHECK (code ~ '^KW-[A-Z0-9-]{1,24}$'),
    name        text        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 80),
    terms       text[]      NOT NULL DEFAULT '{}' CHECK (cardinality(terms) <= 5000),
    updated_by  uuid        NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);

CREATE SEQUENCE moderation.rule_number;

CREATE TABLE moderation.rules (
    id          uuid PRIMARY KEY,
    code        text        NOT NULL UNIQUE DEFAULT 'RL-' || lpad(nextval('moderation.rule_number')::text, 4, '0'),
    name        text        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 80),
    enabled     boolean     NOT NULL DEFAULT true,
    kind        text        NOT NULL CHECK (kind IN ('keyword', 'link')),
    list_id     uuid        REFERENCES moderation.keyword_lists (id),
    surfaces    text[]      NOT NULL CHECK (cardinality(surfaces) BETWEEN 1 AND 3 AND surfaces <@ ARRAY['caption', 'comment', 'message']),
    action      text        NOT NULL CHECK (action IN ('review', 'block')),
    updated_by  uuid        NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    CHECK ((kind = 'keyword') = (list_id IS NOT NULL))
);

CREATE TABLE moderation.blocked_domains (
    id          uuid PRIMARY KEY,
    domain      text        NOT NULL UNIQUE CHECK (domain ~ '^[a-z0-9]([a-z0-9-]{0,62}\.)+[a-z]{2,63}$' AND char_length(domain) <= 253),
    reason      text        NOT NULL CHECK (char_length(reason) BETWEEN 1 AND 80),
    added_by    uuid        NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX blocked_domains_created_idx ON moderation.blocked_domains (created_at DESC, id DESC);

-- One row per time a rule matched. report_id links a review hit to the
-- report it filed, so the false-positive rate can be worked out.
CREATE TABLE moderation.rule_hits (
    id          uuid PRIMARY KEY,
    rule_id     uuid        NOT NULL REFERENCES moderation.rules (id) ON DELETE CASCADE,
    surface     text        NOT NULL,
    author_id   uuid        NOT NULL,
    target_type text,
    target_id   uuid,
    report_id   uuid,
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX rule_hits_rule_idx ON moderation.rule_hits (rule_id, created_at DESC);

-- +goose Down
DROP TABLE moderation.rule_hits;
DROP TABLE moderation.blocked_domains;
DROP TABLE moderation.rules;
DROP SEQUENCE moderation.rule_number;
DROP TABLE moderation.keyword_lists;
