#!/usr/bin/env bash
# Builds the web UI image and checks it on a real engine: it serves the app, passes only GET and
# HEAD, sends the bearer token to the API itself (never one the client sends), and sets the
# Content Security Policy. The upstream is a throwaway Node server that echoes the Authorization
# header. Needs Docker; CI runs it in job `ui`.
set -euo pipefail
cd "$(dirname "$0")/.."

net=ns-ui-check-$$
tmp=$(mktemp -d)
cleanup() {
  docker rm -f "$net-ui" "$net-api" "$net-filler" >/dev/null 2>&1 || true
  docker network rm "$net" >/dev/null 2>&1 || true
  rm -rf "$tmp"
}
trap cleanup EXIT

docker build --target ui -t nightshift-ui-check .
docker build --target ui-build -t nightshift-ui-check-build .

token=$(od -An -N16 -tx1 /dev/urandom | tr -d ' \n')
printf '%s' "$token" >"$tmp/ui_token"
chmod 0444 "$tmp/ui_token"

docker network create "$net" >/dev/null
start_api() {
  docker run -d --name "$net-api" --network "$net" --network-alias nightshift-readapi \
    nightshift-ui-check-build node -e \
    "require('http').createServer((q,r)=>r.end('auth='+(q.headers.authorization||'none')+' method='+q.method)).listen(8099)" >/dev/null
}
start_api
docker run -d --name "$net-ui" --network "$net" --read-only --cap-drop ALL \
  --security-opt no-new-privileges:true --tmpfs /tmp --user 10001 \
  -v "$tmp/ui_token:/run/secrets/ui_token:ro" -p 127.0.0.1:18080:8080 nightshift-ui-check >/dev/null

url=http://127.0.0.1:18080
for _ in $(seq 1 30); do
  curl -fsS -o /dev/null "$url/" 2>/dev/null && break
  sleep 1
done

fail=0
check() { # check <what> <command...>
  local what=$1
  shift
  if "$@"; then echo "ok: $what"; else echo "FAIL: $what"; fail=1; fi
}
code() { curl -s -o /dev/null -w '%{http_code}' "$@"; }

check "the app is served" test "$(curl -fsS "$url/" | grep -c '<div id="root">')" -eq 1
check "a screen path falls back to the app" test "$(code "$url/t/x/overview")" = 200
check "the CSP names only itself" bash -c "curl -sI '$url/' | grep -i '^content-security-policy:.*default-src .self.'"
check "the token is added to /api/" test "$(curl -fsS "$url/api/v1/tenants")" = "auth=Bearer $token method=GET"
check "a client's own token is replaced" test "$(curl -fsS -H 'Authorization: Bearer evil' "$url/api/v1/tenants")" = "auth=Bearer $token method=GET"
for m in POST PUT PATCH DELETE; do
  check "$m /api/ is 405" test "$(code -X "$m" "$url/api/v1/tenants")" = 405
  check "$m / is 405" test "$(code -X "$m" "$url/")" = 405
done
# A recreated nightshift gets a new address; the proxy must find it again without a restart.
docker rm -f "$net-api" >/dev/null
docker run -d --name "$net-filler" --network "$net" nightshift-ui-check-build sleep 60 >/dev/null # takes the freed address
start_api
again() {
  for _ in $(seq 1 20); do
    [ "$(curl -s "$url/api/v1/tenants")" = "auth=Bearer $token method=GET" ] && return 0
    sleep 1
  done
  return 1
}
check "the proxy follows a recreated API" again
check "HEAD is allowed" test "$(code -I "$url/")" = 200
exit "$fail"
