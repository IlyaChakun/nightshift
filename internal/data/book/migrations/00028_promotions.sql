-- +goose Up
-- Promotions that wait for a person (design section 17, "Environments and promotion"; plan item
-- E3b): a merged revision stopped before an environment, with the card that asks for Promote or
-- Hold. A click is bound to the row, so it promotes this revision to this environment only. A
-- newer revision of the same repository that stops before the same environment supersedes a
-- waiting or held one and carries its tasks along (`includes`).
CREATE TABLE book.promotions (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    tenant      text        NOT NULL,
    environment text        NOT NULL,
    task_id     bigint      NOT NULL REFERENCES book.tasks (id),
    revision    text        NOT NULL,
    -- The earlier tasks whose revisions this one carries to the environment.
    includes    bigint[]    NOT NULL DEFAULT '{}',
    -- The environments the revision is live on, in order, when it stopped: the card's evidence.
    released    text[]      NOT NULL DEFAULT '{}',
    state       text        NOT NULL DEFAULT 'waiting',
    decision    text,
    created_at  timestamptz NOT NULL DEFAULT now(),
    decided_at  timestamptz,
    CONSTRAINT promotions_once UNIQUE (task_id, environment, revision),
    CONSTRAINT promotions_environment CHECK (environment ~ '^[a-z0-9][a-z0-9-]*$'),
    CONSTRAINT promotions_revision_hex CHECK (revision ~ '^[0-9a-f]{40}$'),
    -- waiting: the card is out; promote: a person pressed Promote and the release has not finished;
    -- held: a person pressed Hold; superseded: a newer revision waits instead; done: the release ran.
    CONSTRAINT promotions_state CHECK (state IN ('waiting', 'promote', 'held', 'superseded', 'done')),
    CONSTRAINT promotions_decision CHECK (decision IS NULL OR decision ~ '^button:.+$')
);
CREATE INDEX promotions_open ON book.promotions (tenant, state) WHERE state IN ('waiting', 'promote', 'held');

GRANT SELECT, INSERT, UPDATE ON book.promotions TO nightshift;
