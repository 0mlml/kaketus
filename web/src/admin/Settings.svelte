<script lang="ts">
  import { untrack } from "svelte";
  import { api, type AdminState } from "./api";

  interface Props {
    st: AdminState;
    act: (fn: () => Promise<unknown>) => Promise<void>;
  }
  let { st, act }: Props = $props();

  let pin = $state(untrack(() => st.settings.pin));
  let maxPlayers = $state(untrack(() => st.settings.maxPlayers));
  let joinUrl = $state(untrack(() => st.settings.joinUrl ?? ""));
  $effect(() => {
    pin = st.settings.pin;
    maxPlayers = st.settings.maxPlayers;
    joinUrl = st.settings.joinUrl ?? "";
  });

  const pinnedNote = "Fixed by an environment variable.";
</script>

<div class="settings">
  <section>
    <h3>Joining</h3>
    <label>
      PIN
      <span class="row">
        <input
          bind:value={pin}
          inputmode="numeric"
          maxlength="8"
          disabled={st.pinned.pin}
          title={st.pinned.pin ? pinnedNote : ""}
        />
        <button
          disabled={st.pinned.pin || pin === st.settings.pin}
          onclick={() => act(() => api.settings({ pin }))}
        >
          Save
        </button>
        <button disabled={st.pinned.pin} onclick={() => act(api.rotatePin)}>New random PIN</button>
      </span>
      {#if st.pinned.pin}<small class="muted">{pinnedNote} (KAKETUS_PIN)</small>{/if}
    </label>
    <label>
      Maximum players
      <span class="row">
        <input
          type="number"
          min="1"
          max={st.maxPlayersLimit}
          bind:value={maxPlayers}
          disabled={st.pinned.maxPlayers}
        />
        <button
          disabled={st.pinned.maxPlayers || maxPlayers === st.settings.maxPlayers}
          onclick={() => act(() => api.settings({ maxPlayers }))}
        >
          Save
        </button>
      </span>
      {#if st.pinned.maxPlayers}<small class="muted">{pinnedNote} (KAKETUS_MAX_PLAYERS)</small>{/if}
    </label>
    <label class="check">
      <input
        type="checkbox"
        checked={st.settings.joinLocked}
        onchange={(e) => act(() => api.settings({ joinLocked: e.currentTarget.checked }))}
      />
      Lock joining (players who are already in can still reconnect)
    </label>
  </section>

  <section>
    <h3>Join address</h3>
    <p class="muted">
      Phones open <b>{st.joinUrl}</b>. If that is the wrong network (e.g. a VPN or Docker address),
      pick the right one here.
    </p>
    {#if st.pinned.joinUrl}
      <p class="muted">{pinnedNote} (KAKETUS_PUBLIC_URL)</p>
    {:else}
      <label>
        Address
        <span class="row">
          <select bind:value={joinUrl}>
            <option value="">Automatic</option>
            {#each st.candidates ?? [] as c (c.url)}
              <option value={c.url}>{c.url} ({c.interface})</option>
            {/each}
            {#if joinUrl && !(st.candidates ?? []).some((c) => c.url === joinUrl)}
              <option value={joinUrl}>{joinUrl}</option>
            {/if}
          </select>
          <button
            onclick={() => {
              const u = prompt("Custom join URL (e.g. http://my-laptop.local:8080)", joinUrl);
              if (u !== null) act(() => api.settings({ joinUrl: u }));
            }}
          >
            Custom…
          </button>
          <button
            disabled={joinUrl === (st.settings.joinUrl ?? "")}
            onclick={() => act(() => api.settings({ joinUrl }))}
          >
            Save
          </button>
        </span>
      </label>
    {/if}
  </section>

  <section>
    <h3>Fullscreen and install</h3>
    {#if st.secure}
      <p class="muted">
        HTTPS is on: players can install kaketus to their home screen for a true fullscreen app and
        the screen stays awake while playing.
      </p>
    {:else}
      <p class="muted">
        Running over plain HTTP. Players can use the Fullscreen button in the menu (Android, desktop
        browsers), but installing to the home screen, keeping the screen awake and iPhone fullscreen
        need HTTPS. See <code>KAKETUS_TLS_CERT</code> in the README.
      </p>
    {/if}
  </section>

  <section>
    <h3>Session</h3>
    <button onclick={() => api.logout().then(() => location.reload())}>Log out</button>
    <p class="muted small">Only relevant when logged in with the admin password.</p>
  </section>
</div>

<style>
  .settings {
    max-width: 720px;
    display: flex;
    flex-direction: column;
    gap: 1.5em;
  }
  section {
    border: 1px solid var(--border);
    border-radius: 12px;
    padding: 1em 1.2em;
    background: var(--panel);
    display: flex;
    flex-direction: column;
    gap: 0.9em;
  }
  h3 {
    margin: 0;
  }
  p {
    margin: 0;
  }
  label {
    display: flex;
    flex-direction: column;
    gap: 0.3em;
  }
  label.check {
    flex-direction: row;
    align-items: center;
    gap: 0.5em;
  }
  .row {
    display: flex;
    gap: 0.5em;
    align-items: center;
    flex-wrap: wrap;
  }
  .small {
    font-size: 0.85em;
  }
</style>
