-- The confirmation an account waits for (#85): at most one row per account, so
-- only the last link sent works. The sign-up and each request for a new link
-- write requested_at, which spaces the requests out; the worker that sends the
-- email writes the hash of the token it put in the link and when it expires.
-- The token itself is never stored. Confirming deletes the row, so a link
-- works once.
CREATE TABLE account_confirmations (
    user_id      uuid        PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    requested_at timestamptz NOT NULL,
    token_hash   bytea       UNIQUE,
    expires_at   timestamptz,
    CHECK ((token_hash IS NULL) = (expires_at IS NULL))
);
