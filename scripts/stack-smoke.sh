#!/usr/bin/env bash
# Takes one task through the real compose stack with the code host replaced by a twin and the
# worker on the `fake` harness (deploy/docker-compose.ci.yml, ADR 0033): the door CLI adds the
# task, the service, the worker container and the twin do the rest, and the task must reach
# `released` with its pull request merged in the twin's repository. No model runs, nothing
# leaves the machine. It never touches the development stack: its own project name and volumes.
#
#   scripts/stack-smoke.sh          run, then remove the project
#   scripts/stack-smoke.sh --keep   leave the project running for a look
#
# deploy/secrets/github_token must hold `twin-token`; the CI job writes it. The script stops when it
# can read the file and finds anything else, such as a real token.
set -uo pipefail

repo=$(cd "$(dirname "$0")/.." && pwd)
project=nightshift-ci
keep=0
[[ ${1:-} == --keep ]] && keep=1
preview_subnet=${NIGHTSHIFT_CI_PREVIEW_SUBNET:-10.231.251.0/24}
scenario=scenario.yaml # the file of deploy/ci/scenario the worker replays; a fault check switches it
compose() {
  NIGHTSHIFT_CI_SCENARIO=$scenario NIGHTSHIFT_PREVIEW_SUBNET=$preview_subnet docker compose -p "$project" --profile ci \
    -f "$repo/deploy/docker-compose.yml" -f "$repo/deploy/docker-compose.ci.yml" "$@"
}

total=0
failed=0
check() { # check <name> <command>...: ok when the command exits 0
  local name=$1 out
  shift
  total=$((total + 1))
  if out=$("$@" 2>&1); then
    echo "ok   $name"
  else
    failed=$((failed + 1))
    echo "FAIL $name"
    printf '     %s\n' "$out" | tail -n 25 | cut -c1-300
  fi
}

cleanup() {
  if ((failed)); then
    echo "--- the stack ---"
    docker ps -a --format 'table {{.Names}}\t{{.Status}}' 2>&1 | head -n 40
    compose logs --no-color --tail 25 2>&1 | grep -v "Pulling\|Waiting\|Download\|Extracting" | tail -n 150
  fi
  if ((keep)); then
    echo "stack-smoke: left running, remove with: docker compose -p $project --profile ci -f deploy/docker-compose.yml -f deploy/docker-compose.ci.yml down -v"
  else
    compose down -v --remove-orphans >/dev/null 2>&1
  fi
}

command -v docker >/dev/null || { echo "stack-smoke: docker is not installed" >&2; exit 2; }
docker info >/dev/null 2>&1 || { echo "stack-smoke: the Docker daemon does not answer" >&2; exit 2; }
[[ -f $repo/deploy/secrets/restic_repository && -f $repo/deploy/secrets/ui_token ]] || { echo "stack-smoke: run once: sudo deploy/init-secrets.sh" >&2; exit 2; }
# On Linux the secret is 0400 and owned by nightshift's uid, so the CI runner cannot read it (it
# wrote it with sudo). A file we can read must hold twin-token: never run against a real token.
if token=$(cat "$repo/deploy/secrets/github_token" 2>/dev/null); then
  [[ $token == twin-token ]] || {
    echo "stack-smoke: deploy/secrets/github_token must hold twin-token (it holds something else, maybe a real token): sudo sh -c 'printf twin-token > deploy/secrets/github_token'" >&2
    exit 2
  }
fi
trap cleanup EXIT
compose down -v --remove-orphans >/dev/null 2>&1

echo "stack-smoke: the stack"
check "postgres, the twin and the migration start" compose up -d --wait postgres twin
check "migrations apply" compose run --rm -T migrate
check "the service, the worker and the egress proxies start" compose up -d --build --wait nightshift worker
twin_has() { compose exec -T twin git -C /twin/example/app.git "$@"; }
check "the twin holds the seeded repository" twin_has rev-parse --verify main

echo "stack-smoke: one task"
door() { compose exec -T nightshift nightshift "$@"; }
task_id=
# check runs its command in a subshell, so the task number is read from a file it leaves.
added=$(mktemp)
add_task() {
  local out
  out=$(door task add example-ci "Add a CI smoke guide") || { echo "$out"; return 1; }
  echo "$out"
  sed -n 's/^queued task #\([0-9][0-9]*\) .*/\1/p' <<<"$out" >"$added"
  [[ -s $added ]]
}
check "the door CLI adds a task" add_task
task_id=$(cat "$added")
rm -f "$added"

