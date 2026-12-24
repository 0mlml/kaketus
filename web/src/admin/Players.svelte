<script lang="ts">
  import { slotColor } from "../lib/protocol";
  import { api, type AdminState, type PlayerInfo } from "./api";
  import InputViz from "./InputViz.svelte";

  interface Props {
    st: AdminState;
    players: PlayerInfo[];
    act: (fn: () => Promise<unknown>) => Promise<void>;
  }
  let { st, players, act }: Props = $props();

  const layoutName = (id: string) => st.layouts.find((l) => l.id === id)?.name ?? id;
  const profileOf = (id: string) => st.layouts.find((l) => l.id === id)?.profile;
  const slots = $derived(Array.from({ length: st.settings.maxPlayers }, (_, i) => i + 1));

  function rename(p: PlayerInfo) {
    const n = prompt("Player name", p.name)?.trim();
    if (n && n !== p.name) act(() => api.patchPlayer(p.id, { name: n }));
  }

  function setLayout(p: PlayerInfo, id: string) {
    const target = id || st.settings.activeLayout;
    if (profileOf(target) !== p.profile && p.connected) {
      if (
        !confirm(
          "This layout uses a different controller type. The game will see the player's controller disconnect and reconnect. Continue?",
        )
      )
        return;
    }
    act(() => api.patchPlayer(p.id, { layout: id }));
  }

  function setActive(id: string) {
    const changes = players.some((p) => !p.layoutOverride && p.profile !== profileOf(id));
    if (
      changes &&
      !confirm(
        "This layout uses a different controller type. Games will see controllers disconnect and reconnect. Continue?",
      )
    )
      return;
    act(() => api.settings({ activeLayout: id }));
  }
</script>

<section class="toolbar">
  <label>
    Active layout
    <select value={st.settings.activeLayout} onchange={(e) => setActive(e.currentTarget.value)}>
      {#each st.layouts as l (l.id)}
        <option value={l.id}>{l.name}</option>
      {/each}
    </select>
  </label>
  <label class="check">
    <input
      type="checkbox"
      checked={st.settings.joinLocked}
      onchange={(e) => act(() => api.settings({ joinLocked: e.currentTarget.checked }))}
    />
    Lock joining
  </label>
  <div class="spacer"></div>
  <button
    onclick={() => act(api.reorder)}
    title="Recreate all controllers in slot order so the game numbers players like kaketus does"
    disabled={players.length < 2}
  >
    Re-plug in slot order
  </button>
  <button
    class="danger"
    disabled={players.length === 0}
    onclick={() => confirm("Remove all players?") && act(api.kickAll)}
  >
    Kick all
  </button>
</section>

{#if players.length === 0}
  <div class="empty">
    <p>No players yet.</p>
    <p class="muted">
      Ask everyone to open <b>{st.joinUrl}</b> and enter PIN <b>{st.settings.pin}</b>, or show the
      join screen with its QR code.
    </p>
  </div>
{:else}
  <table>
    <thead>
      <tr>
        <th>Slot</th>
        <th>Name</th>
        <th>Status</th>
        <th>Layout</th>
        <th>Input</th>
        <th>Device</th>
        <th></th>
      </tr>
    </thead>
    <tbody>
      {#each players as p (p.id)}
        <tr class={{ away: !p.connected }}>
          <td>
            <select
              class="slot"
              style:--c={slotColor(p.slot)}
              value={p.slot}
              onchange={(e) => act(() => api.patchPlayer(p.id, { slot: +e.currentTarget.value }))}
              title="Move to slot (swaps with whoever is there)"
            >
              {#each slots as s (s)}<option value={s}>P{s}</option>{/each}
            </select>
          </td>
          <td>
            <button class="link" onclick={() => rename(p)} title="Rename">{p.name}</button>
          </td>
          <td>
            {#if p.connected}
              <span class="ok">● connected</span>
            {:else}
              <span class="warn">● reconnecting…</span>
            {/if}
            <div class="muted small">{p.remote}</div>
          </td>
          <td>
            <select value={p.layoutOverride} onchange={(e) => setLayout(p, e.currentTarget.value)}>
              <option value="">Active ({layoutName(st.settings.activeLayout)})</option>
              {#each st.layouts as l (l.id)}
                <option value={l.id}>{l.name}</option>
              {/each}
            </select>
          </td>
          <td><InputViz state={p.state} /></td>
          <td class="small">
            {#if p.deviceError}
              <span class="error" title={p.deviceError}>error</span>
            {:else}
              {p.profile}
              <div class="muted">{p.device}</div>
            {/if}
          </td>
          <td>
            <button class="small danger" onclick={() => act(() => api.kick(p.id))}>Kick</button>
          </td>
        </tr>
      {/each}
    </tbody>
  </table>
{/if}

<style>
  .toolbar {
    display: flex;
    gap: 1.2em;
    align-items: center;
    margin-bottom: 1em;
    flex-wrap: wrap;
  }
  .toolbar label {
    display: flex;
    gap: 0.5em;
    align-items: center;
  }
  .spacer {
    flex: 1;
  }
  table {
    width: 100%;
    border-collapse: collapse;
  }
  th {
    text-align: left;
    color: var(--muted);
    font-weight: 500;
    font-size: 0.85em;
    padding: 0.4em;
    border-bottom: 1px solid var(--border);
  }
  td {
    padding: 0.5em 0.4em;
    border-bottom: 1px solid var(--border);
    vertical-align: middle;
  }
  tr.away {
    opacity: 0.6;
  }
  .slot {
    color: var(--c);
    font-weight: 800;
    border-color: var(--c);
  }
  .link {
    background: none;
    border: none;
    padding: 0;
    font-weight: 600;
    text-decoration: underline dotted;
  }
  .ok {
    color: var(--ok);
  }
  .warn {
    color: var(--warn);
  }
  .small {
    font-size: 0.8em;
  }
  .empty {
    text-align: center;
    padding: 3em 1em;
    border: 1px dashed var(--border);
    border-radius: 12px;
  }
</style>
