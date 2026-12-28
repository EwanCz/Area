-- The purge of old events (ADR 0003) deletes by reception time: without this
-- index each batch would read the whole table.
CREATE INDEX events_received_at_idx ON events (received_at);