# wait_state <state> <seconds>: the task's timeline says it moved to the state.
wait_state() {
  local state=$1 limit=$2 i out
  for ((i = 0; i < limit; i += 3)); do
    out=$(door status --task "$task_id" 2>&1) || true
    [[ $out == *"-> $state "* ]] && return 0
    [[ $out == *"-> escalated "* ]] && { echo "$out" | tail -n 12; return 1; }
    sleep 3
  done
  echo "$out" | tail -n 12
  return 1
}
check "the task reaches released" wait_state released 420
merged=$(twin_has log --format=%s main 2>/dev/null | head -n 1)
check "the pull request is merged in the twin's repository" test "$merged" = "Add a CI smoke guide (#1)"
# An orphan is adopted by the container's PID 1; without an init it stays a zombie (task 1071).
no_zombies() {
  compose exec -T worker sh -c '(sleep 0.2 &); sleep 2; ! grep -qs "^State:[[:space:]]*Z" /proc/[0-9]*/status'
}
check "the worker reaps orphaned processes" no_zombies
# The factory's own verify scripts read JSON with jq (task 1071's Builder could not run them).
has_jq() { compose exec -T worker sh -c 'command -v jq >/dev/null'; }
check "the worker image has jq" has_jq

# J6: the conductor reads a finished job at once. Every "job N done" line of the timeline is followed
# by the task's next entry within 3 s (the timeline has whole seconds, so a gap of 3 shown is under 4).
conductor_wakes() {
  local out prev_t prev_l t bad=0
  out=$(door status --task "$task_id" 2>&1) || { echo "$out"; return 1; }
  prev_t=
  while IFS= read -r line; do
    [[ $line =~ ^([0-9]{4}-[0-9]{2}-[0-9]{2}\ [0-9:]{8})\ \  ]] || continue
    t=$(date -u -d "${BASH_REMATCH[1]}" +%s)
    if [[ -n $prev_t ]] && ((t - prev_t > 3)); then
      echo "wake took $((t - prev_t)) s after: $prev_l"
      bad=1
    fi
    prev_t=
    [[ $line =~ job\ [0-9]+\ done ]] && { prev_t=$t; prev_l=$line; }
  done <<<"$out"
  ((bad == 0)) || { echo "$out"; return 1; }
  [[ $out =~ job\ [0-9]+\ done ]] || { echo "no finished job in the timeline"; echo "$out"; return 1; }
}
check "J6: each finished job is followed by the next event within 3 s" conductor_wakes

# K3: the outcome sweep wrote the task's outcome (once a minute), and a search by words of its
# result finds it.
outcome_found() {
  local i out
  for ((i = 0; i < 150; i += 5)); do
    out=$(door search example-ci --kind task_outcome "CI smoke guide" 2>&1) || true
    [[ $out == *"[task_outcome]"* && $out == *"task:$task_id"* ]] && return 0
    sleep 5
  done
  echo "$out"
  return 1
}
check "K3: a search by words of the result finds the task's outcome" outcome_found
outcome_count() {
  local n
  n=$(compose exec -T postgres psql -U postgres -d book -At -c "SELECT count(*) FROM book.documents WHERE kind = 'task_outcome' AND status = 'active' AND tenant = 'example-ci'") || return 1
  echo "active outcomes: $n"
  [[ $n == 1 ]]
}
check "K3: one active outcome per ended task" outcome_count


# Faults. Each runs its own scenario (the fake Builder takes 40 s, so there is time to break
# something) and its own task; the worker is recreated for it, so it replays the file from step 0.
added=$(mktemp)
use_scenario() { scenario=$1 compose up -d --wait worker; }
# fault_task <title>: adds the task and sets task_id (a check's subshell cannot, so a file carries it).
fault_task() {
  local out
  out=$(door task add example-ci "$1") || { echo "$out"; return 1; }
  sed -n 's/^queued task #\([0-9][0-9]*\) .*/\1/p' <<<"$out" >"$added"
  [[ -s $added ]]
}
# wait_text <regex> <seconds>: the task's timeline has a line that matches.
wait_text() {
  local re=$1 limit=$2 i out
  for ((i = 0; i < limit; i += 2)); do
    out=$(door status --task "$task_id" 2>&1) || true
    [[ $out =~ $re ]] && return 0
    sleep 2
  done
  echo "$out" | tail -n 12
  return 1
}

