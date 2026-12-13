-- A workflow and two runs for the user named by the psql variable `username`,
-- written in the database because no screen builds a workflow and no worker
-- executes a run yet. The run that failed stopped at its second reaction; the
-- other is still queued. The ids are fixed, so the README can name them; run
-- the file once per database.
--
--   docker compose exec -T db psql -U area -d area -v username=tristan < docs/demo/runs.sql

INSERT INTO workflows (id, user_id, name, enabled, definition, created_at, updated_at)
SELECT '11111111-1111-1111-1111-111111111111', id, 'Demo', true,
       '{"trigger":{"id":"trigger","type":"github.pull_request_opened"},
         "reactions":[{"id":"node_1","type":"discord.send_message","params":{"text":"hello"}},
                      {"id":"node_2","type":"gmail.send_email","params":{"to":"eve@example.com"}}]}',
       now(), now()
FROM users WHERE username = :'username';

INSERT INTO runs (id, workflow_id, user_id, trigger_data, status, error, created_at, started_at, finished_at)
SELECT '22222222-2222-2222-2222-222222222222', '11111111-1111-1111-1111-111111111111', id,
       '{"number":7}', 'failed', 'step "node_2": token expired',
       now() - interval '2 minutes', now() - interval '2 minutes', now() - interval '119 seconds'
FROM users WHERE username = :'username';

INSERT INTO run_steps (run_id, step_id, position, type, status, params, keys, error) VALUES
  ('22222222-2222-2222-2222-222222222222', 'trigger', 0, 'github.pull_request_opened', 'succeeded', NULL, '{"number":7}', NULL),
  ('22222222-2222-2222-2222-222222222222', 'node_1', 1, 'discord.send_message', 'succeeded', '{"text":"hello"}', '{"message_id":"42"}', NULL),
  ('22222222-2222-2222-2222-222222222222', 'node_2', 2, 'gmail.send_email', 'failed', '{"to":"eve@example.com"}', NULL, 'token expired');

INSERT INTO runs (id, workflow_id, user_id, trigger_data, created_at)
SELECT '33333333-3333-3333-3333-333333333333', '11111111-1111-1111-1111-111111111111', id, '{}', now()
FROM users WHERE username = :'username';
