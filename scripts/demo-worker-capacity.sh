#!/usr/bin/env bash
# ENG-ASYNC demo: the capacity of the workers comes from the configuration.
#
# Seeds N queued runs of a workflow that calls no third party (a trigger and
# one core.condition), with their run-workflow jobs, while a lock on run_steps
# holds every run at its first step. The runs the workers hold at that moment
# are the capacity: WORKER_CONCURRENCY jobs for each worker container. Then the
# lock is released, and the script waits until the N runs succeeded and shows
# which container executed each of them, and how many times.
#
# Usage, from the root of the repository, with the stack up and as many
# workers as wanted (WORKER_CONCURRENCY is set in .env, or in the shell
# that runs docker compose):
#
#   docker compose up -d --build --wait --scale worker=3
#   scripts/demo-worker-capacity.sh [N]
#
# N defaults to 24. POSTGRES_USER and POSTGRES_DB default as in .env.example.
set -euo pipefail

n=${1:-24}
hold=25         # seconds the lock on run_steps is held
look_after=10   # seconds after the seeding at which the running runs are counted
wait_seconds=60

sql() {
	docker compose exec -T db psql -U "${POSTGRES_USER:-area}" -d "${POSTGRES_DB:-area}" -Atc "$1"
}

workers=$(docker compose ps --status running -q worker | wc -l)
[ "$workers" -ge 1 ] || { echo "no worker is running: docker compose up -d --wait --scale worker=3" >&2; exit 1; }
echo "== $workers worker container(s); each one says how many jobs it runs at once:"
docker compose logs --no-color worker | grep 'worker started' | sed 's/^\([^ ]*\) *| [^ ]* [^ ]* /\1 /' | tail -n "$workers"

echo "== locking run_steps for ${hold}s, then seeding $n runs"
# Every run records its trigger step first: a run holds a job while that insert waits.
sql "BEGIN; LOCK TABLE run_steps IN SHARE ROW EXCLUSIVE MODE; SELECT pg_sleep($hold); COMMIT;" >/dev/null &
lock=$!
until sql "SELECT count(*) FROM pg_locks l JOIN pg_class c ON c.oid = l.relation
	WHERE c.relname = 'run_steps' AND l.mode = 'ShareRowExclusiveLock'" | grep -q '^[1-9]'; do sleep 0.5; done

tag=capacity-$(date +%s)
sql "
WITH u AS (
  INSERT INTO users (username, email, password_hash) VALUES ('$tag', '$tag@example.test', 'x') RETURNING id
), w AS (
  INSERT INTO workflows (user_id, name, enabled, definition)
  SELECT id, '$tag', false, '{\"trigger\":{\"id\":\"trigger\",\"type\":\"demo.trigger\"},\"condition\":{\"id\":\"node_1\",\"type\":\"core.condition\",\"params\":{\"left\":\"a\",\"operator\":\"equals\",\"right\":\"a\"}}}'::jsonb
  FROM u RETURNING id, user_id
), r AS (
  INSERT INTO runs (workflow_id, user_id, trigger_data)
  SELECT w.id, w.user_id, '{}'::jsonb FROM w, generate_series(1, $n) RETURNING id
)
INSERT INTO river_job (kind, args, max_attempts, queue)
SELECT 'run-workflow', jsonb_build_object('run_id', id), 25, 'default' FROM r" >/dev/null
ids=$(sql "SELECT r.id FROM runs r JOIN workflows w ON w.id = r.workflow_id WHERE w.name = '$tag'")

sleep "$look_after"
echo "== ${look_after}s after the seeding, the lock still held"
echo "runs running: $(sql "SELECT count(*) FROM runs r JOIN workflows w ON w.id = r.workflow_id WHERE w.name = '$tag' AND r.status = 'running'")"
echo "runs queued:  $(sql "SELECT count(*) FROM runs r JOIN workflows w ON w.id = r.workflow_id WHERE w.name = '$tag' AND r.status = 'queued'")"

wait "$lock"
echo "== lock released: waiting up to ${wait_seconds}s for $n runs to succeed"
for _ in $(seq 1 "$wait_seconds"); do
	[ "$(sql "SELECT count(*) FROM runs r JOIN workflows w ON w.id = r.workflow_id WHERE w.name = '$tag' AND r.status = 'succeeded'")" = "$n" ] && break
	sleep 1
done
echo "runs by status:"
sql "SELECT r.status, count(*) FROM runs r JOIN workflows w ON w.id = r.workflow_id WHERE w.name = '$tag' GROUP BY r.status"

echo "== 'run started' lines of these runs, by container"
started=$(docker compose logs --no-color worker | grep 'run started' | grep -F -f <(printf '%s\n' "$ids") || true)
printf '%s\n' "$started" | awk '{print $1}' | sort | uniq -c
echo "runs started: $(printf '%s\n' "$started" | grep -c .) lines for $(printf '%s\n' "$started" | grep -o 'run_id=[0-9a-f-]*' | sort -u | wc -l) different runs (want $n and $n)"

done_runs=$(sql "SELECT count(*) FROM runs r JOIN workflows w ON w.id = r.workflow_id WHERE w.name = '$tag' AND r.status = 'succeeded'")
if [ "$done_runs" != "$n" ]; then
	echo "only $done_runs of $n runs succeeded within ${wait_seconds}s" >&2
	exit 1
fi
echo "all $n runs succeeded"
