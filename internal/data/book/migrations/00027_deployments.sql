-- +goose Up
-- Deployments per environment (design section 17, "Environments and promotion"; ADR 0037): a
-- revision of main on one of the tenant's environments, with the revision it replaced, the
-- decision that let it go and the result. The read-only UI shows what runs where from it, through
-- a masked view of its own (plan item E5): `detail` holds platform output and `decision` a person.
CREATE TABLE book.deployments (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    tenant      text        NOT NULL,
    environment text        NOT NULL,
    task_id     bigint      REFERENCES book.tasks (id),
    revision    text        NOT NULL,
    previous    text,
    decision    text        NOT NULL,
    result      text        NOT NULL,
    detail      text        NOT NULL DEFAULT '',
    started_at  timestamptz NOT NULL,
    finished_at timestamptz NOT NULL DEFAULT now(),
    -- A release repeated after a restart records its result once.
    CONSTRAINT deployments_once UNIQUE NULLS NOT DISTINCT (tenant, environment, revision, task_id),
    CONSTRAINT deployments_environment CHECK (environment ~ '^[a-z0-9][a-z0-9-]*$'),
    CONSTRAINT deployments_result CHECK (result IN ('released', 'rolled_back', 'rollback_impossible')),
    CONSTRAINT deployments_decision CHECK (decision = 'auto' OR decision ~ '^button:.+$'),
    CONSTRAINT deployments_revision_hex CHECK (revision ~ '^[0-9a-f]{40}$'),
    CONSTRAINT deployments_previous_hex CHECK (previous IS NULL OR previous ~ '^[0-9a-f]{40}$')
);
CREATE INDEX deployments_latest ON book.deployments (tenant, environment, id);

-- Rows are facts: the service adds them and never changes one.
GRANT SELECT, INSERT ON book.deployments TO nightshift;

-- The steps of a release to a named environment, kept as book.deploy_steps keeps those of a
-- preview and of the single release target, so one task's release can go to several
-- environments. A table of its own keeps deploy_steps and its key as they are (expand-only).
CREATE TABLE book.deploy_env_steps (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    tenant      text        NOT NULL,
    task_id     bigint      NOT NULL REFERENCES book.tasks (id),
    environment text        NOT NULL,
    step        text        NOT NULL,
    state       text        NOT NULL DEFAULT 'started',
    revision    text,
    previous    text,
    ok          boolean,
    detail      text        NOT NULL DEFAULT '',
    started_at  timestamptz NOT NULL DEFAULT now(),
    finished_at timestamptz,
    CONSTRAINT deploy_env_steps_once UNIQUE (task_id, environment, step),
    CONSTRAINT deploy_env_steps_environment CHECK (environment ~ '^[a-z0-9][a-z0-9-]*$'),
    CONSTRAINT deploy_env_steps_step CHECK (step IN ('release', 'release_smoke', 'rollback')),
    CONSTRAINT deploy_env_steps_state CHECK (state IN ('started', 'done')),
    CONSTRAINT deploy_env_steps_revision_hex CHECK (revision IS NULL OR revision ~ '^[0-9a-f]{40}$'),
    CONSTRAINT deploy_env_steps_previous_hex CHECK (previous IS NULL OR previous ~ '^[0-9a-f]{40}$')
);

-- A step that belonged to another revision is deleted and runs again.
GRANT SELECT, INSERT, UPDATE, DELETE ON book.deploy_env_steps TO nightshift;
