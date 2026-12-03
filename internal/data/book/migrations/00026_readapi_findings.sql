-- +goose Up
-- The rules screen counts how often each rule caught something; still SELECT only.
GRANT SELECT ON book.findings TO readapi_ro;
