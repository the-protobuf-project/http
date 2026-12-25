#!/usr/bin/env bash
#
# Runs one load against one server and prints its line of JSON.
#
#   bench/run.sh SERVER SCENARIO CONNS [CALLS] [load flags...]
#
# SERVER is go-gateway, go-channels, go-gorilla, rust-gateway, rust-channels or
# rust-tungstenite, or for http go-nethttp or rust-hyper; SCENARIO is echo, feed or
# http. THREADS (4) is what the server may
# use, EVERY (1000) the milliseconds between the messages of the feed.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."
server=$1 scenario=$2 conns=$3 calls=${4:-1}
shift $(($# < 4 ? $# : 4))
threads=${THREADS:-4} every=${EVERY:-1000} port=${PORT:-9100}
# The load has 24,000 local ports for each port of the server.
ports=$((conns / 12000 + 1))
ulimit -n "$(ulimit -Hn)" 2>/dev/null || true

case $server in
  go-*) mode=gateway; case $server in go-gorilla | go-nethttp) mode=gorilla ;; esac
    GOMAXPROCS=$threads "${GO_SERVER:-target/bench-go}" -mode "$mode" -port "$port" -ports "$ports" -broadcast "${every}ms" & ;;
  rust-*) mode=gateway; [ "$server" = rust-tungstenite ] && mode=plain; [ "$server" = rust-hyper ] && mode=hyper
    "${RUST_SERVER:-target/bench-rust/release/transcode-bench}" "$mode" "$port" "$ports" "$every" "$threads" & ;;
  *) echo "unknown server: $server" >&2; exit 2 ;;
esac
pid=$!
trap 'kill "$pid" 2>/dev/null || true; wait "$pid" 2>/dev/null || true' EXIT
sleep 1
case $server in
  *-channels) wire=channels ;;
  *-gateway) wire=gateway ;;
  *) wire=plain ;;
esac
target/bench-load -pid "$pid" -port "$port" -ports "$ports" -wire "$wire" -scenario "$scenario" \
  -conns "$conns" -calls "$calls" "$@" | sed "s/^{/{\"server\":\"$server\",/"
