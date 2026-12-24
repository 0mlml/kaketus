<script lang="ts">
  import { slotColor } from "../lib/protocol";
  import type { AdminState, PlayerInfo } from "./api";

  interface Props {
    st: AdminState;
    players: PlayerInfo[];
    onclose: () => void;
  }
  let { st, players, onclose }: Props = $props();

  // Bust the cache when the PIN or URL changes.
  const qr = $derived(`/api/admin/qr.png?size=640&v=${encodeURIComponent(st.joinUrlWithPin)}`);
  const display = $derived(st.joinUrl.replace(/^https?:\/\//, ""));

  function fullscreen() {
    if (document.fullscreenElement) document.exitFullscreen();
    else document.documentElement.requestFullscreen().catch(() => {});
  }
</script>

<svelte:window onkeydown={(e) => e.key === "Escape" && !document.fullscreenElement && onclose()} />

<div class="join">
  <div class="tools">
    <button onclick={fullscreen}>Fullscreen</button>
    <button onclick={onclose}>Close</button>
  </div>
  <div class="main">
    <img src={qr} alt="QR code to join" />
    <div class="text">
      <h1>Join with your phone</h1>
      <p class="step">Scan the code, or open</p>
      <p class="url">{display}</p>
      <p class="step">PIN</p>
      <p class="pin">{st.settings.pin}</p>
      {#if st.settings.joinLocked}<p class="locked">Joining is locked</p>{/if}
    </div>
  </div>
  <div class="players">
    {#each players as p (p.id)}
      <span class={["chip", { away: !p.connected }]} style:--c={slotColor(p.slot)}>
        <b>P{p.slot}</b>
        {p.name}
      </span>
    {:else}
      <span class="muted">Waiting for players…</span>
    {/each}
  </div>
</div>

<style>
  .join {
    position: fixed;
    inset: 0;
    background: var(--bg);
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 4vh;
    padding: 4vh 4vw;
  }
  .tools {
    position: absolute;
    top: 1em;
    right: 1em;
    display: flex;
    gap: 0.5em;
    opacity: 0.4;
  }
  .tools:hover {
    opacity: 1;
  }
  .main {
    display: flex;
    align-items: center;
    gap: 6vw;
  }
  img {
    width: min(42vh, 40vw);
    height: auto;
    border-radius: 16px;
    background: #fff;
    padding: 12px;
    image-rendering: pixelated;
  }
  h1 {
    font-size: 5vh;
    margin: 0 0 2vh;
  }
  .step {
    color: var(--muted);
    font-size: 2.6vh;
    margin: 1.5vh 0 0;
  }
  .url {
    font-size: 4.5vh;
    font-weight: 700;
    margin: 0;
    font-family: ui-monospace, monospace;
  }
  .pin {
    font-size: 11vh;
    font-weight: 800;
    letter-spacing: 0.15em;
    margin: 0;
    line-height: 1;
  }
  .locked {
    color: var(--warn);
    font-size: 3vh;
  }
  .players {
    display: flex;
    flex-wrap: wrap;
    gap: 1.2vh;
    justify-content: center;
    font-size: 3vh;
  }
  .chip {
    border: 3px solid var(--c);
    border-radius: 999px;
    padding: 0.3em 0.9em;
  }
  .chip b {
    color: var(--c);
  }
  .chip.away {
    opacity: 0.45;
  }
</style>
