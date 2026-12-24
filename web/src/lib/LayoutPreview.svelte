<script lang="ts">
  import ControlView from "./ControlView.svelte";
  import { controlRect, type Layout } from "./layout";

  let { layout }: { layout: Layout } = $props();
  const ratio = $derived(layout.orientation === "portrait" ? 9 / 19.5 : 19.5 / 9);
  let W = $state(0);
  let H = $state(0);
</script>

<div
  class="preview"
  style:aspect-ratio={ratio}
  bind:clientWidth={W}
  bind:clientHeight={H}
  aria-hidden="true"
>
  {#if W > 0}
    {#each layout.controls as c (c.id)}
      <ControlView control={c} rect={controlRect(c, W, H)} />
    {/each}
  {/if}
</div>

<style>
  .preview {
    position: relative;
    width: 100%;
    max-height: 160px;
    border: 1px solid var(--border);
    border-radius: 10px;
    background: var(--bg);
    overflow: hidden;
    pointer-events: none;
    font-size: 0;
  }
  .preview :global(.btn) {
    border-width: 2px;
  }
  .preview :global(.base),
  .preview :global(.knob),
  .preview :global(.arm) {
    border-width: 2px;
  }
</style>
