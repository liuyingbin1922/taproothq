#!/bin/sh
# Run the SvelteKit Node SSR server alongside nginx in one supervised container.
# Previously `node build &` + `exec nginx` left nginx answering 502s for hours when
# Node crashed while Docker saw PID 1 (nginx) healthy. Now, if EITHER child dies,
# we stop the other and exit non-zero so Docker's restart policy recovers the pair.
set -eu

RESOLVER=$(awk '/^nameserver / { print $2; exit }' /etc/resolv.conf)
RESOLVER=${RESOLVER:-127.0.0.11}
mkdir -p /tmp/freehire-web "${HOME:-/tmp}"
sed "s/resolver 127\\.0\\.0\\.11 /resolver ${RESOLVER} /" /etc/nginx/http.d/default.conf > /tmp/freehire-web/default.conf

node build &
node_pid=$!
nginx -e stderr -g 'daemon off;' &
nginx_pid=$!

# True when process exists and is not a zombie (reaped or ready to reap).
is_alive() {
    line=$(cat "/proc/$1/stat" 2>/dev/null || true)
    [ -n "$line" ] || return 1
    rest=${line#*) }
    state=${rest%% *}
    [ -n "$state" ] && [ "$state" != "Z" ]
}

trap 'kill -TERM "$nginx_pid" "$node_pid" 2>/dev/null || true; exit 143' TERM INT

while is_alive "$node_pid" && is_alive "$nginx_pid"; do
    sleep 2 &
    sleep_pid=$!
    wait "$sleep_pid" 2>/dev/null || true
done

trap - TERM INT
if is_alive "$node_pid"; then
    echo "entrypoint: nginx exited first — stopping node so the container restarts" >&2
else
    echo "entrypoint: node build exited — stopping nginx so the container restarts" >&2
fi

kill -TERM "$nginx_pid" "$node_pid" 2>/dev/null || true
i=0
while [ "$i" -lt 15 ]; do
    if ! is_alive "$node_pid" && ! is_alive "$nginx_pid"; then
        break
    fi
    sleep 1
    i=$((i + 1))
done
kill -KILL "$nginx_pid" "$node_pid" 2>/dev/null || true
exit 1
