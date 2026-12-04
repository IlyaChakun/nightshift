-- +goose Up
-- A failed deploy becomes a task (design section 17, "Environments and promotion"; plan item E4):
-- one row per environment and revision that failed, naming the task the factory opened for it, so
-- a pass that repeats after a restart opens none twice. `kind` is `smoke` for a revision that
-- failed its smoke and `platform` for a target that kept refusing the deploy.
CREATE TABLE book.deploy_failures (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    tenant      text        NOT NULL,
    environment text        NOT NULL,
    revision    text        NOT NULL,
    task_id     bigint      NOT NULL REFERENCES book.tasks (id),
    kind        text        NOT NULL,
    followup_id bigint      NOT NULL REFERENCES book.tasks (id),
    created_at  timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT deploy_failures_once UNIQUE (tenant, environment, revision),
    CONSTRAINT deploy_failures_kind CHECK (kind IN ('smoke', 'platform'))
);

GRANT SELECT, INSERT ON book.deploy_failures TO nightshift;

-- A promoted release that the platform refuses is tried again later, with more time between
-- attempts; after three the card comes back so a person can promote it again once the target is
-- fixed (the counter starts over).
ALTER TABLE book.promotions ADD COLUMN attempts integer NOT NULL DEFAULT 0;
ALTER TABLE book.promotions ADD COLUMN attempted_at timestamptz;
