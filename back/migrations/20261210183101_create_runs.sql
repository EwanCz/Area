-- The runs of the workflows, one row each, from the moment a trigger fired to
-- the end of the run. A run keeps the data its trigger published, so the
-- history stays readable once the event is deleted.
CREATE TABLE runs (
    id           uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    workflow_id  uuid        NOT NULL REFERENCES workflows (id) ON DELETE CASCADE,
    user_id      uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    -- The event that started the run; null once the event is deleted.
    event_id     uuid        REFERENCES events (id) ON DELETE SET NULL,
    trigger_data jsonb       NOT NULL,
    status       text        NOT NULL DEFAULT 'queued'
                             CHECK (status IN ('queued', 'running', 'succeeded', 'failed')),
    -- Why a failed run failed; null otherwise.
    error        text,
    created_at   timestamptz NOT NULL DEFAULT now(),
    -- One event starts each workflow once, however many times it is processed.
    UNIQUE (event_id, workflow_id)
);

-- The history of a workflow, newest first.
CREATE INDEX runs_workflow_id_created_at_idx ON runs (workflow_id, created_at DESC, id DESC);
-- The runs of a user, which deleting the user deletes.
CREATE INDEX runs_user_id_idx ON runs (user_id);
