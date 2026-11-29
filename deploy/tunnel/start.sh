#!/bin/sh
# Starts the ngrok agent of the tunnel profile (decision 17): it forwards the tunnel URL to the
# remote MCP door, which nightshift serves on the door network only. The authtoken is read from the secret file here, so it
# is in no compose file, no `docker inspect` output and no command line.
#
# When an agent of the same ngrok account already serves the URL (another project or machine, or a
# stale session of this one), ngrok exits at once and a restart would only repeat it. The script says
# so plainly and retries after NIGHTSHIFT_TUNNEL_RETRY seconds (default 30), doubling up to an hour,
# instead of restart-looping. Any other failure exits, and Docker restarts it as before. ngrok's output
# passes through a FIFO to the container log; nothing is kept on disk.
set -eu
secret=${NIGHTSHIFT_TUNNEL_SECRET:-/run/secrets/ngrok_authtoken}
if [ -z "${NIGHTSHIFT_TUNNEL_URL:-}" ]; then
	echo "tunnel: set NIGHTSHIFT_TUNNEL_URL to your ngrok static domain, https://<name>.ngrok-free.app" >&2
	exit 64
fi
NGROK_AUTHTOKEN=$(cat "$secret")
if [ -z "$NGROK_AUTHTOKEN" ]; then
	echo "tunnel: the ngrok_authtoken secret is empty; paste the authtoken from the ngrok dashboard" >&2
	exit 64
fi
export NGROK_AUTHTOKEN
dir=${TMPDIR:-/tmp}
fifo=$dir/ngrok.out
busy=$dir/ngrok.busy
child=
reader=
stop() {
	if [ -n "$child" ]; then
		kill -TERM "$child" 2>/dev/null || true
		wait "$child" 2>/dev/null || true
	fi
	if [ -n "$reader" ]; then
		wait "$reader" 2>/dev/null || true
	fi
	exit 0
}
trap stop TERM INT
delay=${NIGHTSHIFT_TUNNEL_RETRY:-30}
while :; do
	rm -f "$fifo" "$busy"
	mkfifo "$fifo"
	while IFS= read -r line; do
		printf '%s\n' "$line"
		case $line in *ERR_NGROK_334* | *"already online"*) : >"$busy" ;; esac
	done <"$fifo" &
	reader=$!
	ngrok http "${NIGHTSHIFT_MCP_UPSTREAM:-nightshift-door:8765}" --url "$NIGHTSHIFT_TUNNEL_URL" --log stdout >"$fifo" 2>&1 &
	child=$!
	rc=0
	wait "$child" || rc=$?
	child=
	wait "$reader" || true # the reader ends at EOF, after ngrok's last line
	reader=
	if [ ! -e "$busy" ]; then
		exit "$rc"
	fi
	echo "tunnel: $NIGHTSHIFT_TUNNEL_URL is already online from another ngrok agent on this account (another project or machine, or a stale session). Stop that agent, or use another account or domain. Retrying in ${delay}s." >&2
	i=0
	while [ "$i" -lt "$delay" ]; do # one-second steps: a stop that lands just before `wait` still ends within a second
		sleep 1 &
		child=$!
		wait "$child" || true
		child=
		i=$((i + 1))
	done
	delay=$((delay * 2))
	if [ "$delay" -gt 3600 ]; then delay=3600; fi
done
