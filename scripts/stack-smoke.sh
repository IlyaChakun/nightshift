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
compose() {
  NIGHTSHIFT_PREVIEW_SUBNET=$preview_subnet docker compose -p "$project" --profile ci \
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
[[ -f $repo/deploy/secrets/restic_repository ]] || { echo "stack-smoke: run once: sudo deploy/init-secrets.sh" >&2; exit 2; }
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

echo "stack-smoke: $total checks, $failed failed"
((failed == 0))
