<script lang="ts">
  import { t } from '$lib/i18n';
  import Icon from '$lib/components/Icon.svelte';

  let currentPassword = $state('');
  let newPassword = $state('');
  let confirmPassword = $state('');
  let loading = $state(false);
  let error = $state('');
  let success = $state('');

  function handleSubmit(e: Event) {
    e.preventDefault();
    error = '';
    success = '';
    if (newPassword !== confirmPassword) {
      error = $t('common.passwordsDoNotMatch');
      return;
    }
    loading = true;
    setTimeout(() => {
      loading = false;
      success = $t('settings.updated');
      currentPassword = '';
      newPassword = '';
      confirmPassword = '';
    }, 400);
  }
</script>

<svelte:head>
  <title>{$t('settings.changePassword')} - Verdant</title>
</svelte:head>

<div class="mx-auto max-w-md space-y-5 v-settle">
  <div>
    <a href="/settings" class="inline-flex items-center gap-1.5 text-[14px] text-[var(--text-secondary)] hover:text-[var(--accent)] mb-2">
      <Icon name="arrow-left" size={16} />
      <span>Back to Settings</span>
    </a>
    <h1 class="font-editorial text-[26px] font-medium text-[var(--text-primary)]">
      {$t('settings.changePassword')}
    </h1>
    <p class="mt-1 text-[14px] text-[var(--text-secondary)]">
      Update your account password with a strong combination.
    </p>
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
      <label for="current_password" class="block text-[13.5px] font-medium text-[var(--text-primary)] mb-1">{$t('settings.currentPassword')}</label>
      <input id="current_password" type="password" required bind:value={currentPassword} class="v-input min-h-[46px]" />
    </div>

    <div>
      <label for="new_password" class="block text-[13.5px] font-medium text-[var(--text-primary)] mb-1">{$t('settings.newPassword')}</label>
      <input id="new_password" type="password" required minlength="6" bind:value={newPassword} class="v-input min-h-[46px]" />
    </div>

    <div>
      <label for="confirm_password" class="block text-[13.5px] font-medium text-[var(--text-primary)] mb-1">{$t('settings.confirmNewPassword')}</label>
      <input id="confirm_password" type="password" required minlength="6" bind:value={confirmPassword} class="v-input min-h-[46px]" />
    </div>

    <div class="flex justify-end gap-2.5 pt-2">
      <a href="/settings" class="v-btn-secondary v-press min-h-[44px] px-4">{$t('common.cancel')}</a>
      <button type="submit" disabled={loading} class="v-btn-primary v-press min-h-[44px] px-4">
        <Icon name="check-circle" size={16} />
        <span>{loading ? '...' : $t('common.save')}</span>
      </button>
    </div>
  </form>
</div>
