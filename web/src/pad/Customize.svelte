<script lang="ts">
  import { untrack } from "svelte";
  import EditCanvas from "../lib/EditCanvas.svelte";
  import { saveOverrides, type Control, type Layout, type Overrides } from "../lib/layout";

  interface Props {
    layout: Layout;
    overrides: Overrides;
    /** Called with the new overrides on save, or null on cancel. */
    onclose: (o: Overrides | null) => void;
  }
  let { layout, overrides, onclose }: Props = $props();

  // Working copy: positions with overrides applied, hidden controls kept (dimmed).
  // The editor starts from the props once; later prop changes close it.
  let controls = $state<Control[]>(
    untrack(() =>
      layout.controls.map((c) => {
        const o = overrides[c.id];
        return o ? { ...c, x: o.x ?? c.x, y: o.y ?? c.y, w: o.w ?? c.w, h: o.h ?? c.h } : c;
      }),
    ),
  );
  let hidden = $state(
    untrack(() => new Set(Object.entries(overrides).flatMap(([id, o]) => (o.hidden ? [id] : [])))),
  );
  let selected = $state<string | null>(null);

  function toggleHidden() {
    if (!selected) return;
    const next = new Set(hidden);
    if (next.has(selected)) next.delete(selected);
    else next.add(selected);
    hidden = next;
  }

  function reset() {
    controls = layout.controls.map((c) => ({ ...c }));
    hidden = new Set();
    selected = null;
  }

  function save() {
    const o: Overrides = {};
    for (const c of controls) {
      const orig = layout.controls.find((x) => x.id === c.id)!;
      const ov: Overrides[string] = {};
      if (c.x !== orig.x) ov.x = c.x;
      if (c.y !== orig.y) ov.y = c.y;
      if (c.w !== orig.w) ov.w = c.w;
      if (c.h !== orig.h) ov.h = c.h;
      if (hidden.has(c.id)) ov.hidden = true;
      if (Object.keys(ov).length) o[c.id] = ov;
    }
    saveOverrides(layout, o);
    onclose(o);
  }
</script>

<div class="customize">
  <EditCanvas
    {controls}
    {selected}
    dimmed={hidden}
    onchange={(c) => (controls = c)}
    onselect={(id) => (selected = id)}
  />
  <div class="bar">
    <span class="muted">Drag to move · handle to resize</span>
    <button disabled={!selected} onclick={toggleHidden}>
      {selected && hidden.has(selected) ? "Show" : "Hide"}
    </button>
    <button onclick={reset}>Reset</button>
    <button onclick={() => onclose(null)}>Cancel</button>
    <button class="primary" onclick={save}>Save</button>
  </div>
</div>

<style>
  .customize {
    position: fixed;
    inset: 0;
    z-index: 20;
    background: var(--bg);
  }
  .bar {
    position: absolute;
    top: max(6px, env(safe-area-inset-top));
    left: 50%;
    transform: translateX(-50%);
    display: flex;
    gap: 0.4em;
    align-items: center;
    background: #161b22ee;
    border: 1px solid var(--border);
    border-radius: 10px;
    padding: 4px 6px;
    font-size: 13px;
    white-space: nowrap;
    z-index: 2;
  }
  .bar button {
    padding: 0.35em 0.8em;
  }
  .bar span {
    padding: 0 0.4em;
  }
</style>
