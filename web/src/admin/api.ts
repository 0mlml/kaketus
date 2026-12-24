import type { Layout } from "../lib/layout";

export interface Settings {
  activeLayout: string;
  joinLocked: boolean;
  maxPlayers: number;
  pin: string;
  joinUrl?: string;
}

export interface Profile {
  id: string;
  name: string;
  description: string;
  vendor: number;
  product: number;
  rumble: boolean;
}

export interface PlayerInfo {
  id: string;
  slot: number;
  name: string;
  connected: boolean;
  remote: string;
  transport: string;
  layout: string;
  layoutOverride: string;
  profile: string;
  device: string;
  deviceError?: string;
  joinedAt: string;
  state: {
    pressed: string[];
    lx: number;
    ly: number;
    rx: number;
    ry: number;
    lt: number;
    rt: number;
  };
}

export interface AdminState {
  version: string;
  driver: string;
  driverError: string;
  settings: Settings;
  pinned: { pin: boolean; maxPlayers: boolean; joinUrl: boolean };
  maxPlayersLimit: number;
  joinUrl: string;
  joinUrlWithPin: string;
  candidates: { interface: string; url: string }[] | null;
  secure: boolean;
  profiles: Profile[];
  bindings: { button: string[]; stick: string[] };
  players: PlayerInfo[];
  layouts: Layout[];
}

export class ApiError extends Error {
  constructor(
    public status: number,
    message: string,
  ) {
    super(message);
  }
}

async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
  const res = await fetch("/api/admin" + path, {
    method,
    headers: body === undefined ? {} : { "Content-Type": "application/json" },
    body: body === undefined ? undefined : JSON.stringify(body),
    credentials: "same-origin",
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new ApiError(res.status, data.error ?? res.statusText);
  return data as T;
}

export const api = {
  session: () =>
    request<{ authenticated: boolean; canLogin: boolean; reason: string }>("GET", "/session"),
  login: (password: string) => request("POST", "/login", { password }),
  logout: () => request("POST", "/logout"),
  state: () => request<AdminState>("GET", "/state"),
  settings: (patch: Partial<Settings>) => request<Settings>("PATCH", "/settings", patch),
  rotatePin: () => request<Settings>("POST", "/pin/rotate"),
  saveLayout: (l: Layout, isNew: boolean) =>
    isNew
      ? request<Layout>("POST", "/layouts", l)
      : request<Layout>("PUT", "/layouts/" + encodeURIComponent(l.id), l),
  deleteLayout: (id: string) => request("DELETE", "/layouts/" + encodeURIComponent(id)),
  patchPlayer: (id: string, patch: { name?: string; layout?: string; slot?: number }) =>
    request<PlayerInfo[]>("PATCH", "/players/" + id, patch),
  kick: (id: string) => request<PlayerInfo[]>("POST", `/players/${id}/kick`),
  kickAll: () => request<PlayerInfo[]>("POST", "/players/kick-all"),
  reorder: () => request<PlayerInfo[]>("POST", "/players/reorder"),
};

/** Streams player updates; reconnects automatically. Returns a stop function. */
export function watchPlayers(
  onPlayers: (p: PlayerInfo[]) => void,
  onStatus: (ok: boolean) => void,
) {
  let ws: WebSocket | null = null;
  let stopped = false;
  let timer: number | undefined;
  const open = () => {
    const proto = location.protocol === "https:" ? "wss:" : "ws:";
    ws = new WebSocket(`${proto}//${location.host}/api/admin/events`);
    ws.onopen = () => onStatus(true);
    ws.onmessage = (ev) => {
      const m = JSON.parse(ev.data);
      if (m.type === "players") onPlayers(m.players);
    };
    ws.onclose = () => {
      onStatus(false);
      if (!stopped) timer = window.setTimeout(open, 1500);
    };
  };
  open();
  return () => {
    stopped = true;
    clearTimeout(timer);
    ws?.close();
  };
}
