#!/usr/bin/env bash
#
# The WebSocket half of the conformance machinery: README §6.4, asked of both
# servers through scripts/wsprobe, an RFC 6455 client that shares no code with
# either runtime.
#
# Sourced, not executed, like compare.sh beside it.

# ws_probe prints one conversation with a server: the handshake with the headers
# the probe reports, the frames with JSON parsed, and the Close.
#
# Normalised: the value of Connection is lowercased, a case-insensitive token;
# and the reason of a Close below 4000 that is not 1000 is dropped, because
# §6.4.9 fixes only its code and the text is each runtime's own diagnostic.
#
# The frames of channels are put in the order of their numbers, each channel's
# own order kept: calls that run at once may interleave in any way (README 6.5).
#
# With SERVICE=1 the details of an error are dropped too, for a failure the
# service chose, as check_service does over HTTP.
ws_probe() {
  local url="$1"; shift
  ./target/wsprobe "$@" "$url" 2>&1 \
    | jq -S --arg service "${SERVICE:-}" '
        if .handshake.headers.connection then .handshake.headers.connection |= ascii_downcase else . end
        | if (.close.code // 1000) as $c | $c != 1000 and $c < 4000 then del(.close.reason) else . end
        | .frames |= sort_by(.json.channel? // 0)
        | if $service != "" then del(.frames[].json.error.details, .frames[].json.error.message) else . end' \
    || echo "no document"
}

# check_ws holds both servers to one conversation: check_ws LABEL PATH EXPECT
# [wsprobe step...]. EXPECT is a jq condition on the document, because two
# runtimes that are wrong in the same way also agree.
check_ws() {
  local label="$1" path="$2" expect="$3"; shift 3
  local go_out rs_out
  go_out="$(ws_probe "${GO_URL}${path}" "$@")"
  rs_out="$(ws_probe "${RS_URL}${path}" "$@")"

  if [ "$go_out" != "$rs_out" ]; then
    echo "  DIFF  ${label}"
    diff <(echo "$rs_out") <(echo "$go_out") | sed 's/^/        /' || true
    failures=$((failures + 1))
  elif ! jq -e "$expect" <<<"$go_out" >/dev/null 2>&1; then
    echo "  WRONG ${label}: both agree, but not on ${expect}"
    jq . <<<"$go_out" || true
    failures=$((failures + 1))
  else
    echo "  ok    ${label}"
  fi
}
