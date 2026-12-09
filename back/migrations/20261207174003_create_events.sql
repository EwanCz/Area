-- The events received from the services, one row per occurrence: the unique
-- constraint is what recognises a delivery that arrives twice.
CREATE TABLE events (
    id           uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    service      text        NOT NULL,
    subscription text        NOT NULL,
    provider_id  text        NOT NULL,
    type         text        NOT NULL,
    data         jsonb       NOT NULL,
    received_at  timestamptz NOT NULL DEFAULT now(),
    UNIQUE (service, subscription, provider_id)
);
