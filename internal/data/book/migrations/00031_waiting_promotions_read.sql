-- +goose Up
-- A task whose merged revision waits for a person before an environment reads as waiting, not as
-- released, in every door (live round E7, 2026-12-04), and so does an earlier task the waiting
-- revision carries (`includes`). The service reads the same view as the read API. Still SELECT only.
CREATE OR REPLACE VIEW book.environment_waiting AS
SELECT id, tenant, environment, task_id, revision, state, created_at, includes
FROM book.promotions
WHERE state IN ('waiting', 'held', 'promote');

GRANT SELECT ON book.environment_waiting TO nightshift;
