-- When the worker executed each run.
ALTER TABLE runs
    -- When the worker took the run; null while it is queued.
    ADD COLUMN started_at  timestamptz,
    -- When the run ended; null until it succeeded or failed.
    ADD COLUMN finished_at timestamptz;

-- The steps each run executed, one row per node that ran (ADR 0003: a step is
-- unique on (run, node), so a job run twice can tell which steps are done).
-- A node that never ran has no row.
CREATE TABLE run_steps (
    run_id   uuid    NOT NULL REFERENCES runs (id) ON DELETE CASCADE,
    -- The id of the step in the definition of the workflow.
    step_id  text    NOT NULL,
    -- Its place in the order the run executed its steps, from 0, the trigger.
    position integer NOT NULL CHECK (position >= 0),
    type     text    NOT NULL,
    status   text    NOT NULL CHECK (status IN ('succeeded', 'failed')),
    -- The parameters the node received; null for the trigger.
    params   jsonb,
    -- The values the step published; null for a failed step.
    keys     jsonb,
    -- Why a failed step failed; null otherwise.
    error    text,
    PRIMARY KEY (run_id, step_id),
    UNIQUE (run_id, position)
);
