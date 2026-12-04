-- +goose Up
-- What runs where (plan item E5): the read API sees deployments and waiting promotions through
-- views without the platform output (`detail`) and without the person who decided (`decision` is
-- only `auto` or `person` here). Still SELECT only.
CREATE VIEW book.environment_deployments AS
SELECT id, tenant, environment, task_id, revision, previous,
       CASE WHEN decision = 'auto' THEN 'auto' ELSE 'person' END AS promoted_by,
       result, finished_at
FROM book.deployments;

CREATE VIEW book.environment_waiting AS
SELECT id, tenant, environment, task_id, revision, state, created_at
FROM book.promotions
WHERE state IN ('waiting', 'held', 'promote');

GRANT SELECT ON book.environment_deployments, book.environment_waiting TO readapi_ro;
