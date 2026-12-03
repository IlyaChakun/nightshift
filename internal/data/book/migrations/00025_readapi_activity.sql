-- +goose Up
-- The activity screen pages a tenant's events newest first by id (keyset), so it needs this
-- index; a plain build, the table holds one instance's history.
CREATE INDEX events_tenant_id ON book.events (tenant, id);
