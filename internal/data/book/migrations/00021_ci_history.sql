-- +goose Up
-- CI health (design section 27, ADR 0032): one row per job attempt of a tenant repository's
-- workflow runs, read from the code host by a periodic job. A job a rerun did not run again is
-- stored once, under the attempt that ran it. Names are the tenant's text: data, never
-- instructions, and bounded by the reader. Rows older than 90 days are deleted by that job.
CREATE TABLE book.ci_jobs (
    tenant         text        NOT NULL,
    repo           text        NOT NULL,
    run_id         bigint      NOT NULL,
    run_attempt    integer     NOT NULL,
    job_id         bigint      NOT NULL,
    workflow       text        NOT NULL,
    job            text        NOT NULL,
    event          text        NOT NULL,
    on_default     boolean     NOT NULL,
    head_sha       text        NOT NULL,
    conclusion     text        NOT NULL,
    started_at     timestamptz NOT NULL,
    completed_at   timestamptz NOT NULL,
    run_created_at timestamptz NOT NULL,
    PRIMARY KEY (tenant, repo, job_id),
    UNIQUE (tenant, repo, run_id, job, started_at)
);
CREATE INDEX ci_jobs_series ON book.ci_jobs (tenant, repo, workflow, job, completed_at);
CREATE INDEX ci_jobs_age ON book.ci_jobs (run_created_at);

-- The runs already read, at the attempt read: the reader's cursor, so a restart or a second
-- reader reads nothing twice, and a rerun (a higher attempt) is read again.
CREATE TABLE book.ci_runs (
    tenant         text        NOT NULL,
    repo           text        NOT NULL,
    run_id         bigint      NOT NULL,
    run_attempt    integer     NOT NULL,
    run_created_at timestamptz NOT NULL,
    read_at        timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant, repo, run_id)
);
CREATE INDEX ci_runs_age ON book.ci_runs (run_created_at);

-- Whether the last read of a repository worked, so a repository the factory cannot read shows
-- as unknown and never as one without runs.
CREATE TABLE book.ci_sources (
    tenant        text        NOT NULL,
    repo          text        NOT NULL,
    last_ok_at    timestamptz,
    last_error    text        NOT NULL DEFAULT '',
    last_error_at timestamptz,
    PRIMARY KEY (tenant, repo)
);

GRANT SELECT, INSERT, DELETE ON book.ci_jobs TO nightshift;
GRANT SELECT, INSERT, UPDATE, DELETE ON book.ci_runs TO nightshift;
GRANT SELECT, INSERT, UPDATE ON book.ci_sources TO nightshift;
