<script lang="ts">
  import { t } from '$lib/i18n';
  import Icon from '$lib/components/Icon.svelte';

  let email = $state('');
  let loading = $state(false);
  let success = $state('');

  function handleSubmit(e: Event) {
    e.preventDefault();
    success = '';
    loading = true;
    setTimeout(() => {
      loading = false;
      success = $t('auth.resetLinkSent');
    }, 400);
  }
</script>

<svelte:head>
  <title>{$t('auth.forgotPassword')} - Verdant</title>
</svelte:head>

<div class="min-h-screen w-full flex items-center justify-center bg-[var(--bg-page)] px-4 py-12">
  <div class="w-full max-w-md space-y-5">
    <div class="flex flex-col items-center gap-2 text-center">
      <div class="flex h-12 w-12 items-center justify-center rounded-xl bg-[var(--accent)] text-[var(--accent-fg)]">
        <Icon name="mail" size={24} />
      </div>
      <h1 class="font-editorial text-[26px] font-medium text-[var(--text-primary)]">
        {$t('auth.forgotPassword')}
      </h1>
      <p class="text-[14px] text-[var(--text-secondary)]">
        Enter your registered email address to receive password reset instructions.
      </p>
    </div>

    {#if success}
      <div role="status" class="rounded-lg border border-[color-mix(in_srgb,var(--status-ok-text)_30%,transparent)] bg-[var(--status-ok-bg)] p-3.5 text-[13.5px] text-[var(--status-ok-text)]">
        {success}
      </div>
    {/if}

    <form onsubmit={handleSubmit} class="v-card p-6 space-y-4">
      <div>
        <label for="email" class="block text-[13.5px] font-medium text-[var(--text-primary)] mb-1">{$t('common.email')}</label>
        <input id="email" type="email" required bind:value={email} placeholder="name@example.com" class="v-input min-h-[46px]" />
      </div>

      <button type="submit" disabled={loading} class="v-btn-primary v-press w-full min-h-[46px] justify-center text-[14.5px]">
        {loading ? '...' : $t('auth.sendResetLink')}
      </button>
    </form>

    <div class="space-y-1.5 text-center text-[13.5px] text-[var(--text-secondary)]">
      <p>
        {$t('auth.dontHaveAccount')}
        <a href="/auth/register" class="font-semibold text-[var(--accent)] hover:underline ml-1">{$t('auth.registerLink')}</a>
      </p>
      <p>
        {$t('auth.alreadyHaveAccount')}
        <a href="/login" class="font-semibold text-[var(--accent)] hover:underline ml-1">{$t('auth.loginLink')}</a>
      </p>
    </div>
  </div>
</div>
