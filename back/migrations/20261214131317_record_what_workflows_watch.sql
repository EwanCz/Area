-- What each enabled workflow watches, in the words of the connector of its
-- trigger's service: for GitHub, the App installation and the repository id.
-- A row exists only while its workflow is enabled, and goes with it.
CREATE TABLE workflow_watches (
    workflow_id  uuid        PRIMARY KEY REFERENCES workflows (id) ON DELETE CASCADE,
    -- The service of the trigger, e.g. github.
    service      text        NOT NULL,
    -- Where the service reports from, as events.subscription holds it: kept to
    -- tell what was checked, never matched (an App reinstalled changes it).
    subscription text        NOT NULL,
    -- What the workflow watches, as events.resource holds it.
    resource     text        NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now()
);

-- "The enabled workflows an event starts", read by the process-event job.
CREATE INDEX workflow_watches_resource_idx ON workflow_watches (service, resource);

-- What inside its subscription an event concerns (for GitHub, the repository
-- id); '' for the events stored before this migration and for a service that
-- has no such level. Not part of the identity of an occurrence (ADR 0003).
ALTER TABLE events ADD COLUMN resource text NOT NULL DEFAULT '';
