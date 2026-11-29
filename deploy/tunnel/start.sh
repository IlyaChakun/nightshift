#!/bin/sh
# Starts the ngrok agent of the tunnel profile (decision 17): it forwards the tunnel URL to the
# remote MCP door, which nightshift serves on the door network only. The authtoken is read from the secret file here, so it
# is in no compose file, no `docker inspect` output and no command line.
set -eu
if [ -z "${NIGHTSHIFT_TUNNEL_URL:-}" ]; then
	echo "tunnel: set NIGHTSHIFT_TUNNEL_URL to https://<name>.ngrok-free.app" >&2
	exit 64
fi
NGROK_AUTHTOKEN=$(cat /run/secrets/ngrok_authtoken)
if [ -z "$NGROK_AUTHTOKEN" ]; then
	echo "tunnel: deploy/secrets/ngrok_authtoken is empty; paste the authtoken from the ngrok dashboard" >&2
	exit 64
fi
export NGROK_AUTHTOKEN
exec ngrok http "${NIGHTSHIFT_MCP_UPSTREAM:-nightshift-door:8765}" --url "$NIGHTSHIFT_TUNNEL_URL" --log stdout
