<script lang="ts">
  import { BINDING_LABELS } from "../lib/layout";
  import type { PlayerInfo } from "./api";

  let { state: s }: { state: PlayerInfo["state"] } = $props();
  const k = 14 / 32768;
</script>

<div class="viz">
  <svg width="36" height="36" viewBox="-18 -18 36 36" aria-label="Left stick">
    <circle r="16" class="ring" />
    <circle cx={s.lx * k} cy={s.ly * k} r="4" class={{ knob: true, on: s.lx || s.ly }} />
  </svg>
  <svg width="36" height="36" viewBox="-18 -18 36 36" aria-label="Right stick">
    <circle r="16" class="ring" />
    <circle cx={s.rx * k} cy={s.ry * k} r="4" class={{ knob: true, on: s.rx || s.ry }} />
  </svg>
  <div class="trig" title="LT / RT">
    <div style:height="{(s.lt / 255) * 100}%"></div>
    <div style:height="{(s.rt / 255) * 100}%"></div>
  </div>
  <div class="btns">
    {#each s.pressed as b (b)}
      <span>{BINDING_LABELS[b] ?? b}</span>
    {:else}
      <span class="none">–</span>
    {/each}
  </div>
</div>

<style>
  .viz {
    display: flex;
    align-items: center;
    gap: 6px;
  }
  .ring {
    fill: none;
    stroke: var(--border);
    stroke-width: 2;
  }
  .knob {
    fill: var(--muted);
  }
  .knob.on {
    fill: var(--accent);
  }
  .trig {
    display: flex;
    gap: 2px;
    height: 30px;
    align-items: flex-end;
  }
  .trig div {
    width: 5px;
    background: var(--accent);
    min-height: 2px;
    border-radius: 2px;
  }
  .btns {
    display: flex;
    gap: 3px;
    flex-wrap: wrap;
    min-width: 6em;
  }
  .btns span {
    background: var(--accent);
    color: var(--bg);
    font-weight: 700;
    font-size: 0.75em;
    padding: 0.1em 0.45em;
    border-radius: 4px;
  }
  .btns .none {
    background: none;
    color: var(--muted);
  }
</style>
