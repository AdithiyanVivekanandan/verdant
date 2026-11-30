<script lang="ts">
  interface Props {
    children?: import('svelte').Snippet;
  }

  let { children }: Props = $props();
</script>

<div class="relative w-full min-w-0 flex-1 bg-[var(--bg-page)]">
  <main id="main" class="mx-auto w-full max-w-[1440px] px-4 sm:px-6 lg:px-8 py-6 pb-24 md:pb-12">
    {#if children}{@render children()}{/if}
  </main>
</div>
