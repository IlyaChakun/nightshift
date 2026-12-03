-- +goose Up
-- The read API of the web UI (ADR 0035) connects as its own role with SELECT only on what its
-- screens read, so a bug there cannot change the book. deploy/init-secrets.sh gives the role its
-- login password; here it is created without one.
-- +goose StatementBegin
DO $$
BEGIN
    IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'readapi_ro') THEN
        CREATE ROLE readapi_ro NOLOGIN;
    END IF;
END
$$;
-- +goose StatementEnd

GRANT USAGE ON SCHEMA book TO readapi_ro;
GRANT SELECT ON book.tasks, book.events, book.jobs TO readapi_ro;
