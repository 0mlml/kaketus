<script lang="ts">
  import ControlView from "./ControlView.svelte";
  import { clamp, controlRect, round3, type Control } from "./layout";

  interface Props {
    controls: Control[];
    selected?: string | null;
    /** Controls drawn faded (e.g. hidden by the player). */
    dimmed?: Set<string>;
    onchange: (controls: Control[]) => void;
    onselect?: (id: string | null) => void;
  }
  let { controls, selected = null, dimmed = new Set(), onchange, onselect }: Props = $props();

  let W = $state(0);
  let H = $state(0);
  let area: HTMLDivElement;

  type Drag =
    | { mode: "move"; id: string; dx: number; dy: number }
    | { mode: "resize"; id: string; cx: number; cy: number; d0: number; w0: number; h0: number };
  let drag: Drag | null = null;

  function local(e: PointerEvent) {
    const b = area.getBoundingClientRect();
    return { x: e.clientX - b.left, y: e.clientY - b.top };
  }

  function update(id: string, patch: Partial<Control>) {
    onchange(controls.map((c) => (c.id === id ? { ...c, ...patch } : c)));
  }

  function startMove(e: PointerEvent, c: Control) {
    e.stopPropagation();
    e.preventDefault();
    area.setPointerCapture(e.pointerId);
    onselect?.(c.id);
    const p = local(e);
    drag = { mode: "move", id: c.id, dx: p.x - c.x * W, dy: p.y - c.y * H };
  }

  function startResize(e: PointerEvent, c: Control) {
    e.stopPropagation();
    e.preventDefault();
    area.setPointerCapture(e.pointerId);
    const p = local(e);
    const cx = c.x * W;
    const cy = c.y * H;
    drag = {
      mode: "resize",
      id: c.id,
      cx,
      cy,
      d0: Math.hypot(p.x - cx, p.y - cy) || 1,
      w0: c.w,
      h0: c.h,
    };
  }

  function move(e: PointerEvent) {
    if (!drag) return;
    const p = local(e);
    if (drag.mode === "move") {
      update(drag.id, {
        x: round3(clamp((p.x - drag.dx) / W, 0, 1)),
        y: round3(clamp((p.y - drag.dy) / H, 0, 1)),
      });
    } else {
      const k = Math.hypot(p.x - drag.cx, p.y - drag.cy) / drag.d0;
      update(drag.id, {
        w: round3(clamp(drag.w0 * k, 0.03, 1.5)),
        h: round3(clamp(drag.h0 * k, 0.03, 1.5)),
      });
    }
  }

  function end() {
    drag = null;
  }
</script>

<div
  class="canvas"
  bind:this={area}
  bind:clientWidth={W}
  bind:clientHeight={H}
  onpointermove={move}
  onpointerup={end}
  onpointercancel={end}
  onpointerdown={() => onselect?.(null)}
  role="presentation"
>
  {#if W > 0}
    {#each controls as c (c.id)}
      {const r = $derived(controlRect(c, W, H))}
      <div
        class="hit"
        style:left="{r.left}px"
        style:top="{r.top}px"
        style:width="{r.width}px"
        style:height="{r.height}px"
        onpointerdown={(e) => startMove(e, c)}
        role="button"
        tabindex="-1"
        aria-label={c.id}
      >
        <ControlView
          control={c}
          rect={{ left: 0, top: 0, width: r.width, height: r.height }}
          dimmed={dimmed.has(c.id)}
          selected={selected === c.id}
        />
        {#if selected === c.id}
          <div
            class="handle"
            onpointerdown={(e) => startResize(e, c)}
            role="button"
            tabindex="-1"
            aria-label="Resize"
          ></div>
        {/if}
      </div>
    {/each}
  {/if}
</div>

<style>
  .canvas {
    position: absolute;
    inset: 0;
    touch-action: none;
    overflow: hidden;
    background-image:
      linear-gradient(#161b22 1px, transparent 1px),
      linear-gradient(90deg, #161b22 1px, transparent 1px);
    background-size: 5% 5%;
  }
  .hit {
    position: absolute;
    cursor: grab;
  }
  .handle {
    position: absolute;
    right: -12px;
    bottom: -12px;
    width: 24px;
    height: 24px;
    border-radius: 50%;
    background: #f0f6fc;
    border: 3px solid #0d1117;
    cursor: nwse-resize;
    box-sizing: border-box;
  }
</style>
