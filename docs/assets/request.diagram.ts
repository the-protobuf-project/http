// A unary request in the Rust runtime: each phase in order, and the one way out
// for a failure of any of them.

import { box, boxWidth, type Hue, INK, line, MESSAGING, svg } from "./kit/diagram.ts";

const phases: Array<[name: string, note: string, hue: Hue]> = [
  ["request", "HTTP", INK],
  ["route", "and codec", INK],
  ["on_route", "middleware", INK],
  ["on_request", "middleware", INK],
  ["handler", "your gRPC", MESSAGING],
  ["on_response", "middleware", INK],
  ["response", "HTTP", INK],
];
/** The body is read on the way into this phase, not before. */
const bodyBefore = 3;

const gap = 30;
const y = 40;
const errorsY = 172;
let x = 20;
const at = phases.map(([name, note], i) => {
  if (i > 0) x += gap + (i === bodyBefore ? 34 : 0);
  const width = boxWidth(name, note);
  const place = { x, width, mid: x + width / 2 };
  x += width;
  return place;
});
const last = at.length - 1;

export default svg(
  x + 20,
  248,
  "A request passes routing, the middleware phases and the handler in order, and a failure in any of them leaves through one ErrorRenderer.",
  phases
    .map(([name, note, hue], i) => {
      const from = at[i - 1];
      const arrow = from ? line(from.x + from.width, y + 28, at[i].x - 2, y + 28, i === bodyBefore ? "body" : "") : "";
      const fails = i > 0 && i < last ? line(at[i].mid, y + 56, at[i].mid, errorsY - 2, "", { dash: true }) : "";
      return arrow + box(at[i].x, y, at[i].width, hue, name, note) + fails;
    })
    .join("") +
    box(at[1].x, errorsY, at[last].x + at[last].width - at[1].x, INK, "ErrorRenderer", "every failure, one error shape") +
    line(at[last].mid, errorsY, at[last].mid, y + 58),
);
