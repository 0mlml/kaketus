<script lang="ts">
  import { defaultLabel, type Control, type Rect } from "./layout";

  interface Props {
    control: Control;
    rect: Rect;
    pressed?: boolean;
    /** Stick deflection, -1..1 on each axis. */
    knob?: { x: number; y: number } | null;
    /** For floating sticks: where the finger landed, in px relative to the rect. */
    origin?: { x: number; y: number } | null;
    dirs?: { up: boolean; down: boolean; left: boolean; right: boolean };
    dimmed?: boolean;
    selected?: boolean;
  }
  let {
    control: c,
    rect,
    pressed = false,
    knob = null,
    origin = null,
    dirs,
    dimmed = false,
    selected = false,
  }: Props = $props();

  const accent = $derived(c.color || "#8b949e");
  const radius = $derived(Math.min(rect.width, rect.height) / 2);
  const floating = $derived(c.type === "stick" && c.stickMode === "floating");
  // A floating stick's base is smaller than its touch zone.
  const baseR = $derived(floating ? Math.min(radius, 70) : radius);
  const base = $derived(floating && origin ? origin : { x: rect.width / 2, y: rect.height / 2 });
  const knobR = $derived(baseR * 0.45);
  const label = $derived(defaultLabel(c));
  // Fit the label: at most ~40% of the short side, and narrow enough that
  // longer labels stay inside the button.
  const fontSize = $derived(
    Math.min(
      Math.min(rect.width, rect.height) * 0.4,
      (rect.width * 1.1) / Math.max(1, label.length),
    ),
  );
</script>

<div
  class={["ctl", c.type, { pressed, dimmed, selected, floating }]}
  data-ctl={c.id}
  style:left="{rect.left}px"
  style:top="{rect.top}px"
  style:width="{rect.width}px"
  style:height="{rect.height}px"
  style:--accent={accent}
>
  {#if c.type === "button"}
    <div class="btn {c.shape ?? 'circle'}" style:font-size="{fontSize}px">
      {label}
    </div>
  {:else if c.type === "stick"}
    {#if floating}<div class="zone"></div>{/if}
    {#if !floating || origin}
      <div
        class="base"
        style:left="{base.x - baseR}px"
        style:top="{base.y - baseR}px"
        style:width="{baseR * 2}px"
        style:height="{baseR * 2}px"
      ></div>
      <div
        class={["knob", { active: !!knob }]}
        style:left="{base.x + (knob?.x ?? 0) * (baseR - knobR) - knobR}px"
        style:top="{base.y + (knob?.y ?? 0) * (baseR - knobR) - knobR}px"
        style:width="{knobR * 2}px"
        style:height="{knobR * 2}px"
      ></div>
    {:else}
      <div class="hint">{c.binding === "dpad" ? "D-pad" : "Stick"}</div>
    {/if}
  {:else if c.type === "dpad"}
    <div class="dpad">
      <div class={["arm", "up", { on: dirs?.up }]}></div>
      <div class={["arm", "down", { on: dirs?.down }]}></div>
      <div class={["arm", "left", { on: dirs?.left }]}></div>
      <div class={["arm", "right", { on: dirs?.right }]}></div>
      <div class="hub"></div>
    </div>
  {/if}
</div>

<style>
  .ctl {
    position: absolute;
    box-sizing: border-box;
    user-select: none;
    -webkit-user-select: none;
  }
  .dimmed {
    opacity: 0.25;
  }
  .selected {
    outline: 2px dashed #f0f6fc;
    outline-offset: 3px;
  }
  .btn {
    width: 100%;
    height: 100%;
    display: flex;
    align-items: center;
    justify-content: center;
    box-sizing: border-box;
    border: 3px solid var(--accent);
    background: color-mix(in srgb, var(--accent) 18%, #0d1117);
    color: #f0f6fc;
    font-weight: 700;
    transition:
      transform 40ms,
      background 40ms;
  }
  .btn.circle {
    border-radius: 50%;
  }
  .btn.rounded {
    border-radius: 18%;
  }
  .btn.pill {
    border-radius: 999px;
  }
  .pressed .btn {
    background: var(--accent);
    color: #0d1117;
    transform: scale(0.94);
  }
  .zone {
    position: absolute;
    inset: 0;
    border: 2px dashed #30363d;
    border-radius: 24px;
  }
  .hint {
    position: absolute;
    inset: 0;
    display: flex;
    align-items: center;
    justify-content: center;
    color: #484f58;
    font-size: 14px;
  }
  .base {
    position: absolute;
    border-radius: 50%;
    border: 3px solid #30363d;
    background: radial-gradient(circle, #161b22 0%, #0d1117 75%);
    box-sizing: border-box;
  }
  .knob {
    position: absolute;
    border-radius: 50%;
    background: #484f58;
    border: 3px solid #6e7681;
    box-sizing: border-box;
  }
  .knob.active {
    background: var(--accent);
    border-color: #f0f6fc;
  }
  .dpad {
    position: absolute;
    inset: 0;
  }
  .arm {
    position: absolute;
    background: #21262d;
    border: 3px solid #30363d;
    box-sizing: border-box;
  }
  .arm.on {
    background: #8b949e;
    border-color: #f0f6fc;
  }
  .arm.up,
  .arm.down {
    left: 33%;
    width: 34%;
    height: 38%;
  }
  .arm.left,
  .arm.right {
    top: 33%;
    height: 34%;
    width: 38%;
  }
  .arm.up {
    top: 0;
    border-radius: 8px 8px 0 0;
  }
  .arm.down {
    bottom: 0;
    border-radius: 0 0 8px 8px;
  }
  .arm.left {
    left: 0;
    border-radius: 8px 0 0 8px;
  }
  .arm.right {
    right: 0;
    border-radius: 0 8px 8px 0;
  }
  .hub {
    position: absolute;
    left: 33%;
    top: 33%;
    width: 34%;
    height: 34%;
    background: #21262d;
  }
</style>
