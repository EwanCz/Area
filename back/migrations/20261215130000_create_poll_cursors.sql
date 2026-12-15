-- Where the poll of each watched search stands (ADR 0011): one row per key a
-- polling trigger gave when its workflow was enabled, in the words of
-- workflow_watches (service, subscription). The poll reads what arrived after
-- `since` and moves it only in the transaction that stores what it found, so
-- an event is never lost between two polls. A row exists while a workflow
-- watches its key, and goes with the last one.
CREATE TABLE poll_cursors (
    service      text        NOT NULL,
    subscription text        NOT NULL,
    since        timestamptz NOT NULL,
    PRIMARY KEY (service, subscription)
);

-- "The workflows that watch this key", read by each poll and when a workflow
-- stops watching one: workflow_watches is otherwise looked up by workflow or by
-- resource.
CREATE INDEX workflow_watches_subscription_idx ON workflow_watches (service, subscription);
