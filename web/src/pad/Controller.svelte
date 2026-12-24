<script lang="ts">
  import ControlView from "../lib/ControlView.svelte";
  import { clamp, controlRect, type Control } from "../lib/layout";
  import { buttonBit, neutralState, statesEqual, type PadState } from "../lib/protocol";

  interface Props {
    controls: Control[];
    haptics: boolean;
    onstate: (s: PadState) => void;
  }
  let { controls, haptics, onstate }: Props = $props();

  let area: HTMLDivElement;
  let W = $state(0);
  let H = $state(0);

  type Track =
    | { kind: "button"; id: string | null }
    | { kind: "stick"; id: string; ox: number; oy: number; x: number; y: number }
    | { kind: "dpad"; id: string; x: number; y: number };

  const tracks = new Map<number, Track>();
  // Render state, recomputed from tracks.
  let pressed = $state<Record<string, boolean>>({});
  let knobs = $state<Record<string, { x: number; y: number }>>({});
  let origins = $state<Record<string, { x: number; y: number }>>({});
  let dpadDirs = $state<
    Record<string, { up: boolean; down: boolean; left: boolean; right: boolean }>
  >({});
  let last = neutralState();

  const byId = $derived(new Map(controls.map((c) => [c.id, c])));

  // Controls changed (layout update or customization): drop all touches.
  $effect(() => {
    void controls;
    tracks.clear();
    recompute();
  });

  function rectOf(c: Control) {
    const r = controlRect(c, W, H);
    const box = area.getBoundingClientRect();
    return { ...r, left: r.left + box.left, top: r.top + box.top };
  }

  function hit(x: number, y: number): Control | null {
    const el = document.elementFromPoint(x, y)?.closest<HTMLElement>("[data-ctl]");
    return (el && byId.get(el.dataset.ctl!)) || null;
  }

  function down(e: PointerEvent) {
    e.preventDefault();
    area.setPointerCapture(e.pointerId);
    const c = hit(e.clientX, e.clientY);
    if (c?.type === "stick") {
      const r = rectOf(c);
      const floating = c.stickMode === "floating";
      tracks.set(e.pointerId, {
        kind: "stick",
        id: c.id,
        ox: floating ? e.clientX : r.left + r.width / 2,
        oy: floating ? e.clientY : r.top + r.height / 2,
        x: e.clientX,
        y: e.clientY,
      });
    } else if (c?.type === "dpad") {
      tracks.set(e.pointerId, { kind: "dpad", id: c.id, x: e.clientX, y: e.clientY });
    } else {
      tracks.set(e.pointerId, { kind: "button", id: c?.id ?? null });
    }
    recompute();
  }

  function move(e: PointerEvent) {
    const t = tracks.get(e.pointerId);
    if (!t) return;
    // Coalesced events give smoother sticks on fast-moving fingers.
    const ev = e.getCoalescedEvents?.().at(-1) ?? e;
    if (t.kind === "button") {
      // Let fingers roll from one button onto the next.
      const c = hit(ev.clientX, ev.clientY);
      const id = c?.type === "button" ? c.id : null;
      if (id === t.id) return;
      t.id = id;
    } else {
      t.x = ev.clientX;
      t.y = ev.clientY;
    }
    recompute();
  }

  function up(e: PointerEvent) {
    if (tracks.delete(e.pointerId)) recompute();
  }

  function stickVector(c: Control, dx: number, dy: number, radius: number) {
    let x = dx / radius;
    let y = dy / radius;
    const len = Math.hypot(x, y);
    if (len > 1) {
      x /= len;
      y /= len;
    }
    const dz = c.deadzone ?? 0.1;
    const l = Math.min(1, len);
    if (l < dz) return { x: 0, y: 0, raw: { x, y } };
    // Rescale so output starts at 0 just outside the deadzone.
    const k = (l - dz) / (1 - dz) / (l || 1);
    return { x: x * k, y: y * k, raw: { x, y } };
  }

  function recompute() {
    const s = neutralState();
    const nPressed: Record<string, boolean> = {};
    const nKnobs: Record<string, { x: number; y: number }> = {};
    const nOrigins: Record<string, { x: number; y: number }> = {};
    const nDirs: typeof dpadDirs = {};
    let stick = { lx: 0, ly: 0, rx: 0, ry: 0 };

    const applyVec = (binding: string, x: number, y: number) => {
      if (binding === "lstick") {
        stick.lx += x;
        stick.ly += y;
      } else if (binding === "rstick") {
        stick.rx += x;
        stick.ry += y;
      } else if (binding === "dpad") {
        if (y < -0.5) s.buttons |= buttonBit("up");
        if (y > 0.5) s.buttons |= buttonBit("down");
        if (x < -0.5) s.buttons |= buttonBit("left");
        if (x > 0.5) s.buttons |= buttonBit("right");
      }
    };

    for (const t of tracks.values()) {
      const c = t.id ? byId.get(t.id) : undefined;
      if (!c) continue;
      if (t.kind === "button") {
        nPressed[c.id] = true;
        if (c.binding === "lt") s.lt = 255;
        else if (c.binding === "rt") s.rt = 255;
        else s.buttons |= buttonBit(c.binding);
      } else if (t.kind === "stick") {
        const r = rectOf(c);
        const half = Math.min(r.width, r.height) / 2;
        const radius = c.stickMode === "floating" ? Math.min(half, 70) : half;
        const v = stickVector(c, t.x - t.ox, t.y - t.oy, radius * 0.75);
        nKnobs[c.id] = v.raw;
        if (c.stickMode === "floating") nOrigins[c.id] = { x: t.ox - r.left, y: t.oy - r.top };
        applyVec(c.binding, v.x, v.y);
      } else {
        const r = rectOf(c);
        const dx = t.x - (r.left + r.width / 2);
        const dy = t.y - (r.top + r.height / 2);
        const dist = Math.hypot(dx, dy);
        const d = { up: false, down: false, left: false, right: false };
        if (dist > Math.min(r.width, r.height) * 0.12) {
          // 8-way: each 45° sector around an axis covers ±67.5°.
          const a = Math.atan2(dy, dx);
          const deg = (a * 180) / Math.PI;
          d.right = Math.abs(deg) < 67.5;
          d.left = Math.abs(deg) > 112.5;
          d.down = deg > 22.5 && deg < 157.5;
          d.up = deg < -22.5 && deg > -157.5;
        }
        nDirs[c.id] = d;
        applyVec(
          c.binding,
          (d.right ? 1 : 0) - (d.left ? 1 : 0),
          (d.down ? 1 : 0) - (d.up ? 1 : 0),
        );
      }
    }
    const ax = (v: number) => Math.round(clamp(v, -1, 1) * 32767);
    s.lx = ax(stick.lx);
    s.ly = ax(stick.ly);
    s.rx = ax(stick.rx);
    s.ry = ax(stick.ry);

    if (haptics && navigator.vibrate) {
      const newly = (s.buttons & ~last.buttons) !== 0 || (s.lt && !last.lt) || (s.rt && !last.rt);
      if (newly) navigator.vibrate(8);
    }
    pressed = nPressed;
    knobs = nKnobs;
    origins = nOrigins;
    dpadDirs = nDirs;
    if (!statesEqual(s, last)) {
      last = s;
      onstate(s);
    }
  }

  /** Releases everything, e.g. when the page is hidden. */
  export function releaseAll() {
    tracks.clear();
    recompute();
  }
</script>

<div
  class="area"
  bind:this={area}
  bind:clientWidth={W}
  bind:clientHeight={H}
  onpointerdown={down}
  onpointermove={move}
  onpointerup={up}
  onpointercancel={up}
  onlostpointercapture={up}
  oncontextmenu={(e) => e.preventDefault()}
  role="application"
  aria-label="Gamepad"
>
  {#if W > 0}
    {#each controls as c (c.id)}
      <ControlView
        control={c}
        rect={controlRect(c, W, H)}
        pressed={!!pressed[c.id]}
        knob={knobs[c.id] ?? null}
        origin={origins[c.id] ?? null}
        dirs={dpadDirs[c.id]}
      />
    {/each}
  {/if}
</div>

<style>
  .area {
    position: absolute;
    inset: 0;
    touch-action: none;
    overflow: hidden;
  }
</style>
