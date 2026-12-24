<script lang="ts">
  import { onMount } from "svelte";
  import { api, watchPlayers, type AdminState, type PlayerInfo } from "./api";
  import Players from "./Players.svelte";
  import Layouts from "./Layouts.svelte";
  import Settings from "./Settings.svelte";
  import JoinScreen from "./JoinScreen.svelte";

  type Tab = "players" | "layouts" | "settings";
  const tabs: { id: Tab; label: string }[] = [
    { id: "players", label: "Players" },
    { id: "layouts", label: "Layouts" },
    { id: "settings", label: "Settings" },
  ];

  let auth = $state<{ authenticated: boolean; canLogin: boolean; reason: string } | null>(null);
  let password = $state("");
  let loginError = $state("");
  let st = $state<AdminState | null>(null);
  let players = $state<PlayerInfo[]>([]);
  let live = $state(false);
  let error = $state("");
  let tab = $state<Tab>((location.hash.slice(1) as Tab) || "players");
  let joinScreen = $state(location.hash === "#join");
  let stopWatch: (() => void) | null = null;

  $effect(() => {
    history.replaceState(null, "", joinScreen ? "#join" : "#" + tab);
  });

  async function reload() {
    try {
      st = await api.state();
      players = st.players;
      error = "";
    } catch (e) {
      error = (e as Error).message;
    }
  }

  /** Runs an admin action, reporting errors and refreshing state. */
  async function act(fn: () => Promise<unknown>) {
    try {
      await fn();
      error = "";
    } catch (e) {
      error = (e as Error).message;
    }
    await reload();
  }

  async function checkSession() {
    auth = await api
      .session()
      .catch(() => ({ authenticated: false, canLogin: false, reason: "Server unreachable." }));
    if (auth.authenticated) {
      await reload();
      stopWatch ??= watchPlayers(
        (p) => (players = p),
        (ok) => (live = ok),
      );
    }
  }

  async function login(e: Event) {
    e.preventDefault();
    try {
      await api.login(password);
      password = loginError = "";
      await checkSession();
    } catch (err) {
      loginError = (err as Error).message;
    }
  }

  onMount(() => {
    checkSession();
    return () => stopWatch?.();
  });
</script>

{#if !auth}
  <p class="center muted">Loading…</p>
{:else if !auth.authenticated}
  <main class="center">
    <h1>kaketus admin</h1>
    {#if auth.canLogin}
      <form onsubmit={login}>
        <input
          type="password"
          bind:value={password}
          placeholder="Admin password"
          autocomplete="current-password"
        />
        <button class="primary">Log in</button>
      </form>
      {#if loginError}<p class="error">{loginError}</p>{/if}
    {:else}
      <p class="error">{auth.reason}</p>
    {/if}
  </main>
{:else if st}
  {#if joinScreen}
    <JoinScreen {st} {players} onclose={() => (joinScreen = false)} />
  {:else}
    <header>
      <h1>kaketus</h1>
      <nav>
        {#each tabs as t (t.id)}
          <button class={{ active: tab === t.id }} onclick={() => (tab = t.id)}>
            {t.label}
            {#if t.id === "players"}<span class="count">{players.length}</span>{/if}
          </button>
        {/each}
      </nav>
      <div class="spacer"></div>
      <span class={["dot", { live }]} title={live ? "Live" : "Disconnected"}></span>
      <span class="pin">PIN <b>{st.settings.pin}</b></span>
      <button class="primary" onclick={() => (joinScreen = true)}>Show join screen</button>
    </header>
    {#if st.driverError}
      <p class="banner error">Gamepad driver problem: {st.driverError}</p>
    {:else if st.driver === "fake"}
      <p class="banner warn">
        Running with KAKETUS_DRIVER=fake: no real controllers are created. Games will not see
        players.
      </p>
    {/if}
    {#if error}<p class="banner error">{error}</p>{/if}
    <main>
      {#if tab === "players"}
        <Players {st} {players} {act} />
      {:else if tab === "layouts"}
        <Layouts {st} {act} />
      {:else}
        <Settings {st} {act} />
      {/if}
    </main>
    <footer class="muted">kaketus {st.version} · driver {st.driver}</footer>
  {/if}
{/if}

<style>
  .center {
    max-width: 360px;
    margin: 15vh auto;
    text-align: center;
  }
  .center form {
    display: flex;
    gap: 0.5em;
  }
  .center input {
    flex: 1;
  }
  header {
    display: flex;
    align-items: center;
    gap: 1em;
    padding: 0.6em 1.2em;
    border-bottom: 1px solid var(--border);
    background: var(--panel);
    flex-wrap: wrap;
  }
  header h1 {
    margin: 0;
    font-size: 1.3em;
  }
  nav {
    display: flex;
    gap: 0.3em;
  }
  nav button {
    border: none;
    background: transparent;
  }
  nav button.active {
    background: var(--bg);
    outline: 1px solid var(--border);
  }
  .count {
    background: var(--border);
    border-radius: 999px;
    padding: 0 0.5em;
    font-size: 0.8em;
    margin-left: 0.3em;
  }
  .spacer {
    flex: 1;
  }
  .dot {
    width: 9px;
    height: 9px;
    border-radius: 50%;
    background: var(--danger);
  }
  .dot.live {
    background: var(--ok);
  }
  .pin b {
    font-size: 1.2em;
    letter-spacing: 0.1em;
  }
  main {
    padding: 1.2em;
    max-width: 1400px;
    margin: 0 auto;
  }
  .banner {
    margin: 0;
    padding: 0.6em 1.2em;
    border-bottom: 1px solid var(--border);
  }
  .banner.warn {
    color: var(--warn);
  }
  footer {
    text-align: center;
    font-size: 0.8em;
    padding: 2em;
  }
</style>
