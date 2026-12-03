-- +goose Up
-- What the overview, health and memory screens of the read API read, still SELECT only.
-- book.outbox is read for the time of the last digest; the API shows the time, not the text.
GRANT SELECT ON book.documents, book.memory_pages, book.outbox, book.ci_jobs, book.ci_runs, book.ci_sources TO readapi_ro;
