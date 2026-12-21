#!/usr/bin/env bash
# Checks a commit of main on this machine and moves the stable instance to it
# (docs/runbook/stable.md, "Upgrade"). Nothing is tagged or upgraded unless every check passes.
#
#   deploy/upgrade.sh [--check-only] [commit]     default commit: origin/main
#   deploy/upgrade.sh --ui-only [commit]          a change only to the web UI: restart only `ui`
#
# It runs, in order: CI of the commit, the drill, then on the development stack both doctors,
# a tool install from an empty directory, a module download through modcache, a sandbox task
# that must reach `released`, the journeys (typical tasks judged end to end), the off-site copy,
# the restore test and the logs. Then it tags the commit, runs scripts/stable.sh up, reads the
# logs of the new release and moves CLI state from before per-tenant HOMEs out of the agent's
# reach (deploy/legacy-home.sh).
set -euo pipefail

repo=$(cd "$(dirname "$0")/.." && pwd)
state=${NIGHTSHIFT_STABLE_HOME:-$HOME/.nightshift/stable}
tenant=${NIGHTSHIFT_CHECK_TENANT:-example-solo}
dev_project=${NIGHTSHIFT_CHECK_PROJECT:-deploy}
check_prefix=nscheck # the previews of the development stack are the compose projects "nscheck-..."
task_timeout=${NIGHTSHIFT_CHECK_TASK_SECONDS:-600}
idle_timeout=${NIGHTSHIFT_CHECK_IDLE_SECONDS:-900}
ci_timeout=${NIGHTSHIFT_CHECK_CI_SECONDS:-900}
settle=${NIGHTSHIFT_CHECK_SETTLE_SECONDS:-60}
poll=${NIGHTSHIFT_CHECK_POLL_SECONDS:-10}
dev_preview_subnet=${NIGHTSHIFT_CHECK_PREVIEW_SUBNET:-10.231.253.0/24}
drill_preview_subnet=${NIGHTSHIFT_DRILL_PREVIEW_SUBNET:-10.231.252.0/24}
dev_deploy_dir=${NIGHTSHIFT_CHECK_DEPLOY_DIR:-${NIGHTSHIFT_DEPLOY_DIR:-/tmp/nightshift-deploy}-check}
work=""
check_config="" # the development stack's copy of deploy/config (copy_config)
dev_started=0
stable_paused=0
worker_policy_off=0 # the paused stable worker has restart policy no (stop_stable_worker)
repolicy=0          # ...and gets it back after the switch (policy_after_up)
unverified="" # the previous tag, while a new release is not yet seen to work

die() {
  echo "upgrade: $*" >&2
  exit 1
}

step() { echo "upgrade: $*"; }

stable() { "$repo/scripts/stable.sh" "$@"; }

# dev <args>...: docker compose on the development stack, built from the checked commit with
# a copy of this checkout's config (copy_config) and its secrets. Never the obs profile: the
# stable instance holds its port.
# The deploy profile is on, as on the stable instance, so a tenant with compose-local gets its
# preview; its preview network, checkouts and environment names are not the stable instance's,
# which runs beside it on the same engine.
dev() {
  local files=(-f "$work/dev/deploy/docker-compose.yml")
  # The shared subscription lock (ADR 0036), when the checked commit has it.
  if [[ -f $work/dev/deploy/docker-compose.sublease.yml ]]; then files+=(-f "$work/dev/deploy/docker-compose.sublease.yml"); fi
  # unless-stopped whatever deploy/.env says: a check stack left stopped after a failure must stay
  # down when Docker starts again, or it takes a second subscription session.
  NIGHTSHIFT_RESTART=unless-stopped NIGHTSHIFT_CONFIG=${check_config:-$repo/deploy/config} NIGHTSHIFT_OFFSITE=$repo/deploy/offsite NIGHTSHIFT_OTLP="" NIGHTSHIFT_TELEMETRY=0 \
    NIGHTSHIFT_PREVIEW_SUBNET=$dev_preview_subnet NIGHTSHIFT_DEPLOY_DIR=$dev_deploy_dir NIGHTSHIFT_ENV_PREFIX=$check_prefix \
    docker compose -p "$dev_project" --env-file "$repo/deploy/.env" "${files[@]}" --profile deploy "$@"
}

# book <compose function> <sql>: one value from an instance's book.
book() { "$1" exec -T postgres psql -U postgres -d book -tA -c "$2"; }
stable_compose() { stable compose "$@"; }

# by_name <project> <args>...: docker compose on a project known only by its name, from its
# containers' labels. Run from /, so that a compose file of the current directory is not read.
by_name() {
  local project=$1
  shift
  (cd / && docker compose -p "$project" "$@")
}

