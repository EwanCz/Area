-- The services each user connected, with the OAuth2 tokens the product acts for
-- the user with: one row per user and service. Disconnecting deletes the row.
CREATE TABLE connections (
    user_id       uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    service       text        NOT NULL,
    access_token  text        NOT NULL,
    refresh_token text,
    expires_at    timestamptz,
    scopes        text        NOT NULL DEFAULT '',
    broken_reason text,       -- a code clients translate; NULL while the connection works
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, service)
);
