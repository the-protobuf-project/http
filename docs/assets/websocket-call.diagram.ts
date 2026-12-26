// A bidirectional call over WebSocket, top to bottom: what can fail before the 101
// keeps its HTTP status, and what fails after it is a status frame.

import { line, svg, text, zone } from "./kit/diagram.ts";

const laneWidth = 190;
const lanes = { client: 20, gateway: 420, handler: 820 };
const height = 560;

const call = (y: number, label: string): string =>
  line(lanes.client + laneWidth, y, lanes.gateway - 2, y, label);
const reply = (y: number, label: string, dash = false): string =>
  line(lanes.gateway, y, lanes.client + laneWidth + 2, y, label, { dash });
const down = (y: number, label: string): string =>
  line(lanes.gateway + laneWidth, y, lanes.handler - 2, y, label);
const up = (y: number, label: string): string =>
  line(lanes.handler, y, lanes.gateway + laneWidth + 2, y, label);
const inGateway = (y: number, value: string): string => text(lanes.gateway + laneWidth / 2, y, value);

export default svg(
  lanes.handler + laneWidth + 20,
  height + 40,
  "A WebSocket call: checks before the 101 fail with an HTTP status, and after it the call ends with a status frame.",
  zone(lanes.client, 20, laneWidth, height, "client") +
    zone(lanes.gateway, 20, laneWidth, height, "gateway") +
    zone(lanes.handler, 20, laneWidth, height, "handler") +
    call(84, "GET, Upgrade: websocket") +
    inGateway(114, "route, origin, subprotocol,") +
    inGateway(132, "URL, middleware") +
    reply(162, "a check fails: HTTP error", true) +
    reply(212, "101 Switching Protocols") +
    down(212, "start") +
    call(276, "message") +
    down(276, "request") +
    inGateway(304, "either side, in any order,") +
    inGateway(322, "as often as needed") +
    reply(346, "message") +
    up(346, "response") +
    call(410, "end") +
    down(410, "end of requests") +
    reply(474, "status") +
    up(474, "gRPC status") +
    reply(528, "Close"),
);