echo "stack-smoke: G5, the worker stops while a job runs"
scenario=g5.yaml
check "G5: the worker restarts on the fault scenario" use_scenario g5.yaml
check "G5: the fault task is added" fault_task "G5 stop the worker mid-job"
task_id=$(cat "$added")
check "G5: the Builder job runs" wait_text 'job [0-9]+ running, attempt' 120
stop_worker() {
  local t0=$SECONDS
  compose stop worker || return 1
  echo "stop took $((SECONDS - t0)) s"
}
check "G5: docker compose stop worker returns" stop_worker
worker_exit() {
  local code
  code=$(docker inspect -f '{{.State.ExitCode}}' "$(compose ps -aq worker)") || return 1
  echo "exit code $code"
  [[ $code == 0 ]]
}
check "G5: the worker exited 0, not 137" worker_exit
check "G5: the job ended as an error and its events hold the reason" wait_text 'worker\.job\.error \{"error": "[^"]+"\}[^"]*job [0-9]+ error' 30
# A worker that is stopped mid-job fails the job, and the task escalates for a person (job_failed);
# the check does not wait for `released`. The worker must come back and take the next task.
check "G5: the worker starts again" use_scenario g5.yaml

echo "stack-smoke: A04, the service is down for longer than a lease"
scenario=a04.yaml
check "A04: the worker restarts on the fault scenario" use_scenario a04.yaml
check "A04: the fault task is added" fault_task "A04 lose the lease mid-job"
task_id=$(cat "$added")
check "A04: the Builder job runs" wait_text 'job [0-9]+ running, attempt' 120
check "A04: the service is killed" compose kill nightshift
worker_lost_lease() {
  local i out
  for ((i = 0; i < 60; i += 3)); do
    out=$(compose logs --no-color worker 2>&1) || true
    [[ $out == *"lease ran out without a heartbeat"* || $out == *"lease lost"* ]] && return 0
    sleep 3
  done
  echo "$out" | tail -n 15
  return 1
}
check "A04: the worker logs the lost lease and stops the turn" worker_lost_lease
check "A04: the service starts again" compose up -d --wait nightshift
check "A04: the task is released" wait_state released 300
a04_attempts() {
  local n
  n=$(compose exec -T postgres psql -U postgres -d book -At -c "SELECT max(attempt) FROM book.jobs WHERE task_id = $task_id AND role = 'builder'") || return 1
  echo "builder attempts: $n"
  ((n >= 2))
}
check "A04: the requeued job ran as a second attempt" a04_attempts
a04_artifacts() {
  local job out
  job=$(compose exec -T postgres psql -U postgres -d book -At -c "SELECT id FROM book.jobs WHERE task_id = $task_id AND role = 'builder' ORDER BY id LIMIT 1") || return 1
  out=$(compose exec -T nightshift sh -c "ls -d /artifacts/$job/*/ && ls /artifacts/$job/*/") || return 1
  echo "attempt directories and files of job $job: $(echo $out)"
  [[ $(compose exec -T nightshift sh -c "ls -d /artifacts/$job/*/ | wc -l") == 1 && $out == *patch* ]]
}
check "A04: the second attempt kept its files in its own directory" a04_artifacts

# Refused book writes (A03a, A03b, A06a). A CHECK constraint on book.events, added through the
# schema owner, refuses one kind of event; the conductor's tick fails with that constraint's
# name in its log, which proves the write was tried. Dropping it lets the next tick recover.
sql() { compose exec -T postgres psql -U postgres -d book -At -c "$1"; }
refuse_events() { sql "ALTER TABLE book.events ADD CONSTRAINT $1 CHECK (kind <> '$2')"; }
allow_events() { sql "ALTER TABLE book.events DROP CONSTRAINT $1"; }
# wait_refused <constraint>: the service's log names the constraint (a conductor tick hit it).
wait_refused() {
  local i out
  for ((i = 0; i < 90; i += 3)); do
    out=$(compose logs --no-color nightshift 2>&1) || true
    [[ $out == *"$1"* ]] && return 0
    sleep 3
  done
  echo "$out" | tail -n 15
  return 1
}
# expect <sql> <want> <what>: the query returns exactly the wanted text.
expect() {
  local got
  got=$(sql "$1") || return 1
  echo "$3: got '$got', want '$2'"
  [[ $got == "$2" ]]
}

