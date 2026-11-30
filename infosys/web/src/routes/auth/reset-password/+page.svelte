<script lang="ts">
  import { t } from '$lib/i18n';
  import { goto } from '$app/navigation';
  import Icon from '$lib/components/Icon.svelte';

  let password = $state('');
  let confirmPassword = $state('');
  let loading = $state(false);
  let error = $state('');
  let success = $state('');

  function handleSubmit(e: Event) {
    e.preventDefault();
    error = '';
    success = '';
    if (password !== confirmPassword) {
      error = $t('common.passwordsDoNotMatch');
      return;
    }
    loading = true;
    setTimeout(() => {
      loading = false;
      success = 'Password reset successfully. Redirecting to login…';
      setTimeout(() => goto('/login'), 900);
    }, 400);
  }
</script>

<svelte:head>
  <title>{$t('auth.resetPassword')} - Verdant</title>
</svelte:head>

<div class="min-h-screen w-full flex items-center justify-center bg-[var(--bg-page)] px-4 py-12">
  <div class="w-full max-w-md space-y-5">
    <div class="flex flex-col items-center gap-2 text-center">
      <div class="flex h-12 w-12 items-center justify-center rounded-xl bg-[var(--accent)] text-[var(--accent-fg)]">
        <Icon name="lock" size={24} />
      </div>
      <h1 class="font-editorial text-[26px] font-medium text-[var(--text-primary)]">
        {$t('auth.resetPassword')}
      </h1>
      <p class="text-[14px] text-[var(--text-secondary)]">Enter your new password below.</p>
    </div>

    {#if error}
      <div role="alert" class="rounded-lg border border-[color-mix(in_srgb,var(--status-danger-text)_30%,transparent)] bg-[var(--status-danger-bg)] p-3.5 text-[13.5px] text-[var(--status-danger-text)]">
        {error}
      </div>
    {/if}
    {#if success}
      <div role="status" class="rounded-lg border border-[color-mix(in_srgb,var(--status-ok-text)_30%,transparent)] bg-[var(--status-ok-bg)] p-3.5 text-[13.5px] text-[var(--status-ok-text)]">
        {success}
      </div>
    {/if}

    <form onsubmit={handleSubmit} class="v-card p-6 space-y-4">
      <div>
        <label for="password" class="block text-[13.5px] font-medium text-[var(--text-primary)] mb-1">{$t('auth.password')}</label>
        <input id="password" type="password" required minlength="6" bind:value={password} placeholder="New password" class="v-input min-h-[46px]" />
      </div>

      <div>
        <label for="confirm_password" class="block text-[13.5px] font-medium text-[var(--text-primary)] mb-1">{$t('auth.confirmPassword')}</label>
        <input id="confirm_password" type="password" required minlength="6" bind:value={confirmPassword} placeholder="Confirm new password" class="v-input min-h-[46px]" />
      </div>

      <button type="submit" disabled={loading} class="v-btn-primary v-press w-full min-h-[46px] justify-center text-[14.5px]">
        {loading ? '...' : $t('auth.resetPassword')}
      </button>
    </form>

    <p class="text-center text-[13.5px] text-[var(--text-secondary)]">
      Remembered your password?
      <a href="/login" class="font-semibold text-[var(--accent)] hover:underline ml-1">{$t('auth.loginLink')}</a>
    </p>
  </div>
</div>
