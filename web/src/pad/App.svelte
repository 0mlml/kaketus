<script lang="ts">
  import { onMount } from "svelte";
  import Controller from "./Controller.svelte";
  import Customize from "./Customize.svelte";
  import { PadConnection, type Status } from "./connection";
  import {
    applyOverrides,
    clearOlderOverrides,
    hadOlderOverrides,
    loadOverrides,
    type Layout,
    type Overrides,
  } from "../lib/layout";
  import { slotColor } from "../lib/protocol";

  const NAME_KEY = "kaketus.name";
  const PIN_KEY = "kaketus.pin";
  const HAPTICS_KEY = "kaketus.haptics";

  // PIN from the QR code link; removed from the address bar so it is not
  // bookmarked or saved with a home-screen shortcut.
  const params = new URLSearchParams(location.search);
  const urlPin = params.get("pin");
  if (urlPin) {
    params.delete("pin");
    const q = params.toString();
    history.replaceState(null, "", location.pathname + (q ? "?" + q : "") + location.hash);
  }

  let name = $state(localStorage.getItem(NAME_KEY) ?? "");
  let pin = $state(urlPin ?? localStorage.getItem(PIN_KEY) ?? "");
  let haptics = $state(localStorage.getItem(HAPTICS_KEY) !== "0");

  let status = $state<Status>({ kind: "idle" });
  let everJoined = $state(false);
  let slot = $state(0);
  let layout = $state<Layout | null>(null);
  let overrides = $state<Overrides>({});
  let rtt = $state<number | null>(null);
  let menuOpen = $state(false);
  let customizing = $state(false);
  let notice = $state("");
  let portrait = $state(window.matchMedia("(orientation: portrait)").matches);
  let ignoreRotate = $state(false);
  let isFullscreen = $state(!!document.fullscreenElement);
  let controller: ReturnType<typeof Controller> | undefined = $state();

  const controls = $derived(layout ? applyOverrides(layout.controls, overrides) : []);
  const wrongOrientation = $derived(
    !!layout &&
      layout.orientation !== "any" &&
      (layout.orientation === "landscape") === portrait &&
      !ignoreRotate,
  );
  const canFullscreen = !!document.documentElement.requestFullscreen;

  const conn = new PadConnection(
    {
      status: (s) => {
        status = s;
        if (s.kind === "joined") everJoined = true;
        if (s.kind === "kicked" || s.kind === "refused") {
          everJoined = false;
          menuOpen = customizing = false;
        }
      },
      welcome: (w) => {
        slot = w.slot;
        name = w.name;
        localStorage.setItem(NAME_KEY, w.name);
        if (pin) localStorage.setItem(PIN_KEY, pin);
      },
      layout: (l) => {
        if (layout && (layout.id !== l.id || layout.version !== l.version)) customizing = false;
        if (hadOlderOverrides(l)) {
          notice = "The host changed this layout, so your customizations were reset.";
          clearOlderOverrides(l);
        }
        layout = l;
        overrides = loadOverrides(l);
      },
      player: (s, n) => {
        slot = s;
        name = n;
      },
      rumble: (strong, weak, ms) => {
        if (!navigator.vibrate) return;
        navigator.vibrate(Math.max(strong, weak) > 0.05 ? Math.min(ms, 2000) : 0);
      },
      rtt: (ms) => (rtt = Math.round(ms)),
    },
    { pin: "", name: "" }, // set by join()
  );

  function join(e?: Event) {
    e?.preventDefault();
    name = name.trim();
    localStorage.setItem(NAME_KEY, name);
    conn.setCreds({ pin: pin.trim(), name });
    conn.start();
  }

  function leave() {
    menuOpen = false;
    conn.stop();
    PadConnection.forget();
    everJoined = false;
    layout = null;
  }

  async function toggleFullscreen() {
    menuOpen = false;
    try {
      if (document.fullscreenElement) {
        await document.exitFullscreen();
        return;
      }
      await document.documentElement.requestFullscreen({ navigationUI: "hide" });
      const o = layout?.orientation;
      const orientation = screen.orientation as ScreenOrientation & {
        lock?: (o: string) => Promise<void>;
      };
      if (o && o !== "any") await orientation.lock?.(o).catch(() => {});
    } catch {
      /* not supported (e.g. iPhone Safari) */
    }
  }

  function rename() {
    menuOpen = false;
    const n = prompt("Your name", name)?.trim();
    if (n) {
      name = n;
      localStorage.setItem(NAME_KEY, n);
      conn.rename(n);
    }
  }

  function toggleHaptics() {
    haptics = !haptics;
    localStorage.setItem(HAPTICS_KEY, haptics ? "1" : "0");
  }

  // Keep the screen on while playing (secure contexts only).
  let wakeLock: WakeLockSentinel | null = null;
  async function requestWakeLock() {
    if (!("wakeLock" in navigator) || document.visibilityState !== "visible") return;
    try {
      wakeLock = await navigator.wakeLock.request("screen");
    } catch {
      wakeLock = null;
    }
  }
  $effect(() => {
    if (status.kind === "joined") requestWakeLock();
  });

  onMount(() => {
    const mq = window.matchMedia("(orientation: portrait)");
    const onOrient = () => (portrait = mq.matches);
    mq.addEventListener("change", onOrient);
    const onFs = () => (isFullscreen = !!document.fullscreenElement);
    document.addEventListener("fullscreenchange", onFs);
    const onVis = () => {
      if (document.visibilityState === "hidden") {
        // Phone locked or app switched: never leave a button stuck down.
        controller?.releaseAll();
      } else {
        conn.nudge();
        if (status.kind === "joined") requestWakeLock();
      }
    };
    document.addEventListener("visibilitychange", onVis);

    // Resume a previous session (page reload) or auto-join from a QR link.
    if (PadConnection.hasToken() || (urlPin && name)) join();

    return () => {
      mq.removeEventListener("change", onOrient);
      document.removeEventListener("fullscreenchange", onFs);
      document.removeEventListener("visibilitychange", onVis);
      wakeLock?.release();
      conn.stop();
    };
  });
