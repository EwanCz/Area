#!/usr/bin/env bash
# ENG-ASYNC demo: no work is lost while the worker is stopped.
#
# Stops the worker, sends N signed GitHub "pull request opened" deliveries,
# shows their N process-event jobs waiting in river_job and no run, restarts
# the database to show the queue survives it, starts the worker again, and
# waits until the N runs succeeded.
#
# Usage, from the root of the repository, with the stack up
# (docker compose up -d --build --wait):
#
#   GITHUB_WEBHOOK_SECRET=… DEMO_INSTALLATION_ID=… DEMO_REPOSITORY_ID=… \
#     DEMO_REPOSITORY=owner/name scripts/demo-worker-stop.sh [N]
#
# GITHUB_WEBHOOK_SECRET is the one in .env, which the api uses. The other
# three name an installation and a repository an enabled workflow watches:
# docs/catalog/eng-async.md, "Stopping the worker", says how to set it up.
# N defaults to 3. API_PORT, POSTGRES_USER and POSTGRES_DB default as in
# .env.example.
set -euo pipefail

n=${1:-3}
: "${GITHUB_WEBHOOK_SECRET:?set GITHUB_WEBHOOK_SECRET to the secret the api uses}"
: "${DEMO_INSTALLATION_ID:?set DEMO_INSTALLATION_ID to the installation of the GitHub App}"
: "${DEMO_REPOSITORY_ID:?set DEMO_REPOSITORY_ID to the id of the repository the workflow watches}"
: "${DEMO_REPOSITORY:?set DEMO_REPOSITORY to that repository, as owner/name}"
api="http://localhost:${API_PORT:-8080}/api/webhooks/github"
wait_seconds=60

sql() {
	docker compose exec -T db psql -U "${POSTGRES_USER:-area}" -d "${POSTGRES_DB:-area}" -Atc "$1"
}

# Each delivery opens a pull request of its own: its id is unique to this run
# of the script, so the events are new ones, never duplicates of a past run.
base=$(date +%s)000
ids=()
for i in $(seq 1 "$n"); do ids+=("'$((base + i))'"); done
in_list=$(IFS=,; echo "${ids[*]}")
jobs_waiting="SELECT count(*) FROM river_job j JOIN events e ON e.id = (j.args->>'event_id')::uuid
	WHERE j.kind = 'process-event' AND j.state = 'available' AND e.provider_id IN ($in_list)"
runs_of="SELECT count(*) FROM runs r JOIN events e ON e.id = r.event_id WHERE e.provider_id IN ($in_list)"

echo "== docker compose stop worker"
docker compose stop worker

echo "== sending $n signed deliveries"
for i in $(seq 1 "$n"); do
	id=$((base + i))
	body=$(printf '{"action":"opened","number":%d,"installation":{"id":%d},"repository":{"id":%d,"full_name":"%s"},"pull_request":{"id":%d,"title":"ENG-ASYNC demo %d","html_url":"https://github.com/%s/pull/%d","draft":false,"user":{"login":"demo"},"base":{"ref":"main"}}}' \
		"$i" "$DEMO_INSTALLATION_ID" "$DEMO_REPOSITORY_ID" "$DEMO_REPOSITORY" "$id" "$i" "$DEMO_REPOSITORY" "$i")
	signature=$(printf '%s' "$body" | openssl dgst -sha256 -hmac "$GITHUB_WEBHOOK_SECRET" -r | cut -d' ' -f1)
	status=$(curl -sS -o /dev/null -w '%{http_code}' -X POST "$api" \
		-H 'Content-Type: application/json' -H 'X-GitHub-Event: pull_request' \
		-H "X-GitHub-Delivery: demo-$id" -H "X-Hub-Signature-256: sha256=$signature" \
		--data-binary "$body")
	echo "delivery $i (pull_request.id $id): $status"
	[ "$status" = 200 ] || { echo "the api refused delivery $i" >&2; exit 1; }
done

echo "== while the worker is stopped"
echo "process-event jobs available: $(sql "$jobs_waiting") (want $n)"
echo "runs: $(sql "$runs_of") (want 0)"

echo "== docker compose restart db: the queue is in its volume"
docker compose restart db >/dev/null
until sql 'SELECT 1' >/dev/null 2>&1; do sleep 1; done
echo "process-event jobs available after the restart: $(sql "$jobs_waiting") (want $n)"

echo "== docker compose start worker"
docker compose start worker
for _ in $(seq 1 "$wait_seconds"); do
	[ "$(sql "$runs_of AND r.status = 'succeeded'")" = "$n" ] && break
	sleep 1
done
echo "process-event jobs still available: $(sql "$jobs_waiting") (want 0)"
echo "runs by status:"
sql "SELECT r.status, count(*) FROM runs r JOIN events e ON e.id = r.event_id
	WHERE e.provider_id IN ($in_list) GROUP BY r.status"
done_runs=$(sql "$runs_of AND r.status = 'succeeded'")
if [ "$done_runs" != "$n" ]; then
	echo "only $done_runs of $n runs succeeded within ${wait_seconds}s" >&2
	exit 1
fi
echo "all $n runs succeeded"
