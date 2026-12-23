#!/usr/bin/env bash
# Runs a tagged release of the factory as its own compose project, beside the development stack
# in this checkout (docs/runbook/stable.md, "Stable instance").
set -euo pipefail

repo=$(cd "$(dirname "$0")/.." && pwd)
state=${NIGHTSHIFT_STABLE_HOME:-$HOME/.nightshift/stable}
secrets=${NIGHTSHIFT_STABLE_SECRETS:-$repo/deploy/secrets}
# Compose reads a relative config path as a volume name, and a relative link would dangle.
for dir in "$state" "$secrets"; do
  [[ $dir == /* ]] || {
    echo "stable: $dir must be an absolute path" >&2
    exit 1
  }
done
project=nightshift-stable
# How long a switch waits for the old worker to finish its running job (ADR 0036).
drain_timeout=${NIGHTSHIFT_DRAIN_SECONDS:-3600}
drain_poll=${NIGHTSHIFT_DRAIN_POLL_SECONDS:-5}

die() {
  echo "stable: $*" >&2
  exit 1
}

usage() {
  cat >&2 <<'USAGE'
usage: scripts/stable.sh up <tag>              build the tag, drain the old worker, start it and run doctor
       scripts/stable.sh ui <tag>              build the tag's web UI and restart only the ui service
       scripts/stable.sh compose <args>...     docker compose on the running release
       scripts/stable.sh current               print the running tag
USAGE
  exit 2
}

# compose <tag> <args>...: docker compose on one release, with this instance's config.
compose() {
  local tag=$1 dir=$state/releases/$1 files
  shift
  files=(-f "$dir/deploy/docker-compose.yml")
  # A release with the shared subscription lock mounts it (ADR 0036).
  if [[ -f $dir/deploy/docker-compose.sublease.yml ]]; then files+=(-f "$dir/deploy/docker-compose.sublease.yml"); fi
  # always: the stable instance comes back when Docker starts again (deploy/docker-compose.yml).
  NIGHTSHIFT_RESTART=always NIGHTSHIFT_VERSION=$tag NIGHTSHIFT_CONFIG=$state/config NIGHTSHIFT_OFFSITE=$state/offsite \
    docker compose -p "$project" --env-file "$state/env" "${files[@]}" \
    --profile obs --profile deploy "$@"
}

# sublease_volume creates the lock volume every stack on this engine shares; it is external, so no
# stack's `down -v` removes it. Creating an existing volume changes nothing.
sublease_volume() {
  [[ -f $state/releases/$1/deploy/docker-compose.sublease.yml ]] || return 0
  docker volume create nightshift-sublease >/dev/null || die "cannot create the volume nightshift-sublease"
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

current() {
  [[ -f $state/current ]] || die "nothing is running yet: scripts/stable.sh up <tag>"
  cat "$state/current"
}

# export_tag <tag>: the sources of the tag, written once. Tags do not move.
export_tag() {
  local tag=$1 dir=$state/releases/$1 commit
  commit=$(git -C "$repo" rev-parse -q --verify "refs/tags/$tag^{commit}") || die "no tag $tag"
  if [[ -d $dir ]]; then
    [[ $(cat "$dir/.commit") == "$commit" ]] || die "tag $tag moved; make a new tag instead"
  else
    rm -rf "$dir.partial"
    mkdir -p "$dir.partial"
    git -C "$repo" archive "$commit" | tar -x -C "$dir.partial"
    echo "$commit" >"$dir.partial/.commit"
    mv "$dir.partial" "$dir"
  fi
  ln -sfn "$secrets" "$dir/deploy/secrets"
}

# drain <tag>: the worker of the running release finishes its job and claims no new one, so the
# switch cuts no job off (ADR 0036). A release without drain, a stopped worker or a job past
# drain_timeout is switched as before: a job cut off goes back to the queue when its lease ends.
drain() {
  local tag=$1 before deadline
  grep -qs 'worker drained' "$state/releases/$tag/internal/execution/runner/runner.go" || {
    # Go ignores a signal it was not told to catch, so the release would wait the whole timeout.
    echo "stable: $tag cannot drain its worker; a running job is cut off and retried"
    return 0
  }
  [[ -n $(compose "$tag" ps -q --status running worker 2>/dev/null) ]] || return 0
  # Lines are counted, not filtered by time: the engine's clock may differ from this machine's.
  before=$(drained_lines "$tag")
  compose "$tag" kill -s SIGUSR1 worker >/dev/null || {
    echo "stable: the worker of $tag did not take the drain signal"
    return 0
  }
  echo "stable: draining the worker of $tag (up to ${drain_timeout}s for its running job)"
  deadline=$((SECONDS + drain_timeout))
  until (($(drained_lines "$tag") > before)); do
    if ((SECONDS >= deadline)); then
      echo "stable: the worker of $tag is still busy after ${drain_timeout}s; its job is cut off and retried"
      break
    fi
    sleep "$drain_poll"
  done
  # A drained worker claims nothing until it restarts, and up does not recreate a container whose
  # image and config did not change, so it is stopped here and up starts it again.
  compose "$tag" stop worker >/dev/null
  echo "stable: the worker of $tag is stopped"
}

# drained_lines <tag>: how many times the worker of the release logged that it is drained.
drained_lines() {
  compose "$1" logs --no-log-prefix worker 2>/dev/null | grep -c '"msg":"worker drained"' || true
}

# prepare <tag>: the checks before a tag runs, its sources and its secrets.
prepare() {
  local tag=$1
  [[ $tag =~ ^[A-Za-z0-9._-]+$ ]] || die "a tag may hold letters, digits, dots, dashes and underscores"
  [[ -f $state/config/instance.yaml ]] || die "no config in $state/config"
  [[ -f $state/env ]] || die "no $state/env (CLAUDE_CODE_VERSION, CODEX_VERSION)"
  [[ -d $secrets ]] || die "no secrets directory $secrets"
  mkdir -p "$state/offsite"
  export_tag "$tag"
  fill_secrets "$state/releases/$tag/deploy" "$tag"
}

# ui <tag>: the web UI of the tag, alone; the core and the worker keep running (ADR 0036). Its tag
# is kept in $state/ui, since it may differ from the running release.
ui() {
  local tag=$1
  prepare "$tag"
  compose "$tag" --profile ui build ui || die "build of the ui of $tag failed"
  compose "$tag" --profile ui up -d --no-deps ui || die "the ui of $tag did not start"
  echo "$tag" >"$state/ui"
  echo "stable: the ui of $tag is running"
}

up() {
  local tag=$1 previous="" ui_running="" tunnel_running="" i
  if [[ -f $state/current ]]; then previous=$(current); fi
  prepare "$tag"

  # The running containers stay as they are; images that did build are replaced, so the
  # current tag must be built again before anything recreates a container.
  compose "$tag" build ||
    die "build of $tag failed${previous:+; restore the images with: scripts/stable.sh up $previous}"
  if [[ -n $previous ]]; then ui_running=$(compose "$previous" --profile ui ps -q --status running ui 2>/dev/null || true); fi
  if [[ -n $previous ]]; then tunnel_running=$(compose "$previous" --profile tunnel ps -q --status running tunnel 2>/dev/null || true); fi
  if [[ -n $previous && $previous != "$tag" ]]; then
    drain "$previous"
    echo "$previous" >"$state/previous"
  fi
  echo "$tag" >"$state/current"
  if [[ -f $state/previous ]]; then
    echo "stable: to go back: scripts/stable.sh up $(cat "$state/previous")"
  fi
  sublease_volume "$tag"
  compose "$tag" up -d --remove-orphans
  for ((i = 0; i < 30; i++)); do
    compose "$tag" exec -T nightshift nightshift status --health >/dev/null 2>&1 && break
    sleep 2
  done
  compose "$tag" exec -T nightshift nightshift doctor
  compose "$tag" exec -T worker nightshift doctor --worker
  # A running web UI follows the release, so it never shows an older API's screens.
  # A UI that does not start is named, not rolled back with the release: it only reads.
  if [[ -n $ui_running ]]; then
    (ui "$tag") || echo "stable: the ui of $tag did not start; retry: scripts/stable.sh ui $tag" >&2
  else
    rm -f "$state/ui" # no UI runs from an older tag; a UI started later is the release's own
  fi
  # A running tunnel is recreated too, so a new image reaches it; a tunnel that was off stays off.
  # One that does not start is named, not rolled back with the release.
  if [[ -n $tunnel_running ]]; then
    compose "$tag" --profile tunnel up -d --no-deps tunnel ||
      echo "stable: the tunnel of $tag did not start; retry: scripts/stable.sh compose --profile tunnel up -d --no-deps tunnel" >&2
  fi
  echo "stable: $tag is running"
}

case ${1:-} in
up)
  [[ $# -eq 2 ]] || usage
  up "$2"
  ;;
ui)
  [[ $# -eq 2 ]] || usage
  ui "$2"
  ;;
compose)
  shift
  tag=$(current)
  compose "$tag" "$@"
  ;;
current) current ;;
*) usage ;;
esac
