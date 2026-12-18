-- +goose Up
-- Sounds (ADR 0041): every published video with an audio track gives its
-- creator an "original sound", the audio the media worker extracted.
-- A sound is listed only while its source video is published.
CREATE TABLE content.sounds (
    id              uuid PRIMARY KEY,
    owner_id        uuid        NOT NULL,           -- users.users.id
    source_video_id uuid        NOT NULL UNIQUE REFERENCES content.videos (id),
    title           text        NOT NULL CHECK (char_length(title) BETWEEN 1 AND 120),
    duration_ms     integer     NOT NULL CHECK (duration_ms >= 0),
    audio_key       text        NOT NULL,           -- media bucket key of audio.m4a
    created_at      timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX sounds_title_idx ON content.sounds (lower(title) text_pattern_ops);

-- The sound a video uses: its own original sound, or one picked in the
-- camera (the media worker swaps the audio, ADR 0042).
ALTER TABLE content.videos ADD COLUMN sound_id uuid REFERENCES content.sounds (id);
CREATE INDEX videos_sound_idx ON content.videos (sound_id, published_at DESC, id DESC) WHERE state = 'published';

-- Playlists (ADR 0041): a creator groups their own published videos.
CREATE TABLE content.playlists (
    id         uuid PRIMARY KEY,
    owner_id   uuid        NOT NULL,
    name       text        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 40),
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX playlists_owner_idx ON content.playlists (owner_id, created_at DESC, id DESC);

CREATE TABLE content.playlist_videos (
    playlist_id uuid        NOT NULL REFERENCES content.playlists (id) ON DELETE CASCADE,
    video_id    uuid        NOT NULL REFERENCES content.videos (id),
    added_at    timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (playlist_id, video_id)
);
CREATE INDEX playlist_videos_order_idx ON content.playlist_videos (playlist_id, added_at DESC, video_id DESC);

-- +goose Down
DROP TABLE content.playlist_videos;
DROP TABLE content.playlists;
DROP INDEX content.videos_sound_idx;
ALTER TABLE content.videos DROP COLUMN sound_id;
DROP TABLE content.sounds;
