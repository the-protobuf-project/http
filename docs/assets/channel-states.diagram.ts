// The states a client keeps for one channel. The main row is the usual way
// through; cancel is the branch under it.

import { box, boxWidth, INK, line, svg, text } from "./kit/diagram.ts";

const states: Array<[name: string, into: string, gap: number]> = [
  ["connecting", "open", 60],
  ["open", "state: open", 108],
  ["ending", "end", 56],
  ["half closed", "state: half_closed", 154],
  ["closed", "status", 76],
];

const y = 40;
const height = 48;
const mid = y + height / 2;
const cancelY = 128;
let x = 20;
const at = states.map(([name, , gap]) => {
  x += gap;
  const width = boxWidth(name);
  const place = { x, width };
  x += width;
  return place;
});
const open = at[1];
const closed = at[at.length - 1];
const cancelWidth = boxWidth("cancelling");
const cancelX = at[3].x;

export default svg(
  x + 20,
  236,
  "The states of a channel: connecting, open, ending, half closed and closed, with cancelling as a branch from open.",
  states
    .map(([name, into, gap], i) => {
      const box_ = box(at[i].x, y, at[i].width, INK, name, "", height);
      return line(at[i].x - gap, mid, at[i].x - 2, mid, into) + box_;
    })
    .join("") +
    line(open.x + open.width / 2, y + height, open.x + open.width / 2, cancelY + height / 2 + 0.8).replace(/ marker-end="[^"]*"/, "") +
    line(open.x + open.width / 2, cancelY + height / 2, cancelX - 2, cancelY + height / 2, "cancel") +
    box(cancelX, cancelY, cancelWidth, INK, "cancelling", "", height) +
    line(cancelX + cancelWidth, cancelY + height / 2, closed.x + closed.width / 2, cancelY + height / 2, "status").replace(/ marker-end="[^"]*"/, "") +
    line(closed.x + closed.width / 2, cancelY + height / 2, closed.x + closed.width / 2, y + height + 2) +
    text((x + 20) / 2, 218, "A status, or the end of the connection, closes a channel from any state."),
);
