#!/bin/sh
# Starts the UI server: puts the read API's token, from the ui_token secret, into a file that
# nginx includes, then runs nginx in the foreground. The token never reaches the browser.
set -eu
umask 077
token=$(cat /run/secrets/ui_token)
[ -n "$token" ] || { echo "ui: /run/secrets/ui_token is empty" >&2; exit 1; }
printf 'proxy_set_header Authorization "Bearer %s";\n' "$token" >/tmp/ui-token.conf
exec nginx -c /etc/ui/nginx.conf -g 'daemon off;'
