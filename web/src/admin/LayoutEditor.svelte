<script lang="ts">
  import { untrack } from "svelte";
  import EditCanvas from "../lib/EditCanvas.svelte";
  import {
    BINDING_LABELS,
    round3,
    type Control,
    type ControlType,
    type Layout,
  } from "../lib/layout";
  import { api, type AdminState } from "./api";

  interface Props {
    st: AdminState;
    initial: Layout;
    isNew: boolean;
    onclose: (saved: boolean) => void;
  }
  let { st, initial, isNew, onclose }: Props = $props();

  let layout = $state<Layout>(untrack(() => structuredClone($state.snapshot(initial)) as Layout));
  const originalProfile = untrack(() => initial.profile);
  let selected = $state<string | null>(null);
  let error = $state("");
  let saving = $state(false);
  let dirty = $state(false);

  const aspects = [
    { label: "Phone (19.5:9)", r: 19.5 / 9 },
    { label: "Phone (16:9)", r: 16 / 9 },
    { label: "Tablet (4:3)", r: 4 / 3 },
  ];
  let aspect = $state(aspects[0].r);
  const ratio = $derived(layout.orientation === "portrait" ? 1 / aspect : aspect);

  const sel = $derived(layout.controls.find((c) => c.id === selected) ?? null);

  function setControls(cs: Control[]) {
    layout.controls = cs;
    dirty = true;
  }

  function patch(p: Partial<Control>) {
    if (!sel) return;
    setControls(layout.controls.map((c) => (c.id === sel.id ? { ...c, ...p } : c)));
  }

  function uniqueId(base: string) {
    const ids = new Set(layout.controls.map((c) => c.id));
    if (!ids.has(base)) return base;
    for (let i = 2; ; i++) if (!ids.has(`${base}-${i}`)) return `${base}-${i}`;
  }

  function add(type: ControlType) {
    const used = new Set(layout.controls.map((c) => c.binding));
    let c: Control;
    if (type === "button") {
      const binding = ["a", "b", "x", "y", "start", "lb", "rb"].find((b) => !used.has(b)) ?? "a";
      c = {
        id: uniqueId(binding),
        type,
        binding,
        x: 0.75,
        y: 0.5,
        w: 0.2,
        h: 0.2,
        shape: "circle",
      };
    } else if (type === "stick") {
      const binding = used.has("lstick") ? "rstick" : "lstick";
      c = {
        id: uniqueId(binding === "lstick" ? "ls" : "rs"),
        type,
        binding,
        x: 0.25,
        y: 0.55,
        w: 0.45,
        h: 0.45,
        stickMode: "fixed",
        deadzone: 0.12,
      };
    } else {
      c = { id: uniqueId("dpad"), type, binding: "dpad", x: 0.25, y: 0.55, w: 0.4, h: 0.4 };
    }
    setControls([...layout.controls, c]);
    selected = c.id;
  }

  function removeSelected() {
    if (!sel) return;
    setControls(layout.controls.filter((c) => c.id !== sel.id));
    selected = null;
  }

  function onkey(e: KeyboardEvent) {
    if (!sel || (e.target as HTMLElement).closest("input, select, textarea")) return;
    const step = e.shiftKey ? 0.05 : 0.01;
    const moves: Record<string, Partial<Control>> = {
      ArrowLeft: { x: round3(Math.max(0, sel.x - step)) },
      ArrowRight: { x: round3(Math.min(1, sel.x + step)) },
      ArrowUp: { y: round3(Math.max(0, sel.y - step)) },
      ArrowDown: { y: round3(Math.min(1, sel.y + step)) },
    };
    if (e.key === "Delete" || e.key === "Backspace") {
      e.preventDefault();
      removeSelected();
    } else if (moves[e.key]) {
      e.preventDefault();
      patch(moves[e.key]);
    }
  }

  async function save() {
    if (layout.profile !== originalProfile && !isNew) {
      const using = st.players.filter((p) => p.layout === layout.id).length;
      if (
        using &&
        !confirm(
          `Changing the controller type reconnects ${using} player controller(s) in the game. Continue?`,
        )
      )
        return;
    }
    saving = true;
    error = "";
    try {
      await api.saveLayout($state.snapshot(layout) as Layout, isNew);
      onclose(true);
    } catch (e) {
      error = (e as Error).message;
    } finally {
      saving = false;
    }
  }

  function cancel() {
    if (!dirty || confirm("Discard changes?")) onclose(false);
  }

  const num = (v: string) => Math.round(parseFloat(v) * 1000) / 1000;
