#!/bin/sh
# Starts the ngrok agent of the tunnel profile (decision 17): it forwards the tunnel URL to the
# remote MCP door, which nightshift serves on the door network only. The authtoken is read from the secret file here, so it
# is in no compose file, no `docker inspect` output and no command line.
#
# When another agent of the same ngrok account already serves the URL (another project or machine),
# ngrok exits at once and a restart would only repeat it. The script says so plainly and retries
# once every NIGHTSHIFT_TUNNEL_RETRY seconds instead of restart-looping. Any other failure exits, and
# Docker restarts it as before.
set -eu
secret=${NIGHTSHIFT_TUNNEL_SECRET:-/run/secrets/ngrok_authtoken}
if [ -z "${NIGHTSHIFT_TUNNEL_URL:-}" ]; then
	echo "tunnel: set NIGHTSHIFT_TUNNEL_URL to your ngrok static domain, https://<name>.ngrok-free.app" >&2
	exit 64
fi
NGROK_AUTHTOKEN=$(cat "$secret")
if [ -z "$NGROK_AUTHTOKEN" ]; then
	echo "tunnel: deploy/secrets/ngrok_authtoken is empty; paste the authtoken from the ngrok dashboard" >&2
	exit 64
fi
export NGROK_AUTHTOKEN
log=${TMPDIR:-/tmp}/ngrok.log
child=
tailer=
stop() {
	[ -n "$child" ] && kill -TERM "$child" 2>/dev/null
	[ -n "$tailer" ] && kill "$tailer" 2>/dev/null
	exit 0
}
trap stop TERM INT
while :; do
	: >"$log"
	tail -f "$log" &
	tailer=$!
	ngrok http "${NIGHTSHIFT_MCP_UPSTREAM:-nightshift-door:8765}" --url "$NIGHTSHIFT_TUNNEL_URL" --log stdout >>"$log" 2>&1 &
	child=$!
	rc=0
	wait "$child" || rc=$?
	child=
	sleep 1 # let tail print the last lines
	kill "$tailer" 2>/dev/null || true
	tailer=
	if ! grep -qE 'ERR_NGROK_334|already online' "$log"; then
		exit "$rc"
	fi
	retry=${NIGHTSHIFT_TUNNEL_RETRY:-3600}
	echo "tunnel: $NIGHTSHIFT_TUNNEL_URL is already online from another ngrok agent on this account (another project or machine). Stop that agent, or use another account or domain. Retrying in ${retry}s." >&2
	sleep "$retry" &
	child=$!
	wait "$child" || true
	child=
done