# drop_previews removes the previews the development stack's tasks left: each is a compose project
# of its own, which `dev down` does not touch.
drop_previews() {
  local p
  for p in $(docker compose ls -a -q 2>/dev/null | grep "^$check_prefix-" || true); do
    by_name "$p" down -v --remove-orphans >/dev/null 2>&1 || true
  done
}

# drop_leftovers removes what an earlier run left of the development stack: stopped containers and
# their networks after a failure, previews after an interrupt. They hold address pools the drill
# and the new stack need (live round of 2026-12-09: "all predefined address pools have been fully
# subnetted" after an interrupted run). The development book's volume stays.
drop_leftovers() {
  drop_previews
  by_name "$dev_project" down --remove-orphans >/dev/null 2>&1 || true
}

# child is a long step run in the background (journeys), so an interrupt reaches the trap at once;
# child_step names it for the interrupt's last line.
child="" child_step="" was_interrupted=0
stop_child() {
  if [[ -n $child ]]; then
    # The child is a subshell running dev(); its own child is docker compose, so stop that first.
    # errexit holds in a trap too: a failed stop must not end it before `exit 130`.
    pkill -TERM -P "$child" 2>/dev/null || true
    kill -TERM "$child" 2>/dev/null || true
    wait "$child" 2>/dev/null || true
    child=""
  fi
}

# interrupted ends the run after an INT, TERM or HUP: it says so, and never that a check failed.
# Only a check step can name what was not tagged; later the activation's own lines say where it is.
interrupted() {
  if [[ -n $child_step ]]; then
    echo "upgrade: interrupted during $child_step; nothing was tagged" >&2
  else
    echo "upgrade: interrupted" >&2
  fi
  was_interrupted=1
  stop_child
  exit 130
}

cleanup() {
  local status=$?
  trap '' INT TERM HUP # a second interrupt must not leave the stable worker stopped
  set +e
  if [[ -n $unverified ]]; then
    echo "upgrade: the new release is not verified; to go back: scripts/stable.sh up $unverified" >&2
  fi
  # One subscription session at a time: the stable worker stays down while the development
  # stack may still run a job.
  # After a failure the containers are only stopped, so their logs stay for a look; the next
  # run removes them. An interrupt is no failure to look at: its stack and previews go at once.
  local stopped=1
  if ((dev_started && was_interrupted)); then
    drop_previews
    dev down --remove-orphans >/dev/null 2>&1 || dev stop >/dev/null 2>&1 || stopped=0
  elif ((dev_started)); then
    dev stop >/dev/null 2>&1 || stopped=0
  fi
  if ((!stopped)); then
    if ((stable_paused)); then
      echo "upgrade: the development stack did not stop; stop it, then: scripts/stable.sh compose up -d --force-recreate worker" >&2
    else
      echo "upgrade: the development stack did not stop; stop it" >&2
    fi
    stable_paused=0
  fi
  if ((stable_paused)); then
    start_stable_worker >/dev/null 2>&1 || echo "upgrade: start the stable worker by hand: scripts/stable.sh compose start worker" >&2
  fi
  # A worker left stopped because the development stack did not stop keeps `no` until a person
  # recreates it; otherwise the stable worker gets its policy back.
  if ((worker_policy_off && stopped)); then
    worker_policy_back >/dev/null 2>&1 || echo "upgrade: give the stable worker its restart policy: scripts/stable.sh compose up -d --force-recreate worker" >&2
  fi
  if [[ -n $work ]]; then rm -rf "$work"; fi
  exit "$status"
}

# fill_secrets <deploy dir> <release>: a release may add a generated secret. init-secrets.sh creates only
# the missing files and keeps the others; on Linux it needs root to set their owners.
fill_secrets() {
  local f missing=0
  [[ -f $1/docker-compose.yml ]] || return 0
  for f in $(sed -nE 's#.*file: \./secrets/([^ }]+).*#\1#p' "$1/docker-compose.yml"); do
    [[ -e $1/secrets/$f ]] || missing=1
  done
  ((missing)) || return 0
  "$1/init-secrets.sh" >/dev/null || die "secrets are missing; run as root the deploy/init-secrets.sh of $2"
}

# export_commit <directory>: the sources of the commit, without touching this checkout.
export_commit() {
  mkdir -p "$1"
  git -C "$repo" archive "$commit" | tar -x -C "$1"
}

# tenant_file <config dir>: the check tenant's tenant.yaml in that config directory.
tenant_file() {
  local dir
  # instance.yaml names the tenants directory, relative to the config directory.
  dir=$(sed -nE "s/^tenants:[[:space:]]*['\"]?([^'\" #]+)['\"]?.*/\1/p" "$1/instance.yaml")
  dir=$1/${dir:-tenants}
  echo "${dir%/}/$tenant/tenant.yaml"
}

# check_roles is every role the sandbox task and the journeys run: Lead writes the spec, Builder the
# change, Verifier the review.
check_roles="lead builder verifier"

