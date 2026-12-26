// The mark: one yellow pill (the gRPC service) goes through one ink pill
// (protoc-gen-transcode) and fans out as three blue pills (HTTP, WebSocket,
// GraphQL). All three are blue: they are one pillar, Messaging.
import { bar, INK, logo, MESSAGING, SOURCE } from "./kit/diagram.ts";

const fan = (x: number): string =>
  ([0, -45, 45] as const).map((angle) => bar(x, 113, 70, 30, MESSAGING, angle)).join("");

export default logo("transcode", bar(17, 113, 70, 30, SOURCE) + bar(100, 113, 56, 30, INK) + fan(169));
