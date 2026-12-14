-- Ends the queued run of docs/demo/runs.sql as a worker would: every node of
-- the workflow succeeded, each with its step.
--
--   docker compose exec -T db psql -U area -d area < docs/demo/end-run.sql

UPDATE runs SET status = 'succeeded', started_at = now(), finished_at = now() + interval '1 second'
WHERE id = '33333333-3333-3333-3333-333333333333';

INSERT INTO run_steps (run_id, step_id, position, type, status, params, keys) VALUES
  ('33333333-3333-3333-3333-333333333333', 'trigger', 0, 'github.pull_request_opened', 'succeeded', NULL, '{"number":8}'),
  ('33333333-3333-3333-3333-333333333333', 'node_1', 1, 'discord.send_message', 'succeeded', '{"text":"hello"}', '{"message_id":"43"}'),
  ('33333333-3333-3333-3333-333333333333', 'node_2', 2, 'gmail.send_email', 'succeeded', '{"to":"eve@example.com"}', '{}');