</script>

<svelte:window onkeydown={onkey} />

<div class="editor">
  <div class="top">
    <input
      class="name"
      bind:value={layout.name}
      oninput={() => (dirty = true)}
      placeholder="Layout name"
    />
    <div class="spacer"></div>
    {#if error}<span class="error">{error}</span>{/if}
    <button onclick={cancel}>Cancel</button>
    <button class="primary" onclick={save} disabled={saving}>{saving ? "Saving…" : "Save"}</button>
  </div>

  <div class="body">
    <aside>
      <h4>Add</h4>
      <button onclick={() => add("button")}>+ Button</button>
      <button onclick={() => add("stick")}>+ Stick</button>
      <button onclick={() => add("dpad")}>+ D-pad</button>

      <h4>Layout</h4>
      <label>
        Controller type
        <select bind:value={layout.profile} onchange={() => (dirty = true)}>
          {#each st.profiles as p (p.id)}<option value={p.id}>{p.name}</option>{/each}
        </select>
      </label>
      <p class="muted small">{st.profiles.find((p) => p.id === layout.profile)?.description}</p>
      <label>
        Orientation
        <select bind:value={layout.orientation} onchange={() => (dirty = true)}>
          <option value="landscape">Landscape</option>
          <option value="portrait">Portrait</option>
          <option value="any">Any</option>
        </select>
      </label>
      <label class="check">
        <input
          type="checkbox"
          bind:checked={layout.allowCustomization}
          onchange={() => (dirty = true)}
        />
        Players may customize
      </label>
      <label>
        Description
        <textarea rows="3" bind:value={layout.description} oninput={() => (dirty = true)}
        ></textarea>
      </label>
      <label>
        Preview size
        <select bind:value={aspect}>
          {#each aspects as a (a.label)}<option value={a.r}>{a.label}</option>{/each}
        </select>
      </label>
    </aside>

    <div class="stage">
      <div class="frame" style:aspect-ratio={ratio} style:width="min(100%, calc(70vh * {ratio}))">
        <EditCanvas
          controls={layout.controls}
          {selected}
          onchange={setControls}
          onselect={(id) => (selected = id)}
        />
      </div>
      <p class="muted small">
        Drag to move, use the white handle to resize. Arrow keys nudge (Shift for bigger steps),
        Delete removes.
      </p>
    </div>

    <aside>
      {#if sel}
        <h4>{sel.type === "button" ? "Button" : sel.type === "stick" ? "Stick" : "D-pad"}</h4>
        <label>
          Sends
          <select value={sel.binding} onchange={(e) => patch({ binding: e.currentTarget.value })}>
            {#each sel.type === "button" ? st.bindings.button : st.bindings.stick as b (b)}
              <option value={b}>{BINDING_LABELS[b] ?? b}</option>
            {/each}
          </select>
        </label>
        {#if sel.type === "button"}
          <label>
            Label
            <input
              value={sel.label ?? ""}
              maxlength="16"
              placeholder={BINDING_LABELS[sel.binding]}
              oninput={(e) => patch({ label: e.currentTarget.value || undefined })}
            />
          </label>
          <label>
            Shape
            <select
              value={sel.shape ?? "circle"}
              onchange={(e) => patch({ shape: e.currentTarget.value as Control["shape"] })}
            >
              <option value="circle">Circle</option>
              <option value="rounded">Rounded square</option>
              <option value="pill">Pill</option>
            </select>
          </label>
          <label>
            Color
            <span class="row">
              <input
                type="color"
                value={sel.color ?? "#8b949e"}
                oninput={(e) => patch({ color: e.currentTarget.value })}
              />
              {#if sel.color}<button class="small" onclick={() => patch({ color: undefined })}>
                  Default
                </button>{/if}
            </span>
          </label>
        {:else}
          {#if sel.type === "stick"}
            <label>
              Mode
              <select
                value={sel.stickMode ?? "fixed"}
                onchange={(e) =>
                  patch({ stickMode: e.currentTarget.value as Control["stickMode"] })}
              >
                <option value="fixed">Fixed center</option>
                <option value="floating">Floating (center where you touch)</option>
              </select>
            </label>
          {/if}
          <label>
            Deadzone {Math.round((sel.deadzone ?? 0) * 100)}%
            <input
              type="range"
              min="0"
              max="0.5"
              step="0.01"
              value={sel.deadzone ?? 0}
              oninput={(e) => patch({ deadzone: num(e.currentTarget.value) })}
            />
          </label>
        {/if}
        <div class="grid2">
          <label>
            X <input
              type="number"
              step="0.01"
              min="0"
              max="1"
              value={sel.x}
              onchange={(e) => patch({ x: num(e.currentTarget.value) })}
            />
          </label>
          <label>
            Y <input
              type="number"
              step="0.01"
              min="0"
              max="1"
              value={sel.y}
              onchange={(e) => patch({ y: num(e.currentTarget.value) })}
            />
          </label>
          <label>
            W <input
              type="number"
              step="0.01"
              min="0.03"
              max="1.5"
              value={sel.w}
              onchange={(e) => patch({ w: num(e.currentTarget.value) })}
            />
          </label>
          <label>
            H <input
              type="number"
              step="0.01"
              min="0.03"
              max="1.5"
              value={sel.h}
              onchange={(e) => patch({ h: num(e.currentTarget.value) })}
            />
          </label>
        </div>
        <label>
          ID
          <input
            value={sel.id}
            onchange={(e) => {
              const id = e.currentTarget.value.trim().toLowerCase();
              if (id && !layout.controls.some((c) => c.id === id)) {
                patch({ id });
                selected = id;
              }
            }}
          />
        </label>
        <p class="muted small">Players' personal customizations are keyed by ID.</p>
        <button class="danger" onclick={removeSelected}>Remove control</button>
      {:else}
        <p class="muted">Select a control to edit it.</p>
        <p class="muted small">{layout.controls.length} controls</p>
      {/if}
    </aside>
  </div>
</div>

<style>
  .editor {
    display: flex;
    flex-direction: column;
    gap: 1em;
  }
  .top {
    display: flex;
    gap: 0.6em;
    align-items: center;
  }
  .name {
    font-size: 1.3em;
    font-weight: 600;
    min-width: 20em;
  }
  .spacer {
    flex: 1;
  }
  .body {
    display: grid;
    grid-template-columns: 220px 1fr 240px;
    gap: 1.2em;
    align-items: start;
  }
  aside {
    display: flex;
    flex-direction: column;
    gap: 0.6em;
  }
  h4 {
    margin: 0.6em 0 0;
    color: var(--muted);
    font-weight: 500;
    text-transform: uppercase;
    font-size: 0.75em;
    letter-spacing: 0.05em;
  }
  label {
    display: flex;
    flex-direction: column;
    gap: 0.25em;
    font-size: 0.9em;
  }
  label.check {
    flex-direction: row;
    align-items: center;
  }
  .row {
    display: flex;
    gap: 0.5em;
    align-items: center;
  }
  .grid2 {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 0.5em;
  }
  .grid2 input {
    width: 100%;
  }
  .stage {
    min-width: 0;
  }
  .frame {
    position: relative;
    margin: 0 auto;
    border: 2px solid var(--border);
    border-radius: 18px;
    overflow: hidden;
    background: var(--bg);
  }
  .small {
    font-size: 0.8em;
    margin: 0;
  }
  @media (max-width: 1000px) {
    .body {
      grid-template-columns: 1fr;
    }
  }
</style>
