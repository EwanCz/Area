-- The connections users started and whose provider has not sent them back yet:
-- at most one per user and service. Finishing one deletes its row.
CREATE TABLE authorizations (
    user_id    uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    service    text        NOT NULL,
    state_hash bytea       NOT NULL, -- the SHA-256 of the state sent to the provider
    verifier   text        NOT NULL, -- the PKCE secret, useless without the code of the provider
    expires_at timestamptz NOT NULL,
    PRIMARY KEY (user_id, service)
);
