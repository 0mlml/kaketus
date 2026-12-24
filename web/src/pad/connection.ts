import type { Layout } from "../lib/layout";
import {
  PROTOCOL_VERSION,
  encodeInput,
  isNeutral,
  neutralState,
  type PadState,
  type ServerMsg,
} from "../lib/protocol";

export type Status =
  | { kind: "idle" }
  | { kind: "connecting"; attempt: number }
  | { kind: "joined" }
  | { kind: "refused"; code: string; message: string }
  | { kind: "kicked"; reason: string };

export interface Callbacks {
  status(s: Status): void;
  welcome(info: {
    playerId: string;
    slot: number;
    name: string;
    resumed: boolean;
    server: string;
  }): void;
  layout(l: Layout): void;
  player(slot: number, name: string): void;
  rumble(strong: number, weak: number, ms: number): void;
  rtt(ms: number): void;
}

const TOKEN_KEY = "kaketus.token";
const KEEPALIVE_MS = 50; // resend held input at 20 Hz
const PING_MS = 2000;

/**
 * The WebSocket endpoint. Defaults to /ws on the page's own origin; a `ws`
 * query parameter can point elsewhere (reserved for relay setups).
 */
export function endpoint(): string {
  const override = new URLSearchParams(location.search).get("ws");
  if (override) return override;
  const proto = location.protocol === "https:" ? "wss:" : "ws:";
  return `${proto}//${location.host}/ws`;
}

export class PadConnection {
  private ws: WebSocket | null = null;
  private seq = 0;
  private state: PadState = neutralState();
  private keepalive: number | undefined;
  private pinger: number | undefined;
  private retry: number | undefined;
  private attempt = 0;
  private stopped = true;
  private joined = false;

  constructor(
    private cb: Callbacks,
    private creds: { pin: string; name: string },
  ) {}

  static hasToken() {
    return !!localStorage.getItem(TOKEN_KEY);
  }

  static forget() {
    localStorage.removeItem(TOKEN_KEY);
  }

  setCreds(c: { pin: string; name: string }) {
    this.creds = c;
  }

  start() {
    this.stopped = false;
    this.attempt = 0;
    this.open();
  }

  stop() {
    this.stopped = true;
    clearTimeout(this.retry);
    this.teardown();
    this.cb.status({ kind: "idle" });
  }

  /** Reconnect now if we are waiting to retry (e.g. page became visible). */
  nudge() {
    if (this.stopped || (this.ws && this.ws.readyState <= WebSocket.OPEN)) return;
    clearTimeout(this.retry);
    this.open();
  }

  private open() {
    this.teardown();
    this.cb.status({ kind: "connecting", attempt: this.attempt });
    const ws = new WebSocket(endpoint());
    ws.binaryType = "arraybuffer";
    this.ws = ws;
    ws.onopen = () => {
      ws.send(
        JSON.stringify({
          type: "hello",
          v: PROTOCOL_VERSION,
          pin: this.creds.pin,
          name: this.creds.name,
          token: localStorage.getItem(TOKEN_KEY) ?? undefined,
        }),
      );
    };
    ws.onmessage = (ev) => {
      if (typeof ev.data === "string") this.handle(JSON.parse(ev.data) as ServerMsg);
    };
    ws.onclose = () => {
      if (this.ws !== ws) return;
      this.teardown();
      if (this.stopped) return;
      this.attempt++;
      const delay = Math.min(5000, 300 * 2 ** Math.min(this.attempt, 5));
      this.cb.status({ kind: "connecting", attempt: this.attempt });
      this.retry = window.setTimeout(() => this.open(), delay);
    };
  }

  private teardown() {
    clearInterval(this.keepalive);
    clearInterval(this.pinger);
    this.keepalive = this.pinger = undefined;
    this.joined = false;
    if (this.ws) {
      const ws = this.ws;
      this.ws = null;
      ws.onclose = ws.onmessage = ws.onopen = null;
      if (ws.readyState <= WebSocket.OPEN) ws.close();
    }
  }

  private handle(m: ServerMsg) {
    switch (m.type) {
      case "welcome":
        localStorage.setItem(TOKEN_KEY, m.token);
        this.joined = true;
        this.attempt = 0;
        this.seq = 0;
        this.cb.welcome(m);
        this.cb.layout(m.layout);
        this.cb.status({ kind: "joined" });
        this.pinger = window.setInterval(() => this.ping(), PING_MS);
        this.ping();
        this.setState(this.state); // resend anything still held, restart keepalive
        break;
      case "error":
        this.stopped = true;
        if (m.code === "bad_pin") PadConnection.forget();
        this.teardown();
        this.cb.status({ kind: "refused", code: m.code, message: m.message });
        break;
      case "kicked":
        this.stopped = true;
        PadConnection.forget();
        this.teardown();
        this.cb.status({ kind: "kicked", reason: m.reason });
        break;
      case "layout":
        this.cb.layout(m.layout);
        break;
      case "player":
        this.cb.player(m.slot, m.name);
        break;
      case "rumble":
        this.cb.rumble(m.strong, m.weak, m.ms);
        break;
      case "pong":
        this.cb.rtt(performance.now() - m.t);
        break;
    }
  }

  private ping() {
    this.ws?.send(JSON.stringify({ type: "ping", t: performance.now() }));
  }

  rename(name: string) {
    this.creds.name = name;
    if (this.joined) this.ws?.send(JSON.stringify({ type: "rename", name }));
  }

  /** Sends the full controller state now and keeps resending while held. */
  setState(s: PadState) {
    this.state = s;
    this.send();
    if (isNeutral(s)) {
      clearInterval(this.keepalive);
      this.keepalive = undefined;
    } else if (this.keepalive === undefined) {
      this.keepalive = window.setInterval(() => this.send(), KEEPALIVE_MS);
    }
  }

  private send() {
    if (!this.joined || this.ws?.readyState !== WebSocket.OPEN) return;
    this.seq = (this.seq + 1) & 0xffff;
    this.ws.send(encodeInput(this.seq, this.state));
  }
}
