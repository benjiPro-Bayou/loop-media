-- +goose Up
-- LIVE streams (ADR 0020). A creator creates a stream and gets a one-time
-- stream key for their encoder; the media server (OvenMediaEngine) asks
-- core-api whether a key may publish (admission webhook). Only a hash of
-- the key is stored. Creator, viewer and author ids point into users
-- without cross-module keys.
CREATE TABLE live.streams (
    id            uuid PRIMARY KEY,
    creator_id    uuid        NOT NULL,
    title         text        NOT NULL CHECK (char_length(title) BETWEEN 1 AND 100),
    topic         text        NOT NULL DEFAULT '' CHECK (char_length(topic) <= 30),
    status        text        NOT NULL DEFAULT 'created' CHECK (status IN ('created', 'live', 'ended', 'stopped')),
    key_hash      bytea       NOT NULL UNIQUE CHECK (octet_length(key_hash) = 32),
    created_at    timestamptz NOT NULL DEFAULT now(),
    started_at    timestamptz,
    ended_at      timestamptz,
    -- Set when a moderator stops the stream.
    stopped_by    uuid,
    stop_reason   text        NOT NULL DEFAULT '' CHECK (char_length(stop_reason) <= 500),
    peak_viewers  integer     NOT NULL DEFAULT 0 CHECK (peak_viewers >= 0),
    CHECK ((status IN ('ended', 'stopped')) = (ended_at IS NOT NULL)),
    CHECK (status = 'created' OR status IN ('ended', 'stopped') OR started_at IS NOT NULL),
    CHECK ((status = 'stopped') = (stopped_by IS NOT NULL))
);
-- One open stream per creator.
CREATE UNIQUE INDEX streams_one_open_idx ON live.streams (creator_id) WHERE status IN ('created', 'live');
CREATE INDEX streams_live_idx ON live.streams (started_at DESC, id DESC) WHERE status = 'live';
CREATE INDEX streams_creator_idx ON live.streams (creator_id, created_at DESC, id DESC);
CREATE INDEX streams_stopped_idx ON live.streams (ended_at DESC, id DESC) WHERE status = 'stopped';

-- Who is watching: one row per viewer, refreshed by the player's heartbeat.
CREATE TABLE live.viewers (
    stream_id  uuid        NOT NULL REFERENCES live.streams (id),
    user_id    uuid        NOT NULL,
    seen_at    timestamptz NOT NULL,
    PRIMARY KEY (stream_id, user_id)
);
CREATE INDEX viewers_seen_idx ON live.viewers (stream_id, seen_at);

-- LIVE chat, read oldest first after a cursor.
CREATE TABLE live.chat_messages (
    id          uuid PRIMARY KEY,
    stream_id   uuid        NOT NULL REFERENCES live.streams (id),
    author_id   uuid        NOT NULL,
    body        text        NOT NULL CHECK (char_length(body) BETWEEN 1 AND 200),
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX chat_stream_idx ON live.chat_messages (stream_id, created_at, id);
CREATE INDEX chat_author_idx ON live.chat_messages (stream_id, author_id, created_at);

-- +goose Down
DROP TABLE live.chat_messages;
DROP TABLE live.viewers;
DROP TABLE live.streams;
