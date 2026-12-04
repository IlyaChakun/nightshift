#!/bin/sh
# Creates deploy/secrets/ with random Postgres passwords and the restic password, each
# file 0400 and owned by the uid of the container that reads it. Run once, as root:
#   sudo deploy/init-secrets.sh   (Linux)
#   deploy/init-secrets.sh        (macOS with Docker Desktop)
# Chat and GitHub tokens are pasted by hand afterwards (docs/runbook/run.md). Existing files are kept.
set -eu
dir=$(dirname "$0")/secrets
mkdir -p "$dir"
chmod 0711 "$dir"

pg_uid=999       # postgres in the pgvector (Debian) image
ns_uid=10001     # nightshift and migrate

# Docker Desktop on macOS shows a mounted file as owned by whoever reads it, so the owner
# stays you and no sudo is needed. On Linux the owner is the reading container's uid.
own() {          # own <uid> <file>
	[ "$(uname -s)" = Darwin ] || chown "$1" "$2"
}

rand() { od -An -N24 -tx1 /dev/urandom | tr -d ' \n'; }
put() {          # put <name> <uid> <value>
	[ -e "$dir/$1" ] && return 0
	umask 077
	printf '%s' "$3" >"$dir/$1"
	own "$2" "$dir/$1"
	chmod 0400 "$dir/$1"
}

keep() { cat "$dir/$1" 2>/dev/null || rand; }   # reuse a password that already exists
owner_pw=$(keep pg_owner_password)
service_pw=$(keep pg_nightshift_password)
put pg_admin "$pg_uid" "$(rand)"
put pg_owner_password "$pg_uid" "$owner_pw"
put pg_nightshift_password "$pg_uid" "$service_pw"
put pg_backup_password "$pg_uid" "$(rand)"   # backup runs as root and reads it too
put pg_owner "$ns_uid" "postgres://book_owner:$owner_pw@postgres:5432/book?sslmode=disable"
put pg_nightshift "$ns_uid" "postgres://nightshift:$service_pw@postgres:5432/book?sslmode=disable"
readapi_pw=$(keep pg_readapi_password)
put pg_readapi_password "$ns_uid" "$readapi_pw"   # migrate sets it on readapi_ro, the web UI's SELECT-only role
put readapi_url "$ns_uid" "postgres://readapi_ro:$readapi_pw@postgres:5432/book?sslmode=disable"
put ui_token "$ns_uid" "$(rand)"   # bearer token of the read API; the ui profile's proxy adds it, 48 characters
put ui_door_token "$ns_uid" "$(rand)"   # sign-in of the web chat door; the person types it once in the browser
put pg_grafana_password "$ns_uid" "$(rand)"   # migrate sets it on grafana_ro; lgtm (root) reads it too
put grafana_admin_password 0 "$(rand)"   # Grafana user admin; lgtm runs as root
if [ ! -e "$dir/worker_token" ]; then
	token=$(rand)
	put worker_token 0 "$token"
	put worker_token.sha256 "$ns_uid" "$(printf '%s' "$token" | sha256sum | cut -d' ' -f1)"
fi
mkdir -p "$dir/harness"          # one file per credential, for example CLAUDE_CODE_OAUTH_TOKEN
chmod 0700 "$dir/harness"
# Empty GitHub secrets keep the conductor off. A key you moved here is only re-owned.
put github_token "$ns_uid" ""
put github_app_id "$ns_uid" ""
put github_app_key "$ns_uid" ""
own "$ns_uid" "$dir/github_app_key"
mkdir -p "$dir/tenants"          # optional: tenants/<name>/github_token, owned by nightshift, 0400
chmod 0700 "$dir/tenants"
own "$ns_uid" "$dir/tenants"
put mcp_token "$ns_uid" "$(rand)"   # used only when a tenant turns the remote MCP door on
put ngrok_authtoken "$ns_uid" ""   # tunnel profile: paste the ngrok authtoken (docs/runbook.md)
put deployer_token "$ns_uid" "$(rand)"   # the deployer reads it as root with DAC_READ_SEARCH
put restic_password 0 "$(rand)"
put restic_repository 0 "/offsite/nightshift"
for f in chat_bot_token chat_app_token; do
	[ -e "$dir/$f" ] || echo "missing $dir/$f: paste the token, then chown $ns_uid and chmod 0400"
done
echo "Store restic_password in your password manager: without it the off-site copy is lost."