echo "stack-smoke: A03a, a refused Builder-return record"
scenario=a03a.yaml
check "A03a: the worker restarts on the fault scenario" use_scenario a03a.yaml
check "A03a: the write of builder.returned is refused" refuse_events fixture_no_return builder.returned
check "A03a: the fault task is added" fault_task "A03a refuse the return record"
task_id=$(cat "$added")
check "A03a: the conductor tries the write and fails" wait_refused fixture_no_return
check "A03a: the Builder job stays unconsumed and nothing is counted" expect "SELECT (SELECT count(*) FROM book.jobs WHERE task_id = $task_id AND role = 'builder' AND consumed_at IS NOT NULL) || '/' || (SELECT count(*) FROM book.events WHERE task_id = $task_id AND kind = 'builder.returned')" "0/0" "consumed jobs / returns"
check "A03a: the write is allowed again" allow_events fixture_no_return
check "A03a: the task is released after recovery" wait_state released 300
check "A03a: the return was counted once and Builder ran twice" expect "SELECT (SELECT count(*) FROM book.events WHERE task_id = $task_id AND kind = 'builder.returned') || '/' || (SELECT count(*) FROM book.jobs WHERE task_id = $task_id AND role = 'builder')" "1/2" "returns / builder jobs"

echo "stack-smoke: A03b and A06a, a refused review move"
scenario=a03b.yaml
check "A03b: the worker restarts on the fault scenario" use_scenario a03b.yaml
check "A03b: the write of review.raised is refused" refuse_events fixture_no_raise review.raised
check "A03b: the fault task is added" fault_task "A03b refuse the review move"
task_id=$(cat "$added")
check "A03b: the conductor tries the verdict and fails" wait_refused fixture_no_raise
finding="SELECT count(*) FROM book.findings f JOIN book.jobs j ON j.id = f.job_id WHERE f.task_id = $task_id AND j.role = 'verifier' AND f.rule_id = 'a06a.demo' AND f.path = 'docs/guides/a03b-fault-1.md' AND f.start_line = 1 AND f.end_line = 2 AND f.fingerprint = 'f:a06a-demo' AND f.severity = 'block'"
check "A03b: the failed move leaves the task in review with the verdict unconsumed and no risk recorded" expect "SELECT (SELECT state FROM book.tasks WHERE id = $task_id) || '/' || (SELECT count(*) FROM book.jobs WHERE task_id = $task_id AND role = 'verifier' AND consumed_at IS NOT NULL) || '/' || (SELECT count(*) FROM book.events WHERE task_id = $task_id AND kind = 'review.raised')" "review/0/0" "state / consumed verdicts / risk events"
check "A06a: the finding is one row with its fields right after job completion" expect "$finding" 1 "finding rows"
check "A03b: the write is allowed again" allow_events fixture_no_raise
# The raised risk is recorded by the retry, so the task ends in human review, not released (review is
# off for this tenant, but a verdict that raised the blast radius to high holds the task for a person).
check "A03b: after recovery the raised risk holds the task for a person" wait_state human_review 300
check "A03b: the risk was recorded once and the verdict consumed once" expect "SELECT (SELECT count(*) FROM book.events WHERE task_id = $task_id AND kind = 'review.raised') || '/' || (SELECT count(*) FROM book.jobs WHERE task_id = $task_id AND role = 'verifier' AND consumed_at IS NOT NULL)" "1/2" "risk events / consumed verifier jobs"
check "A06a: after dispatch the finding is still one row with the same fields" expect "$finding" 1 "finding rows"
check "A06a: the next Builder job carries the finding" expect "SELECT count(*) FROM book.jobs WHERE task_id = $task_id AND role = 'builder' AND payload::text LIKE '%a06a.demo%'" 1 "builder jobs with the finding"

rm -f "$added"
echo "stack-smoke: $total checks, $failed failed"
((failed == 0))
