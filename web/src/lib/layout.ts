// Mirrors internal/layout. Coordinates: x/y are the control center as a
// fraction of the area's width/height; w/h are fractions of the area's
// shorter side.

export type ControlType = "button" | "stick" | "dpad";

export interface Control {
  id: string;
  type: ControlType;
  binding: string;
  label?: string;
  x: number;
  y: number;
  w: number;
  h: number;
  shape?: "circle" | "rounded" | "pill";
  color?: string;
  stickMode?: "fixed" | "floating";
  deadzone?: number;
}

export interface Layout {
  id: string;
  name: string;
  description?: string;
  version: number;
  profile: string;
  orientation: "landscape" | "portrait" | "any";
  allowCustomization: boolean;
  controls: Control[];
  builtin?: boolean;
  updatedAt?: string;
}

export interface Rect {
  left: number;
  top: number;
  width: number;
  height: number;
}

export function controlRect(c: Control, areaW: number, areaH: number): Rect {
  const m = Math.min(areaW, areaH);
  const width = c.w * m;
  const height = c.h * m;
  return { left: c.x * areaW - width / 2, top: c.y * areaH - height / 2, width, height };
}

/** A player's personal tweaks to one control. */
export interface ControlOverride {
  x?: number;
  y?: number;
  w?: number;
  h?: number;
  hidden?: boolean;
}
export type Overrides = Record<string, ControlOverride>;

const customKey = (l: Layout) => `kaketus.custom.${l.id}@${l.version}`;

export function loadOverrides(l: Layout): Overrides {
  try {
    return JSON.parse(localStorage.getItem(customKey(l)) ?? "{}") as Overrides;
  } catch {
    return {};
  }
}

export function saveOverrides(l: Layout, o: Overrides) {
  if (Object.keys(o).length === 0) localStorage.removeItem(customKey(l));
  else localStorage.setItem(customKey(l), JSON.stringify(o));
}

/** Whether the player had customized an older version of this layout. */
export function hadOlderOverrides(l: Layout): boolean {
  for (let v = l.version - 1; v >= Math.max(1, l.version - 20); v--) {
    if (localStorage.getItem(`kaketus.custom.${l.id}@${v}`)) return true;
  }
  return false;
}

export function clearOlderOverrides(l: Layout) {
  const prefix = `kaketus.custom.${l.id}@`;
  for (let i = localStorage.length - 1; i >= 0; i--) {
    const k = localStorage.key(i);
    if (k?.startsWith(prefix) && k !== customKey(l)) localStorage.removeItem(k);
  }
}

/** Applies overrides; hidden controls are dropped. */
export function applyOverrides(controls: Control[], o: Overrides): Control[] {
  const out: Control[] = [];
  for (const c of controls) {
    const ov = o[c.id];
    if (ov?.hidden) continue;
    out.push(ov ? { ...c, ...pick(ov) } : c);
  }
  return out;
}

function pick(o: ControlOverride): Partial<Control> {
  const p: Partial<Control> = {};
  if (o.x !== undefined) p.x = o.x;
  if (o.y !== undefined) p.y = o.y;
  if (o.w !== undefined) p.w = o.w;
  if (o.h !== undefined) p.h = o.h;
  return p;
}

export const clamp = (v: number, lo: number, hi: number) => Math.min(hi, Math.max(lo, v));
export const round3 = (v: number) => Math.round(v * 1000) / 1000;

export const BINDING_LABELS: Record<string, string> = {
  a: "A",
  b: "B",
  x: "X",
  y: "Y",
  lb: "LB",
  rb: "RB",
  lt: "LT",
  rt: "RT",
  back: "Back",
  start: "Start",
  guide: "Guide",
  ls: "L3",
  rs: "R3",
  up: "↑",
  down: "↓",
  left: "←",
  right: "→",
  lstick: "Left stick",
  rstick: "Right stick",
  dpad: "D-pad",
};

export const defaultLabel = (c: Control) =>
  c.label || (c.type === "button" ? (BINDING_LABELS[c.binding] ?? c.binding) : "");
