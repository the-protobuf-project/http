// The hero: annotated protos go through kiln into protoc-gen-transcode, which
// writes one route table for Go and one for Rust; each runtime serves it as REST
// and WebSocket.

import { box, boxWidth, INK, line, MESSAGING, SOURCE, svg, zone } from "./kit/diagram.ts";

const proto: [string, string] = [".proto", "google.api.http rules"];
const kiln: [string, string] = ["kiln", "API graph and facts"];
const plugin: [string, string] = ["protoc-gen-transcode", "compiles the routes"];
const runtimes: Array<[name: string, note: string]> = [
  ["runtime-go/transcode", "an http.Handler"],
  ["runtime-rs/transcode", "a tower Service"],
];
const surfaces: Array<[name: string, note: string]> = [
  ["HTTP/JSON", "REST, streaming"],
  ["WebSocket", "calls and channels"],
];

const gap = 34;
const w1 = boxWidth(...proto);
const w2 = boxWidth(...kiln);
const w3 = boxWidth(...plugin);
const w4 = Math.max(...runtimes.map(([n, o]) => boxWidth(n, o)));
const w5 = Math.max(...surfaces.map(([n, o]) => boxWidth(n, o)));
const x1 = 20;
const x2 = x1 + w1 + gap + 14;
const x3 = x2 + w2 + gap;
const x4 = x3 + w3 + gap + 28;
const x5 = x4 + w4 + gap + 28;
const width = x5 + w5 + 20;

const mid = 128;
const rows = [mid - 44, mid + 44];

export default svg(
  width,
  240,
  "Annotated protos go through kiln into protoc-gen-transcode, and each runtime serves the routes it writes as REST and WebSocket.",
  zone(x2 - 14, mid - 62, w2 + gap + w3 + 28, 110, "build time") +
    box(x1, mid - 28, w1, SOURCE, ...proto) +
    line(x1 + w1, mid, x2 - 2, mid) +
    box(x2, mid - 28, w2, INK, ...kiln) +
    line(x2 + w2, mid, x3 - 2, mid) +
    box(x3, mid - 28, w3, MESSAGING, ...plugin) +
    runtimes
      .map(
        ([name, note], i) =>
          line(x3 + w3, mid, x4 - 2, rows[i]) + box(x4, rows[i] - 28, w4, MESSAGING, name, note),
      )
      .join("") +
    surfaces.map(([name, note], i) => box(x5, rows[i] - 28, w5, INK, name, note)).join("") +
    rows.map((from) => rows.map((to) => line(x4 + w4, from, x5 - 2, to)).join("")).join(""),
);
