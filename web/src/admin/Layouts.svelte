<script lang="ts">
  import type { Layout } from "../lib/layout";
  import { api, type AdminState } from "./api";
  import LayoutEditor from "./LayoutEditor.svelte";
  import LayoutPreview from "../lib/LayoutPreview.svelte";

  interface Props {
    st: AdminState;
    act: (fn: () => Promise<unknown>) => Promise<void>;
  }
  let { st, act }: Props = $props();

  let editing = $state<{ layout: Layout; isNew: boolean } | null>(null);

  const profileName = (id: string) => st.profiles.find((p) => p.id === id)?.name ?? id;
  const inUse = (id: string) =>
    st.settings.activeLayout === id || st.players.some((p) => p.layoutOverride === id);

  function duplicate(l: Layout) {
    const copy: Layout = structuredClone($state.snapshot(l)) as Layout;
    copy.id = "";
    copy.name = l.name + " (copy)";
    copy.builtin = false;
    editing = { layout: copy, isNew: true };
  }

  function blank() {
    editing = {
      isNew: true,
      layout: {
        id: "",
        name: "New layout",
        version: 0,
        profile: st.profiles[0]?.id ?? "xbox360",
        orientation: "landscape",
        allowCustomization: true,
        controls: [],
      },
    };
  }

  function remove(l: Layout) {
    const msg = inUse(l.id)
      ? `"${l.name}" is in use. Players using it will switch to the default layout. Delete it?`
      : `Delete "${l.name}"?`;
    if (confirm(msg)) act(() => api.deleteLayout(l.id));
  }
</script>

{#if editing}
  <LayoutEditor
    {st}
    initial={editing.layout}
    isNew={editing.isNew}
    onclose={async (saved) => {
      editing = null;
      if (saved) await act(async () => {});
    }}
  />
{:else}
  <section class="toolbar">
    <p class="muted">
      Layouts decide which controls phones show and which controller type the game sees. Built-in
      layouts are read-only; duplicate one to change it.
    </p>
    <button class="primary" onclick={blank}>New layout</button>
  </section>
  <div class="grid">
    {#each st.layouts as l (l.id)}
      <article class={{ active: st.settings.activeLayout === l.id }}>
        <header>
          <h3>{l.name}</h3>
          {#if l.builtin}<span class="tag">built-in</span>{/if}
          {#if st.settings.activeLayout === l.id}<span class="tag on">active</span>{/if}
        </header>
        <LayoutPreview layout={l} />
        {#if l.description}<p class="muted">{l.description}</p>{/if}
        <p class="meta">
          {l.controls.length} control{l.controls.length === 1 ? "" : "s"} · {profileName(l.profile)} ·
          {l.orientation}
          {#if l.allowCustomization}· customizable{/if}
          {#if !l.builtin}· v{l.version}{/if}
        </p>
        <footer>
          {#if st.settings.activeLayout !== l.id}
            <button class="small" onclick={() => act(() => api.settings({ activeLayout: l.id }))}>
              Make active
            </button>
          {/if}
          {#if !l.builtin}
            <button
              class="small"
              onclick={() =>
                (editing = { layout: structuredClone($state.snapshot(l)) as Layout, isNew: false })}
            >
              Edit
            </button>
          {/if}
          <button class="small" onclick={() => duplicate(l)}>Duplicate</button>
          {#if !l.builtin}
            <button class="small danger" onclick={() => remove(l)}>Delete</button>
          {/if}
        </footer>
      </article>
    {/each}
  </div>
{/if}

<style>
  .toolbar {
    display: flex;
    align-items: center;
    gap: 1em;
    justify-content: space-between;
    margin-bottom: 1em;
  }
  .toolbar p {
    margin: 0;
  }
  .grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(280px, 1fr));
    gap: 1em;
  }
  article {
    border: 1px solid var(--border);
    border-radius: 12px;
    padding: 1em;
    background: var(--panel);
    display: flex;
    flex-direction: column;
  }
  article.active {
    border-color: var(--ok);
  }
  article header {
    margin-bottom: 0.6em;
    display: flex;
    align-items: center;
    gap: 0.5em;
  }
  h3 {
    margin: 0;
    flex: 1;
  }
  .tag {
    font-size: 0.75em;
    border: 1px solid var(--border);
    border-radius: 999px;
    padding: 0 0.6em;
    color: var(--muted);
  }
  .tag.on {
    color: var(--ok);
    border-color: var(--ok);
  }
  .meta {
    font-size: 0.85em;
    flex: 1;
  }
  footer {
    display: flex;
    gap: 0.4em;
    flex-wrap: wrap;
  }
</style>
