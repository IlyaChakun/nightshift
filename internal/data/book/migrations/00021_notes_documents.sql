-- +goose Up
-- Agent notes become searchable documents (design section 13, plan item K7): each stays
-- `proposed`, so the doors show it as unverified and no prompt takes it. A note of the Verifier
-- may describe hidden scenarios, so only Lead and the Verifier may read it. Earlier notes are
-- copied once.
INSERT INTO book.documents (tenant, kind, source_url, title, body, quoted_at, visibility, status, provenance)
SELECT n.tenant, 'note', 'note:' || n.id,
       n.kind || ' note of ' || n.role || ': ' || left(n.body, 80),
       n.body || E'\nSource: ' || n.source, n.created_at,
       CASE WHEN n.role = 'verifier' THEN 'lead_verifier' ELSE 'all' END, 'proposed',
       jsonb_build_object('task', n.task_id, 'job', n.job_id, 'role', n.role, 'note', n.id)
FROM book.notes n
WHERE NOT EXISTS (SELECT 1 FROM book.documents d WHERE d.tenant = n.tenant AND d.source_url = 'note:' || n.id);

-- book.decisions has no writer and no reader; its queries are gone. Migrations are expand-only
-- (TestMigrationsAreExpandOnly), so the table stays, and the service may no longer write it.
REVOKE INSERT ON book.decisions FROM nightshift;
