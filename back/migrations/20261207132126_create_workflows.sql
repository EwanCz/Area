-- The workflows of the users, one row each. user_id gets its foreign key from
-- the migration that creates the users table.
CREATE TABLE workflows (
    id         uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    uuid        NOT NULL,
    name       text        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 100),
    enabled    boolean     NOT NULL DEFAULT false,
    definition jsonb       NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX workflows_user_id_idx ON workflows (user_id);