# role_providers fails early when the check tenant names no provider for a role the check needs.
# Without Lead the tasks wait in idea (task #86 of a journey, 2026-12-02); without a Verifier the
# factory fails closed and the sandbox task stops in human_review with verifier_unavailable
# (docs/runbook/run.md, "Quiet hours and review waits"). Either way the check would wait for a
# release that never comes.
role_providers() {
  local file role
  file=$(tenant_file "$repo/deploy/config")
  [[ -f $file ]] || die "no $file; set NIGHTSHIFT_CHECK_TENANT to a tenant of deploy/config"
  for role in $check_roles; do
    # providers: { ..., role: [x] } or a block with role: [x] or a "- x" list under it.
    awk -v q="'" -v role="$role" '
      BEGIN { flowed = "(^|[{, \t])" role ":[ \t]*\\[[ \t]*[A-Za-z0-9_]"; key = "^[ \t]+" role ":" }
      { sub(/\r$/, ""); sub(/(^|[ \t])#.*/, ""); gsub(/"/, ""); gsub(q, "") }
      flow { buf = buf " " $0; if (index($0, "}")) { flow = 0; if (buf ~ flowed) found = 1 } ; next }
      /^providers:/ {
        rest = substr($0, 11)
        if (index(rest, "{")) { buf = rest; if (index(rest, "}")) { if (buf ~ flowed) found = 1 } else flow = 1 }
        else block = 1
        next
      }
      block && /^[^ \t]/ && NF { block = 0; list = 0 }
      block && NF { i = match($0, /[^ \t]/) - 1; if (!ind) ind = i }
      block && list && NF && i >= ind && /^[ \t]*-[ \t]*[A-Za-z0-9_]/ { found = 1; next }
      block && NF && i == ind { list = 0 }
      block && NF && i == ind && $0 ~ key { v = $0; sub(key "[ \t]*", "", v); if (v ~ /^\[[ \t]*[A-Za-z0-9_]/) found = 1; list = (v == ""); next }
      END { exit !found }
    ' "$file" || die "tenant $tenant names no $role provider in $file (providers.$role); the sandbox task and the journeys need a provider for each of: $check_roles"
  done
}

# copy_config gives the development stack its own copy of deploy/config in which the check tenant
# may release in quiet hours: the factory holds a release until the window ends, so a check run at
# night would wait for a release that comes only in the morning (2026-11-29, task #72 at 08:45 UTC
# in a 22:00-09:00 window). The stable instance keeps the owner's file as it is.
copy_config() {
  local file
  check_config=$work/config
  # -L: a symlinked config, tenants directory or file is copied, never written through.
  cp -RLp "$repo/deploy/config" "$check_config" || die "cannot copy deploy/config"
  file=$(tenant_file "$check_config")
  [[ $(cd "$(dirname "$file")" && pwd -P) == "$(cd "$work" && pwd -P)"/* && ! -L $file ]] ||
    die "the check copy of $tenant's tenant.yaml is not inside $work; nothing was changed"
  if grep -Eq '^[^#]*releases_in_quiet_hours:' "$file"; then # a key, not a comment
    sed -E 's/^([^#]*)releases_in_quiet_hours:[[:space:]]*[A-Za-z~]*/\1releases_in_quiet_hours: true/' "$file" >"$file.check"
  else
    # schedule: { ... }, {}, ~ or null, a "schedule:" block (the key takes its children's indent), or none.
    awk '
      { line = $0; sub(/\r$/, "", line); sub(/(^|[ \t])#.*/, "", line) }
      pending && line ~ /[^ \t]/ {
        ind = substr(line, 1, match(line, /[^ \t]/) - 1)
        print (ind == "" ? "  " : ind) "releases_in_quiet_hours: true"; pending = 0; done = 1
      }
      !done && line ~ /^schedule:[ \t]*(~|null|Null|NULL)[ \t]*$/ { $0 = "schedule: { releases_in_quiet_hours: true }"; done = 1 }
      !done && line ~ /^schedule:[ \t]*\{[ \t]*\}[ \t]*$/ { sub(/\{[ \t]*\}/, "{ releases_in_quiet_hours: true }"); done = 1 }
      !done && line ~ /^schedule:[ \t]*\{/ { sub(/\{/, "{ releases_in_quiet_hours: true,"); done = 1 }
      !done && line ~ /^schedule:[ \t]*$/ { pending = 1 }
      { print }
      END {
        if (pending) print "  releases_in_quiet_hours: true"
        else if (!done) print "schedule: { releases_in_quiet_hours: true }"
      }
    ' "$file" >"$file.check"
  fi && mv "$file.check" "$file" || die "cannot let $tenant release in quiet hours in the check copy of $file"
  step "check tenant $tenant may release in quiet hours on the development stack only"
}

# ci_cancelled stops the wait when every verify run of the commit was cancelled: a newer push to
# main replaced a queued run, so ci-ok never starts and waiting would only burn ci_timeout.
ci_cancelled() {
  local runs
  runs=$(cd "$repo" && gh api "repos/{owner}/{repo}/actions/runs?head_sha=$commit" \
    --jq '[.workflow_runs[] | select(.name == "verify") | "\(.status) \(.conclusion)"] | unique | join(",")') || die "cannot read the runs of $commit"
  [[ $runs == "completed cancelled" ]] &&
    die "the verify run of $commit was cancelled before ci-ok ran (a newer push replaced it); check a newer commit: deploy/upgrade.sh <commit>"
  return 0
}

# ci_green waits for the ci-ok check of the commit and requires its success.
ci_green() {
  local result waited=0
  while :; do
    # gh takes {owner}/{repo} from the directory it runs in.
    result=$(cd "$repo" && gh api "repos/{owner}/{repo}/commits/$commit/check-runs?check_name=ci-ok" \
      --jq '.check_runs[0] | "\(.status) \(.conclusion)"') || die "cannot read CI of $commit"
    case $result in
    "completed success") return 0 ;;
    completed*) die "ci-ok of $commit is ${result#completed }" ;;
    "null null") ci_cancelled ;; # no ci-ok yet: it may be coming, or the whole run may be gone
    esac
    ((waited < ci_timeout)) || die "ci-ok of $commit did not finish in ${ci_timeout}s"
    sleep "$poll"
    waited=$((waited + poll + 1))
  done
}

# stable_running stops the upgrade before anything starts when the stable instance has a release
# but its book does not answer: the check would pause a worker that is not there and fail later
# with "cannot read the stable book" (DG3 live check, 2026-12-21). A first install has no release.
stable_running() {
  [[ -f $state/current ]] || return 0
  book stable_compose "SELECT 1" >/dev/null 2>&1 ||
    die "the stable instance is not running (its book does not answer); start it with: scripts/stable.sh compose up -d (with the profiles it runs), then run the upgrade again"
}

# The stable instance runs `restart: always`, which brings a stopped worker back when Docker starts
# again; the paused worker gets `no` until it is woken, so a Docker restart during the check cannot
# start a second subscription session (review of DG4).
stop_stable_worker() {
  local id
  stable compose stop worker
  id=$(stable compose ps -aq worker) || die "cannot find the stable worker"
  if [[ -n $id ]]; then
    worker_policy_off=1
    docker update --restart no "$id" >/dev/null || die "cannot keep the stable worker paused"
  fi
}

# worker_policy_back gives the stable worker its policy again. `up` of an unchanged release keeps
# the container, and with it the `no` (review of DG4), so cleanup calls this on every path.
worker_policy_back() {
  local id
  id=$(stable compose ps -aq worker) || return 1
  if [[ -n $id ]]; then docker update --restart always "$id" >/dev/null || return 1; fi
  worker_policy_off=0
}

# policy_after_up gives the worker paused before the switch its policy back once up returned.
policy_after_up() {
  ((repolicy)) || return 0
  repolicy=0
  worker_policy_back || echo "upgrade: give the stable worker its restart policy: scripts/stable.sh compose up -d --force-recreate worker" >&2
}

start_stable_worker() {
  worker_policy_back || true
  stable compose start worker
}

# A subscription allows one session at a time, so without a shared lock the stable worker rests
# during the check.
# A job may be claimed between the count and the stop; then the worker goes back to work.
pause_stable() {
  local busy running waited=0
  while :; do
    busy=$(book stable_compose "SELECT count(*) FROM book.jobs WHERE state IN ('queued', 'running')") || die "cannot read the stable book"
    if [[ $busy == 0 ]]; then
      stable_paused=1
      stop_stable_worker
      running=$(book stable_compose "SELECT count(*) FROM book.jobs WHERE state = 'running'") || die "cannot read the stable book"
      [[ $running == 0 ]] && return 0
      start_stable_worker
      stable_paused=0
    fi
    ((waited < idle_timeout)) || die "the stable instance is still busy after ${idle_timeout}s"
    sleep "$poll"
    waited=$((waited + poll + 1))
  done
}

# shares_session: the running release and the checked commit both hold the subscription lock, so
# their workers take turns on one session and the stable worker need not rest (ADR 0036).
# The running stable worker is asked, not its release's files: it must mount the lock volume
# (review of B3).
sublease_file=deploy/docker-compose.sublease.yml
shares_session() {
  local id mounts
  git -C "$repo" cat-file -e "$commit:$sublease_file" 2>/dev/null || return 1
  id=$(stable compose ps -q worker 2>/dev/null) && [[ -n $id ]] || return 1
  mounts=$(docker inspect --format '{{range .Mounts}}{{.Name}}:{{.Destination}} {{end}}' "$id" 2>/dev/null) || return 1
  [[ " $mounts" == *" nightshift-sublease:/run/nightshift/sublease "* ]]
}

# The development stack checks the agent CLIs that the stable instance will be built with.
same_versions() {
  local a b
  [[ -f $state/env ]] || return 0
  # A file may pin neither CLI; grep then finds nothing, which is not an error.
  a=$(grep -E '^(CLAUDE_CODE|CODEX)_VERSION=' "$repo/deploy/.env" | sort || true)
  b=$(grep -E '^(CLAUDE_CODE|CODEX)_VERSION=' "$state/env" | sort || true)
  [[ $a == "$b" ]] || die "deploy/.env and $state/env pin different agent CLI versions"
}

wait_healthy() {
  local i
  for ((i = 0; i < 60; i++)); do
    dev exec -T nightshift nightshift status --health >/dev/null 2>&1 && return 0
    sleep 2
  done
  die "the development stack is not healthy"
}

tool_install() {
  [[ -f $work/dev/mise.toml ]] || return 0
  # shellcheck disable=SC2016 # expanded by the shell in the container
  tar -C "$work/dev" -cf - mise.toml mise.lock .mise | dev exec -T -u 20001 toolchain sh -c '
    d=/work/_upgradecheck; rm -rf "$d" && mkdir -p "$d/p" && cd "$d/p" && tar -xf - &&
    HOME=/home/agent MISE_DATA_DIR="$d/data" MISE_CACHE_DIR="$d/cache" MISE_TRUSTED_CONFIG_PATHS="$d/p" MISE_YES=1 mise install --yes
    status=$?; cd /; rm -rf "$d"; exit $status'
}

# The module is removed from the cache first, so that it has to come from the public proxy.
module_download() {
  dev exec -T modcache rm -rf /var/lib/athens/github.com/klauspost/compress/v1.18.0 || die "cannot clear the module from the cache"
  dev exec -T -u 20001 worker sh -c '
    curl -fsS --max-time 180 -o /dev/null http://modcache:3000/github.com/klauspost/compress/@v/v1.18.0.zip &&
    curl -fsS --max-time 60 -o /dev/null http://modcache:3000/sumdb/sum.golang.org/supported'
}

# The sandbox and journey tasks of the check tenant that cancel may end: a task in ready or
# merging is left alone, since the merge train may be merging it.
check_tasks="tenant = '$tenant' AND (title LIKE 'feat: add live-%.sh that prints exactly: live check %' OR title LIKE 'journey %')
    AND state NOT IN ('ready', 'merging')"
open_tasks="state NOT IN ('released', 'rolled_back', 'merged_by_team', 'handed_off', 'canceled', 'rejected')"

# cancel_old_checks cancels the sandbox and journey tasks earlier checks left open: one that
# waits (for quiet hours, a review, a slot) still holds its preview, and with capacity.previews: 1
# the new task would wait for that slot (2026-11-29 09:15 UTC: 600 s behind an older check task).
# A canceled task's preview goes at the next sweep. A task the factory will not cancel is named,
# and the check goes on. Each cancel reads no stdin: compose exec would swallow the list.
cancel_old_checks() {
  local old id
  old=$(book dev "SELECT id FROM book.tasks WHERE $open_tasks AND $check_tasks ORDER BY id") ||
    die "cannot read the earlier sandbox tasks"
  for id in $old; do
    dev exec -T nightshift nightshift cancel --tenant "$tenant" "$id" </dev/null ||
      echo "upgrade: earlier sandbox task #$id was not canceled; the new one may wait for its preview slot" >&2
  done
}

# note_leftovers keeps the ids of every other task open in the development book when the stack
# starts, of any tenant and title. They are not canceled, since the book may be a person's own
# development instance; the log step leaves out their lines instead (2026-12-02: smoke tasks of
# 2026-11-25 looping on a GitHub App 404 failed it). A line of theirs without a task id still counts.
leftovers=""
note_leftovers() {
  local ids
  ids=$(book dev "SELECT string_agg(id::text, '|' ORDER BY id) FROM book.tasks WHERE $open_tasks AND NOT ($check_tasks)") ||
    die "cannot read the tasks open in the development book"
  leftovers=$ids
  [[ -z $leftovers ]] || echo "upgrade: tasks left open in the development book, whose log lines the log step leaves out: ${leftovers//|/, }"
}

# without_leftovers drops the log lines of the tasks note_leftovers found.
without_leftovers() {
  if [[ -z $leftovers ]]; then
    cat
  else
    grep -vE "\"task\":($leftovers)[,}]" || true
  fi
}

# lease_wait <task>: seconds the task's jobs waited for the stable instance's subscription session,
# an open wait up to now; the sandbox task's timeout does not count them (ADR 0036). A wait ends at
# the next event that shows its job moved on, or at the next wait, so none is counted twice.
lease_wait() {
  local s
  s=$(book dev "SELECT coalesce(sum(extract(epoch FROM coalesce(
      (SELECT min(d.created_at) FROM book.events d WHERE d.task_id = w.task_id
        AND d.kind IN ('worker.lease.waited', 'worker.turn.started', 'worker.job.error', 'worker.lease.waiting') AND d.id > w.id),
      now()) - w.created_at))::int, 0)
    FROM book.events w WHERE w.task_id = $1 AND w.kind = 'worker.lease.waiting'") || s=0
  [[ $s =~ ^[0-9]+$ ]] || s=0
  echo "$s"
}

sandbox_task() {
  local short=${commit:0:7} name added id state="" waited=0
  name=live-$short-$(date +%H%M%S)
  added=$(dev exec -T nightshift nightshift task add "$tenant" "feat: add $name.sh that prints exactly: live check $short") ||
    die "cannot add the sandbox task"
  echo "$added"
  id=$(printf '%s\n' "$added" | sed -n 's/^queued task #\([0-9][0-9]*\).*/\1/p')
  [[ -n $id ]] || die "task add did not name the task"
  while ((waited < task_timeout + $(lease_wait "$id"))); do
    state=$(book dev "SELECT state FROM book.tasks WHERE id = $id")
    case $state in
    released) return 0 ;;
    escalated | human_review | canceled) die "sandbox task #$id is in $state, not released" ;;
    esac
    sleep "$poll"
    waited=$((waited + poll + 1))
  done
  die "sandbox task #$id is still in '$state' after ${task_timeout}s"
}

# journeys: typical tasks end to end on the sandbox tenant with real models (a large document, an
# owner question, an Edit on the spec), each judged by the journey checks. Any finding stops the
# upgrade; the output names the task and the rule (docs/runbook/stable.md, "Journeys").
journeys() {
  # The tag names this run, not only the commit: a second run on the same commit would ask for the
  # same change, and Lead cancels it as a duplicate of the first (2026-12-02, task 93).
  # In the background and waited for: bash runs a trap only after a foreground child ends, so an
  # interrupt during a journey of an hour or more did nothing until it ended (Mac upgrade,
  # 2026-12-03). The trap stops the child; cleanup then stops the development stack it runs on.
  # An interrupt is not a finding: Ctrl-C also reaches docker compose, which then ends with the
  # signal's status (above 128), maybe before the trap runs (live round of 2026-12-09, J14).
  local status=0
  child_step="the journeys on $tenant"
  dev exec -T nightshift nightshift eval journeys --tenant "$tenant" --tag "${commit:0:7}-$(date -u +%m%d%H%M%S)" &
  child=$!
  wait "$child" || status=$?
  child=""
  ((status <= 128)) || interrupted
  ((status == 0)) || die "the journeys on $tenant found defects (above); nothing was tagged"
  child_step=""
}

# errors_in <compose function> <since>: error lines of every service. A worker that asks for a
# job while nightshift is still starting is not one.
errors_in() {
  local logs
  logs=$("$1" logs --since "$2" 2>&1) || die "cannot read the logs"
  printf '%s\n' "$logs" |
    grep -E '"level":"(ERROR|error|fatal|panic)"| (ERROR|FATAL|PANIC):|level=(error|fatal)|\| (panic:|fatal error:)' |
    grep -vE 'jobs/claim.*connection refused' || true
}

check() {
  local since found
  step "CI"
  ci_green
  step "leftovers of an earlier run"
  drop_leftovers
  step "drill"
  export_commit "$work/drill" # its own random secrets, never this checkout's
  NIGHTSHIFT_DRILL_PREVIEW_SUBNET=$drill_preview_subnet "$work/drill/scripts/drill.sh"
  if shares_session; then
    step "the stable worker keeps working: both stacks take turns on the subscription session"
  else
    step "pause the stable worker"
    pause_stable
  fi
  step "development stack at ${commit:0:7}"
  export_commit "$work/dev"

  ln -sfn "$repo/deploy/secrets" "$work/dev/deploy/secrets"
  fill_secrets "$work/dev/deploy" "${commit:0:7}"
  since=$(date -u +%Y-%m-%dT%H:%M:%SZ)
  dev_started=1
  # A network keeps the subnet it was made with; a stack left by an earlier run would keep a stale one.
  dev down --remove-orphans >/dev/null 2>&1 || true
  if [[ -f $work/dev/$sublease_file ]]; then
    docker volume create nightshift-sublease >/dev/null || die "cannot create the volume nightshift-sublease"
  fi
  dev up -d --build --remove-orphans
  wait_healthy
  step "earlier tasks of the development book"
  note_leftovers
  cancel_old_checks
  step "doctor"
  dev exec -T nightshift nightshift doctor
  dev exec -T worker nightshift doctor --worker
  step "tool install from an empty directory"
  tool_install
  step "module download through modcache"
  module_download
  step "sandbox task"
  sandbox_task
  step "journeys"
  journeys
  step "backup, off-site copy and restore test"
  dev exec -T backup /etc/backup/dump.sh
  dev exec -T offsite sh /etc/backup/offsite.sh
  dev exec -T backup /etc/backup/restore-test.sh
  step "logs"
  found=$(errors_in dev "$since" | without_leftovers)
  [[ -z $found ]] || die "errors in the logs of the development stack:
$(printf '%s\n' "$found" | head -n 10)"
  step "stop the development stack"
  dev down || die "the development stack did not stop"
  dev_started=0
}

next_tag() {
  local base n=2 name
  base=factory-stable-$(date +%F)
  name=$base
  while git -C "$repo" rev-parse -q --verify "refs/tags/$name" >/dev/null; do
    name=$base.$n
    n=$((n + 1))
  done
  echo "$name"
}

# stable up checks the cached commit of the tag and runs both doctors. Confirm that the
# running services actually came from that release's Compose project file as well.
running_release() {
  local tag=$1 service id config
  [[ $(stable current) == "$tag" ]] || return 1
  for service in nightshift worker; do
    id=$(stable compose ps -q "$service") && [[ -n $id ]] || return 1
    config=$(docker inspect --format '{{if .State.Running}}{{index .Config.Labels "com.docker.compose.project.config_files"}}{{end}}' "$id") || return 1
    [[ $config == "$state/releases/$tag/deploy/docker-compose.yml" ]] || return 1
  done
}

restore_previous() {
  local previous=$1 candidate=$2 reason=$3
  step "$reason; going back to $previous"
  if ! stable up "$previous" || ! running_release "$previous"; then
    die "recovery could not be confirmed; run: scripts/stable.sh up $previous"
  fi
  unverified=""
  policy_after_up
  die "$previous is running again; the upgrade failed (ignore the launcher's hint to go back to $candidate)"
}

upgrade() {
  local tag previous since found services down
  previous=$(stable current)
  git -C "$repo" fetch -q --tags origin
  tag=$(next_tag)
  step "tag $tag"
  git -C "$repo" tag -a "$tag" "$commit" -m "Live check by deploy/upgrade.sh passed"
  if ! git -C "$repo" push -q origin "refs/tags/$tag"; then
    git -C "$repo" tag -d "$tag" >/dev/null
    die "cannot push the tag; nothing was upgraded"
  fi
  step "upgrade the stable instance, previous release $previous"
  since=$(date -u +%Y-%m-%dT%H:%M:%SZ)
  unverified=$previous
  stable_paused=0 # up can change the selected tag before returning, including on interruption
  # Likewise the paused worker keeps `no` until up returns: an interrupted switch leaves it to the
  # operator (review of DG4). Up of an unchanged release keeps the container and its `no`.
  repolicy=$worker_policy_off
  worker_policy_off=0
  stable up "$tag" || restore_previous "$previous" "$tag" "$tag did not start"
  policy_after_up
  sleep "$settle"
  # -a lists stopped services too. A one-shot (migrate, grafana-login) is meant to exit with 0; a
  # service with a restart policy is restarted after a 0 as well, so it never rests in "exited 0".
  services=$(stable compose ps -a --format '{{.Service}} {{.State}} {{.ExitCode}}') || restore_previous "$previous" "$tag" "cannot list the stable services"
  down=$(printf '%s\n' "$services" | grep -E ' (restarting|exited|dead) ' | grep -vE ' exited 0$' || true)
  [[ -z $down ]] || restore_previous "$previous" "$tag" "a service of $tag does not stay up:
$down"
  found=$(errors_in stable_compose "$since") || restore_previous "$previous" "$tag" "cannot read the stable logs"
  [[ -z $found ]] || restore_previous "$previous" "$tag" "$tag runs, but its logs hold errors:
$(printf '%s\n' "$found" | head -n 10)"
  unverified=""
  step "move CLI state from before per-tenant HOMEs out of the agent's reach"
  legacy_home "$tag"
  step "$tag is running"
}

# legacy_home moves the pre-#310 CLI state out of the stable instance's shared agent HOME
# (deploy/legacy-home.sh). The worker drops every capability, and the agent user owns that HOME, so
# a one-off container runs the script as root with the two capabilities a move into a root-only
# directory needs.
legacy_home() {
  stable compose run --rm --no-deps -T --user 0 --cap-add DAC_OVERRIDE --cap-add FOWNER --entrypoint sh worker -s -- /home/agent \
    <"$repo/deploy/legacy-home.sh" || die "$1 runs, but the old CLI state in /home/agent was not moved; retry only this step: scripts/stable.sh compose run --rm --no-deps -T --user 0 --cap-add DAC_OVERRIDE --cap-add FOWNER --entrypoint sh worker -s -- /home/agent <deploy/legacy-home.sh"
}

# ui_paths are where a change may lie for a UI-only update: the app and its proxy. The Dockerfile's
# ui stage is not among them, since the same file builds the core and the worker.
ui_paths='^(ui/|deploy/ui/)'

# ui_only ships a commit whose difference to the running release lies only under ui_paths: CI, the
# UI image check on a real engine, a tag, then scripts/stable.sh ui. The core and the worker keep
# running, so no journey runs and no job waits (ADR 0036).
ui_only() {
  local running base changed other tag previous i
  running=$(stable current)
  base=$(git -C "$repo" rev-parse -q --verify "refs/tags/$running^{commit}") || die "no tag $running in this checkout"
  # An older commit would put older screens back under a newer tag.
  git -C "$repo" merge-base --is-ancestor "$base" "$commit" || die "$commit does not follow the running release $running"
  # --no-renames: a file moved into ui/ shows its old path too, so it cannot hide a core change.
  changed=$(git -C "$repo" diff --no-renames --name-only "$base" "$commit")
  [[ -n $changed ]] || die "$commit holds no change against $running"
  other=$(printf '%s\n' "$changed" | grep -vE "$ui_paths" || true)
  [[ -z $other ]] || die "$commit changes more than the web UI against $running; run deploy/upgrade.sh:
$(printf '%s\n' "$other" | head -n 10)"
  step "CI"
  ci_green
  step "UI image check"
  export_commit "$work/ui"
  "$work/ui/scripts/ui-image-check.sh" || die "the UI image check of ${commit:0:7} failed; nothing was tagged"
  git -C "$repo" fetch -q --tags origin
  tag=$(next_tag)
  step "tag $tag"
  git -C "$repo" tag -a "$tag" "$commit" -m "UI-only update by deploy/upgrade.sh --ui-only"
  if ! git -C "$repo" push -q origin "refs/tags/$tag"; then
    git -C "$repo" tag -d "$tag" >/dev/null
    die "cannot push the tag; nothing was upgraded"
  fi
  previous=$(cat "$state/ui" 2>/dev/null || echo "$running")
  step "restart the ui at $tag, previous $previous"
  stable ui "$tag" || die "the ui of $tag did not start; go back: scripts/stable.sh ui $previous"
  for ((i = 0; i < 15; i++)); do
    if curl -fsS -o /dev/null --max-time 5 "$ui_url"; then
      step "the ui of $tag answers on $ui_url"
      return 0
    fi
    sleep "$ui_poll"
  done
  stable ui "$previous" || die "the ui of $tag does not answer and $previous did not start again; run: scripts/stable.sh ui $previous"
  die "the ui of $tag did not answer on $ui_url; $previous runs again"
}
ui_url=${NIGHTSHIFT_UI_URL:-http://127.0.0.1:3100/}
ui_poll=${NIGHTSHIFT_UI_POLL_SECONDS:-2}

main() {
  local only=0 uionly=0 ref=origin/main
  case ${1:-} in
  --check-only) only=1 && shift ;;
  --ui-only) uionly=1 && shift ;;
  esac
  [[ $# -le 1 && ${1:-} != -* ]] || die "usage: deploy/upgrade.sh [--check-only | --ui-only] [commit]"
  git -C "$repo" fetch -q origin main || die "cannot fetch origin"
  commit=$(git -C "$repo" rev-parse -q --verify "${1:-$ref}^{commit}") || die "no commit ${1:-$ref}"
  git -C "$repo" merge-base --is-ancestor "$commit" origin/main || die "$commit is not on main"
  # This script and scripts/stable.sh run from this checkout, not from the commit: an older checkout
  # lacks their fixes for the release it builds (2026-12-04, a checkout at c3a871d built 5164b44
  # without its version, so the UI showed "dev").
  git -C "$repo" merge-base --is-ancestor "$commit" HEAD ||
    die "this checkout ($(git -C "$repo" rev-parse --short HEAD)) is older than ${commit:0:7}; update it first: git -C $repo checkout main && git -C $repo pull --ff-only"
  if ((uionly)); then
    work=$(mktemp -d "${TMPDIR:-/tmp}/nightshift-upgrade.XXXXXX")
    trap 'rm -rf "$work"' EXIT
    ui_only
    return 0
  fi
  [[ -f $repo/deploy/config/instance.yaml && -f $repo/deploy/.env ]] || die "the development stack is not set up (docs/setup.md)"

  role_providers
  same_versions
  stable_running
  work=$(mktemp -d "${TMPDIR:-/tmp}/nightshift-upgrade.XXXXXX")
  trap cleanup EXIT
  trap interrupted INT TERM HUP
  copy_config # before anything starts: the check tenant releases in quiet hours, on the development stack only

  check
  if ((only)); then
    step "every check passed for $commit; nothing was tagged or upgraded"
    return 0
  fi
  upgrade
}

main "$@"