</script>

{#if everJoined && layout}
  <main class="play">
    <Controller bind:this={controller} {controls} {haptics} onstate={(s) => conn.setState(s)} />

    <header style:--slot={slotColor(slot)}>
      <span class="slot">P{slot}</span>
      <span class="name">{name}</span>
      {#if status.kind === "connecting"}
        <span class="warn">reconnecting…</span>
      {:else if rtt !== null}
        <span class={["rtt", { bad: rtt > 80 }]}>{rtt} ms</span>
      {/if}
      <button class="menu-btn" onclick={() => (menuOpen = true)} aria-label="Menu">☰</button>
    </header>

    {#if notice}
      <button class="notice" onclick={() => (notice = "")}>{notice} <b>OK</b></button>
    {/if}

    {#if menuOpen}
      <div class="overlay" role="dialog" aria-label="Menu">
        <div class="menu">
          <h2 style:color={slotColor(slot)}>Player {slot}</h2>
          {#if canFullscreen}
            <button onclick={toggleFullscreen}>
              {isFullscreen ? "Exit fullscreen" : "Fullscreen"}
            </button>
          {:else}
            <p class="muted small">
              For fullscreen on iPhone, use Share → Add to Home Screen (needs HTTPS).
            </p>
          {/if}
          {#if layout.allowCustomization}
            <button
              onclick={() => {
                menuOpen = false;
                customizing = true;
              }}
            >
              Customize layout
            </button>
          {/if}
          {#if "vibrate" in navigator}
            <button onclick={toggleHaptics}>Vibrate on press: {haptics ? "on" : "off"}</button>
          {/if}
          <button onclick={rename}>Change name</button>
          <button class="danger" onclick={leave}>Leave game</button>
          <button class="primary" onclick={() => (menuOpen = false)}>Back to game</button>
          <p class="muted small">Layout: {layout.name}</p>
        </div>
      </div>
    {/if}

    {#if customizing}
      <Customize
        {layout}
        {overrides}
        onclose={(o) => {
          if (o) overrides = o;
          customizing = false;
        }}
      />
    {/if}

    {#if wrongOrientation && !customizing}
      <div class="overlay rotate">
        <div class="phone">📱</div>
        <p>Rotate your phone to {layout.orientation}.</p>
        {#if canFullscreen}
          <button class="primary" onclick={toggleFullscreen}>Go fullscreen</button>
        {/if}
        <button onclick={() => (ignoreRotate = true)}>Use it like this</button>
      </div>
    {/if}
  </main>
{:else}
  <main class="join">
    <h1>kaketus</h1>
    <p class="muted">Use your phone as a game controller.</p>

    {#if status.kind === "kicked"}
      <p class="error">{status.reason}</p>
    {:else if status.kind === "refused"}
      <p class="error">{status.message}</p>
    {/if}

    <form onsubmit={join}>
      <label>
        Your name
        <input bind:value={name} maxlength="24" placeholder="Player" autocomplete="nickname" />
      </label>
      <label>
        Game PIN
        <input
          bind:value={pin}
          inputmode="numeric"
          pattern="[0-9]*"
          maxlength="8"
          placeholder="1234"
          autocomplete="off"
          required={!PadConnection.hasToken()}
        />
      </label>
      <button class="primary" type="submit" disabled={status.kind === "connecting"}>
        {status.kind === "connecting" ? "Connecting…" : "Join"}
      </button>
    </form>
    {#if status.kind === "connecting" && status.attempt > 1}
      <p class="muted small">Can't reach the host. Are you on the same WiFi?</p>
    {/if}
  </main>
{/if}

<style>
  :global(html, body, #app) {
    height: 100%;
    overflow: hidden;
    overscroll-behavior: none;
    -webkit-tap-highlight-color: transparent;
    -webkit-touch-callout: none;
    user-select: none;
    -webkit-user-select: none;
  }
  .play {
    position: fixed;
    inset: 0;
    padding: env(safe-area-inset-top) env(safe-area-inset-right) env(safe-area-inset-bottom)
      env(safe-area-inset-left);
  }
  header {
    position: absolute;
    top: max(4px, env(safe-area-inset-top));
    left: 50%;
    transform: translateX(-50%);
    display: flex;
    align-items: center;
    gap: 0.6em;
    font-size: 13px;
    background: #161b22cc;
    border: 1px solid var(--slot);
    border-radius: 999px;
    padding: 2px 4px 2px 10px;
    white-space: nowrap;
    z-index: 2;
    /* Touches pass through to the controller, except on the menu button. */
    pointer-events: none;
  }
  .slot {
    color: var(--slot);
    font-weight: 800;
  }
  .name {
    max-width: 9em;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .rtt {
    color: var(--muted);
  }
  .rtt.bad,
  .warn {
    color: var(--warn);
  }
  .menu-btn {
    pointer-events: auto;
    border-radius: 999px;
    padding: 0.1em 0.7em;
    border: none;
    background: transparent;
    font-size: 16px;
  }
  .notice {
    position: absolute;
    bottom: 12px;
    left: 50%;
    transform: translateX(-50%);
    z-index: 3;
    max-width: 90%;
    background: #1f2937;
    border-color: var(--warn);
  }
  .overlay {
    position: fixed;
    inset: 0;
    z-index: 10;
    background: #0d1117ee;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 0.8em;
    padding: 1em;
  }
  .menu {
    display: flex;
    flex-direction: column;
    gap: 0.6em;
    width: min(320px, 100%);
    max-height: 100%;
    overflow-y: auto;
  }
  .menu h2 {
    margin: 0 0 0.3em;
    text-align: center;
  }
  .menu button {
    padding: 0.8em;
  }
  .small {
    font-size: 0.85em;
    text-align: center;
  }
  .rotate .phone {
    font-size: 64px;
    animation: rot 1.6s ease-in-out infinite;
  }
  @keyframes rot {
    50% {
      transform: rotate(90deg);
    }
  }
  .join {
    max-width: 360px;
    margin: 0 auto;
    padding: 2em 1.2em;
    height: 100%;
    overflow-y: auto;
  }
  .join h1 {
    margin: 0;
    font-size: 2.4em;
    letter-spacing: -0.02em;
  }
  form {
    display: flex;
    flex-direction: column;
    gap: 1em;
    margin-top: 1.5em;
  }
  label {
    display: flex;
    flex-direction: column;
    gap: 0.3em;
    font-size: 0.9em;
    color: var(--muted);
  }
  label input {
    font-size: 1.3em;
    padding: 0.5em;
    color: var(--text);
  }
  form button {
    font-size: 1.2em;
    padding: 0.7em;
  }
</style>
