#!/usr/bin/env bash
#
# WebSocket channels, README §6.5: many calls over one socket, asked of both
# servers. Sourced, not executed, like websocket.sh beside it, whose check_ws and
# whose WATCH and IMPORT paths it uses.

# check_channels LABEL STATUSES EXPECT [wsprobe step...] holds both servers to
# one conversation on a connection of channels. The probe waits for that many
# statuses and then closes, because the connection outlives its calls.
#
# A call that ends in the moment it is opened may or may not have said that it was
# open, so a case that ends one from the client's side sleeps after its open.
check_channels() {
  local label="$1" statuses="$2" expect="$3"; shift 3
  check_ws "$label" /v1/channels "$expect" -subprotocol transcode.v1.channels.json \
    "$@" -wait-statuses "$statuses" -close 1000
}

open() { printf '{"channel":%d,"open":{"path":"%s"%s}}' "$1" "$2" "${3:-}"; }
on() { printf '{"channel":%d,%s}' "$1" "$2"; }

# ends is a jq condition: channel N ended with this code name and HTTP status,
# and with this reason when one is given.
ends() {
  printf '([.frames[].json | select(.channel == %d and .status)] | length == 1 and .[0].status.name == "%s"' "$1" "$2"
  if [ -n "${3:-}" ]; then printf ' and .[0].error.code == %d' "$3"; fi
  if [ -n "${4:-}" ]; then printf ' and .[0].error.details[0].reason == "%s"' "$4"; fi
  printf ')'
}

channels_conformance() {
  local nardis='"message":{"track":{"title":"Channel %s","duration":"1.5s"}}'
  # shellcheck disable=SC2059 # The format is ours.
  song() { on "$1" "$(printf "$nardis" "$2")"; }

  check_channels "one call" 1 "$(ends 1 OK) and .close.code == 1000 and .frames[0].json == {channel: 1, state: \"open\"}" -send "$(open 1 "$WATCH")"
  check_channels "three calls at once" 3 \
    "$(ends 1 OK) and $(ends 2 OK) and $(ends 3 OK) and ([.frames[].json | select(.channel == 2 and .message)] | .[0].message.trackCount == 2)" \
    -send "$(open 1 "$WATCH")" -send "$(open 2 "/v1/artists/coltrane/tracks:import")" -send "$(song 2 one)" \
    -send "$(open 3 "$WATCH")" -send "$(song 2 two)" -send "$(on 2 '"end":{}')"
  check_channels "end is answered with half_closed" 1 \
    "$(ends 1 OK) and ([.frames[].json | (.state // keys[1])] == [\"open\", \"half_closed\", \"message\", \"status\"])" \
    -send "$(open 1 "/v1/artists/coltrane/tracks:import")" -send "$(song 1 state)" -send "$(on 1 '"end":{}')"
  check_channels "one fails, the other goes on" 2 \
    "$(ends 1 UNAVAILABLE 503) and $(ends 2 OK)" \
    -send "$(open 1 "$WATCH?failAfter=1")" -send "$(open 2 "/v1/artists/coltrane/tracks:import")" -send "$(on 2 '"end":{}')"
  check_channels "cancel" 1 "$(ends 1 CANCELLED 499)" -send "$(open 1 "$IMPORT")" -sleep 200ms -send "$(on 1 '"cancel":{}')"
  check_channels "no credit until it is granted" 1 "$(ends 1 OK)" \
    -send "$(open 1 "$WATCH" ',"credit":0')" -send "$(on 1 '"credit":100')"
  check_channels "a deadline of its own" 2 "$(ends 1 DEADLINE_EXCEEDED 504) and $(ends 2 OK)" \
    -send "$(open 1 "$IMPORT" ',"metadata":{"grpc-timeout":"50m"}')" -send "$(open 2 "$WATCH")"
  check_channels "a late frame is ignored" 2 "$(ends 1 OK) and $(ends 3 OK)" \
    -send "$(open 1 "$WATCH")" -wait-statuses 1 -send "$(on 1 '"message":{}')" -send "$(on 1 '"cancel":{}')" -send "$(open 3 "$WATCH")"

  echo
  echo "websocket channels — a refused open ends only its channel"
  check_channels "no route matches" 2 "$(ends 1 NOT_FOUND 404) and $(ends 2 OK)" -send "$(open 1 /v1/nothing)" -send "$(open 2 "$WATCH")"
  check_channels "a unary method" 1 "$(ends 1 INVALID_ARGUMENT 400 WEBSOCKET_NOT_SUPPORTED)" -send "$(open 1 /v1/artists/miles)"
  check_channels "an unknown query parameter" 1 "$(ends 1 INVALID_ARGUMENT 400)" -send "$(open 1 "$WATCH?nope=1")"
  check_channels "a malformed open" 1 "$(ends 1 INVALID_ARGUMENT 400 MALFORMED_FRAME)" -send "$(on 1 '"open":{"path":7}')"
  check_channels "a key open does not have" 1 "$(ends 1 INVALID_ARGUMENT 400 MALFORMED_FRAME)" -send "$(open 1 "$WATCH" ',"x":1')"
  check_channels "metadata of the connection" 1 "$(ends 1 INVALID_ARGUMENT 400 METADATA_NOT_ALLOWED)" -send "$(open 1 "$WATCH" ',"metadata":{"Cookie":"a=b"}')"
  check_channels "a message after end" 1 "$(ends 1 INVALID_ARGUMENT 400)" -send "$(open 1 "$WATCH" ',"credit":0')" -sleep 200ms -send "$(on 1 '"end":{}')" -send "$(on 1 '"message":{}')"
  check_channels "a bad credit" 1 "$(ends 1 INVALID_ARGUMENT 400 MALFORMED_FRAME)" -send "$(open 1 "$IMPORT")" -sleep 200ms -send "$(on 1 '"credit":0')"

  echo
  echo "websocket channels — the connection"
  check_channels "a channel never opened" 1 '.close.code == 1002 and .frames == []' -send "$(on 1 '"message":{}')"
  check_channels "a number used twice" 2 ".close.code == 1002 and $(ends 5 OK)" -send "$(open 5 "$WATCH")" -wait-statuses 1 -send "$(open 5 "$WATCH")"
  check_channels "two keys beside the number" 1 '.close.code == 1002' -send '{"channel":1,"end":{},"cancel":{}}'
  check_channels "not a number" 1 '.close.code == 1002' -send '{"channel":"1","end":{}}'
  check_channels "not JSON" 1 '.close.code == 1002' -send 'hello'
  check_channels "a binary message" 1 '.close.code == 1003' -send-binary AAAA
  check_ws "without its subprotocol" /v1/channels "$(refused 400 SUBPROTOCOL_NOT_SUPPORTED)"
  check_ws "with another subprotocol" /v1/channels "$(refused 400 SUBPROTOCOL_NOT_SUPPORTED)" -subprotocol transcode.v1.json
  check_ws "a foreign origin on channels" /v1/channels "$(refused 403 ORIGIN_NOT_ALLOWED)" -subprotocol transcode.v1.channels.json -origin https://evil.example
  check_same "plain HTTP to the endpoint" __URL__/v1/channels
  check_same "a plain POST to the endpoint" -X POST -d '{}' __URL__/v1/channels
}
