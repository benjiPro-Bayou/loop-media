#!/bin/sh
# Runs once, when the data volume is first initialised. Two roles:
#   loop_migrator owns the database and every schema (runs migrations).
#   loop_app      is what core-api uses: data access only, no DDL.
set -eu
psql -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB" \
  -v mig="$(cat /run/secrets/migrator-password)" \
  -v app="$(cat /run/secrets/app-password)" <<'SQL'
CREATE ROLE loop_migrator LOGIN PASSWORD :'mig';
CREATE ROLE loop_app LOGIN PASSWORD :'app';
ALTER DATABASE loop OWNER TO loop_migrator;
REVOKE ALL ON DATABASE loop FROM PUBLIC;
GRANT CONNECT ON DATABASE loop TO loop_app;
REVOKE CREATE ON SCHEMA public FROM PUBLIC;
ALTER DEFAULT PRIVILEGES FOR ROLE loop_migrator GRANT USAGE ON SCHEMAS TO loop_app;
ALTER DEFAULT PRIVILEGES FOR ROLE loop_migrator GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO loop_app;
ALTER DEFAULT PRIVILEGES FOR ROLE loop_migrator GRANT USAGE, SELECT ON SEQUENCES TO loop_app;
SQL
