// Mirrors internal/protocol and internal/gamepad. Button order is part of the
// wire format and must match gamepad.Button in Go.
export const PROTOCOL_VERSION = 1;

export const BUTTONS = [
  "a",
  "b",
  "x",
  "y",
  "lb",
  "rb",
  "back",
  "start",
  "guide",
  "ls",
  "rs",
  "up",
  "down",
  "left",
  "right",
] as const;
export type ButtonName = (typeof BUTTONS)[number];

export function buttonBit(name: string): number {
  const i = BUTTONS.indexOf(name as ButtonName);
  return i < 0 ? 0 : 1 << i;
}

/** Full controller state. Axes are -32768..32767 (+Y is down); triggers 0..255. */
export interface PadState {
  buttons: number;
  lx: number;
  ly: number;
  rx: number;
  ry: number;
  lt: number;
  rt: number;
}

export const neutralState = (): PadState => ({
  buttons: 0,
  lx: 0,
  ly: 0,
  rx: 0,
  ry: 0,
  lt: 0,
  rt: 0,
});

export function statesEqual(a: PadState, b: PadState): boolean {
  return (
    a.buttons === b.buttons &&
    a.lx === b.lx &&
    a.ly === b.ly &&
    a.rx === b.rx &&
    a.ry === b.ry &&
    a.lt === b.lt &&
    a.rt === b.rt
  );
}

export const isNeutral = (s: PadState) => statesEqual(s, neutralState());

const FRAME_INPUT = 0x01;
export const INPUT_FRAME_SIZE = 18;

/** Encodes the binary input frame (see InputFrame in internal/protocol). */
export function encodeInput(seq: number, s: PadState): ArrayBuffer {
  const buf = new ArrayBuffer(INPUT_FRAME_SIZE);
  const v = new DataView(buf);
  v.setUint8(0, FRAME_INPUT);
  v.setUint16(2, seq & 0xffff, true);
  v.setUint32(4, s.buttons >>> 0, true);
  v.setInt16(8, s.lx, true);
  v.setInt16(10, s.ly, true);
  v.setInt16(12, s.rx, true);
  v.setInt16(14, s.ry, true);
  v.setUint8(16, s.lt);
  v.setUint8(17, s.rt);
  return buf;
}

export interface WelcomeMsg {
  type: "welcome";
  playerId: string;
  token: string;
  slot: number;
  name: string;
  resumed: boolean;
  layout: import("./layout").Layout;
  server: string;
}

export type ServerMsg =
  | WelcomeMsg
  | { type: "error"; code: string; message: string }
  | { type: "layout"; layout: import("./layout").Layout }
  | { type: "player"; slot: number; name: string }
  | { type: "kicked"; reason: string }
  | { type: "rumble"; strong: number; weak: number; ms: number }
  | { type: "pong"; t: number };

/** Per-slot accent colors, shared by phone and admin UI. */
export const SLOT_COLORS = [
  "#58a6ff",
  "#f85149",
  "#3fb950",
  "#d29922",
  "#bc8cff",
  "#ff7b72",
  "#39c5cf",
  "#f778ba",
];
export const slotColor = (slot: number) => SLOT_COLORS[(slot - 1) % SLOT_COLORS.length];
