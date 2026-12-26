// The architecture: the plugin turns kiln's API graph into one model, and every
// target renders that model. The OpenAPI target is planned.

import { box, boxWidth, type Hue, INK, line, MESSAGING, SOURCE, svg } from "./kit/diagram.ts";

const sources: Array<[name: string, note: string]> = [
  [".proto", "your API"],
  ["buf.yaml", "its module"],
];
const kiln: [string, string] = ["kiln", "API graph, facts"];
const plugin: [string, string] = ["protoc-gen-transcode", "checks and compiles"];
const model: [string, string] = ["Service IR", "one model"];
const targets: Array<[name: string, note: string, hue: Hue, built: boolean]> = [
  ["runtime-rs/transcode", "the rust target", MESSAGING, true],
  ["runtime-go/transcode", "the go target", MESSAGING, true],
  ["openapi.yaml", "openapi, not built yet", INK, false],
];

const gap = 48;
const w1 = Math.max(...sources.map(([n, o]) => boxWidth(n, o)));
const w2 = boxWidth(...kiln);
const w3 = boxWidth(...plugin);
const w4 = boxWidth(...model);
const w5 = Math.max(...targets.map(([n, o]) => boxWidth(n, o)));
const x1 = 20;
const x2 = x1 + w1 + gap;
const x3 = x2 + w2 + gap;
const x4 = x3 + w3 + gap;
const x5 = x4 + w4 + gap;

const mid = 128;
const sourceY = [mid - 40, mid + 40];
const targetY = [mid - 80, mid, mid + 80];

export default svg(
  x5 + w5 + 20,
  256,
  "The plugin turns kiln's API graph into one model, and every target renders that model.",
  sources
    .map(
      ([name, note], i) =>
        box(x1, sourceY[i] - 28, w1, SOURCE, name, note) + line(x1 + w1, sourceY[i], x2 - 2, mid),
    )
    .join("") +
    box(x2, mid - 28, w2, INK, ...kiln) +
    line(x2 + w2, mid, x3 - 2, mid) +
    box(x3, mid - 28, w3, MESSAGING, ...plugin) +
    line(x3 + w3, mid, x4 - 2, mid) +
    box(x4, mid - 28, w4, INK, ...model) +
    targets
      .map(
        ([name, note, hue, built], i) =>
          line(x4 + w4, mid, x5 - 2, targetY[i], "", { dash: !built }) +
          box(x5, targetY[i] - 28, w5, hue, name, note),
      )
      .join(""),
);
