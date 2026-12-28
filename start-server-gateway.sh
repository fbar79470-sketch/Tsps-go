#!/bin/sh
# Start osrs-go-server + the Java runelite-gateway with envs set.
#
# Defaults match Tyler's VM setup: the gateway owns 43594 (the port a
# direct RuneLite client uses for JS5/game — custom-server mode has no
# RSProx redirect), osrs-go-server serves WebSocket/HTTP on 43596, and the
# gateway bridges to it. Override any value via the environment, e.g.
#   PUBLIC_HOST=192.168.1.20 ./start-server-gateway.sh
#
# Server binary: ./tsps-server in this directory (build it with
#   go build -o tsps-server ./cmd/server
# or set SERVER_BIN; if the binary is missing and `go` is on PATH the
# script falls back to `go run ./cmd/server`).
# Gateway binary: GATEWAY_BIN, default ~/gateway/tsps-gateway/bin/tsps-gateway
# (the runelite-gateway distribution from the TSPS repo).
#
# Logs: server.log / gateway.log in this directory (tail -f them).
# Re-running is safe: already-running processes are left alone.
# Stop with: kill $(cat server.pid gateway.pid)
set -eu

cd "$(dirname "$0")"

PUBLIC_HOST="${PUBLIC_HOST:-192.168.161.128}"
SERVER_PORT="${SERVER_PORT:-43596}"
GATEWAY_PORT="${GATEWAY_PORT:-43594}"
GATEWAY_BIND_HOST="${GATEWAY_BIND_HOST:-0.0.0.0}"
JAVA_OPTS="${JAVA_OPTS:--Xmx512m}"
SERVER_BIN="${SERVER_BIN:-./tsps-server}"
GATEWAY_BIN="${GATEWAY_BIN:-$HOME/gateway/tsps-gateway/bin/tsps-gateway}"
# The gateway resolves server/target.txt, .env and its RSA key relative
# to its working directory, so it must start from its root (the folder
# holding server/ and tsps-gateway/), not from this repo.
GATEWAY_ROOT="${GATEWAY_ROOT:-$HOME/gateway}"
MODULUS="${MODULUS:-ae939b879152573b6ad47e859c9904694c6b545717994833d705409d0ac6369a6ce080eeafa7976a1c9c01157e2810317f233575187ae03c2addc6cb8e8bd9741e9baafa05c0393b702a8c5c8e7f78e4d2b2ee921e8f9519f7bda929bcd669f7eed768d46bac5ef565398c1dcf538f99bb8d7f9a2ac4d06477caafc5dca159fd}"

running() {
	# $1 = pidfile; true if it names a live process.
	[ -f "$1" ] && kill -0 "$(cat "$1")" 2>/dev/null
}

wait_listen() {
	# $1 = port, $2 = name; wait up to ~120s for the port to listen.
	i=0
	while [ "$i" -lt 120 ]; do
		if command -v ss >/dev/null 2>&1; then
			ss -tln 2>/dev/null | grep -q ":$1 " && return 0
		elif command -v netstat >/dev/null 2>&1; then
			netstat -tln 2>/dev/null | grep -q ":$1 " && return 0
		else
			return 0 # no ss/netstat: assume it came up
		fi
		i=$((i + 1))
		sleep 1
	done
	echo "warning: $2 not listening on $1 after 120s (check its log)" >&2
	return 0
}

# --- osrs-go-server server -------------------------------------------------
if running server.pid; then
	echo "osrs-go-server already running (pid $(cat server.pid))"
else
	if [ -x "$SERVER_BIN" ]; then
		PUBLIC_HOST="$PUBLIC_HOST" WEBSOCKET_PORT="$SERVER_PORT" \
			setsid "$SERVER_BIN" >server.log 2>&1 </dev/null &
	else
		echo "no $SERVER_BIN; falling back to go run ./cmd/server" >&2
		PUBLIC_HOST="$PUBLIC_HOST" WEBSOCKET_PORT="$SERVER_PORT" \
			setsid go run ./cmd/server >server.log 2>&1 </dev/null &
	fi
	echo $! >server.pid
	echo "osrs-go-server starting (pid $(cat server.pid), port $SERVER_PORT, log server.log)"
fi
wait_listen "$SERVER_PORT" osrs-go-server

# --- runelite-gateway ----------------------------------------------
if running gateway.pid; then
	echo "gateway already running (pid $(cat gateway.pid))"
elif [ -x "$GATEWAY_BIN" ]; then
	ROOT_DIR="$(pwd)"
	(
		cd "$GATEWAY_ROOT"
		GATEWAY_PORT="$GATEWAY_PORT" WEBSOCKET_PORT="$SERVER_PORT" \
			PUBLIC_HOST="$PUBLIC_HOST" GATEWAY_BIND_HOST="$GATEWAY_BIND_HOST" \
			JAVA_OPTS="$JAVA_OPTS" \
			setsid "$GATEWAY_BIN" >"$ROOT_DIR/gateway.log" 2>&1 </dev/null &
		echo $! >"$ROOT_DIR/gateway.pid"
	)
	echo "gateway starting (pid $(cat gateway.pid), port $GATEWAY_PORT, log gateway.log)"
else
	echo "gateway binary not found/executable: $GATEWAY_BIN" >&2
	echo "set GATEWAY_BIN to the runelite-gateway launcher and re-run" >&2
	exit 1
fi
wait_listen "$GATEWAY_PORT" gateway

echo
echo "jav_config: http://$PUBLIC_HOST:$SERVER_PORT/gateway/jav_config.ws"
echo
echo "custom-server.properties (put in /sdcard/Android/data/net.runelite.mp/files/):"
echo "jav_config = http://$PUBLIC_HOST:$SERVER_PORT/gateway/jav_config.ws"
echo "modulus    = $MODULUS"
