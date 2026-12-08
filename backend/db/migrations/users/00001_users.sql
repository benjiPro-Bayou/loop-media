-- +goose Up
CREATE TABLE users.users (
    id            uuid PRIMARY KEY,           -- Keycloak subject
    handle        text        NOT NULL UNIQUE,
    display_name  text        NOT NULL,
    created_at    timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE users.users;
