-- +goose Up
CREATE TYPE integrations.connector_kind AS ENUM ('bank', 'mobile_money', 'sms', 'kyc');
CREATE TYPE integrations.version_state AS ENUM ('draft', 'submitted', 'approved', 'active', 'retired');

CREATE TABLE integrations.connectors (
    id              uuid PRIMARY KEY,
    name            text        NOT NULL UNIQUE,
    kind            integrations.connector_kind NOT NULL,
    active_version  integer,
    created_by      uuid        NOT NULL,
    created_at      timestamptz NOT NULL DEFAULT now()
);

-- Secrets are stored only as Vault references (vault:<path>#<key>).
CREATE TABLE integrations.connector_versions (
    id            uuid PRIMARY KEY,
    connector_id  uuid        NOT NULL REFERENCES integrations.connectors (id),
    number        integer     NOT NULL,
    state         integrations.version_state NOT NULL,
    base_url      text        NOT NULL CHECK (base_url LIKE 'https://%'),
    settings      jsonb       NOT NULL,
    secret_refs   jsonb       NOT NULL,
    created_by    uuid        NOT NULL,
    created_at    timestamptz NOT NULL DEFAULT now(),
    UNIQUE (connector_id, number)
);

-- +goose Down
DROP TABLE integrations.connector_versions;
DROP TABLE integrations.connectors;
DROP TYPE integrations.version_state;
DROP TYPE integrations.connector_kind;
