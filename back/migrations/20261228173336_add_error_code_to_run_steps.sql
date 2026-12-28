-- The code of the reason a step failed, which clients translate, next to the
-- English text in error; null when the node gave no code, and for a step that
-- succeeded.
ALTER TABLE run_steps ADD COLUMN error_code text;
