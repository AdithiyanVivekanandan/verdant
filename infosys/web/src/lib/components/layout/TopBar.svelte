<script lang="ts">
  import Icon from '../Icon.svelte';
  import VerdantLogo from '../VerdantLogo.svelte';
  import { currentLanguage, setLanguage } from '$lib/i18n';
  import { pt } from '$lib/plainLanguage';
  import { onMount } from 'svelte';
  import { api } from '$lib/api';
  import { openAssistant } from '$lib/stores/assistant';
  import type { Profile, Alert } from '$lib/types';

  interface Props {
    pageTitle?: string;
    breadcrumb?: string;
    onToggleDrawer?: () => void;
  }

  let { pageTitle = '', breadcrumb = '', onToggleDrawer }: Props = $props();

  let isDark = $state(false);
  let profile: Profile | null = $state(null);
  let alerts: Alert[] = $state([]);
  let showAlerts = $state(false);

  let copy = $derived(pt($currentLanguage));

  onMount(() => {
    isDark = document.documentElement.classList.contains('dark');
    api.get<Profile>('/api/v1/auth/me').then((p) => (profile = p)).catch(() => (profile = null));
    api.get<Alert[]>('/api/v1/dashboard/alerts').then((list) => (alerts = Array.isArray(list) ? list : [])).catch(() => (alerts = []));
  });

  function toggleTheme() {
    const next = !document.documentElement.classList.contains('dark');
    document.documentElement.classList.toggle('dark', next);
    try {
      localStorage.setItem('theme', next ? 'dark' : 'light');
    } catch {}
    isDark = next;
  }

  let initials = $derived.by(() => {
    const raw = (profile?.full_name || profile?.email || 'R1').trim();
    const parts = raw.split(/\s+/).filter(Boolean);
    if (parts.length >= 2) return (parts[0][0] + parts[1][0]).toUpperCase();
    return raw.slice(0, 2).toUpperCase();
  });

  let unreadCount = $derived(alerts.length);
</script>

<header
  class="sticky top-0 z-30 flex min-h-[56px] pt-[env(safe-area-inset-top)] w-full shrink-0 items-center justify-between gap-2 px-3 sm:px-6 lg:px-8 bg-[var(--bg-page)]/94 backdrop-blur-md border-b border-[var(--border-hairline)] transition-colors select-none"
>
  <div class="flex items-center gap-2 min-w-0">
    {#if onToggleDrawer}
      <button
        type="button"
        onclick={onToggleDrawer}
        class="md:hidden flex h-11 w-11 shrink-0 items-center justify-center rounded-xl text-[var(--text-primary)] hover:bg-[var(--bg-raised)] v-press cursor-pointer"
        aria-label="Open menu"
      >
        <Icon name="menu" size={20} />
      </button>
    {/if}

    <a href="/" aria-label={copy.navHome} class="md:hidden inline-flex items-center min-w-0 v-press">
      <VerdantLogo size={26} wordmarkClass="text-[20px]" />
    </a>

    {#if breadcrumb}
      <span class="hidden md:inline text-[13px] text-[var(--text-secondary)] font-medium truncate">{breadcrumb}</span>
    {:else if pageTitle}
      <span class="hidden md:inline text-[15px] text-[var(--text-primary)] font-semibold truncate">{pageTitle}</span>
    {/if}
  </div>

  <div class="flex items-center gap-1.5 sm:gap-2 shrink-0">
    <!-- Quick Outdoor Language Switch Pill (EN / हिं / ಕ) -->
    <div
      class="hidden sm:inline-flex items-center rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-card)] p-0.5"
      role="group"
      aria-label="Language"
    >
      {#each [
        { code: 'en', label: 'EN' },
        { code: 'hi', label: 'हिं' },
        { code: 'kn', label: 'ಕ' },
        { code: 'ta', label: 'த' }
      ] as opt}
        <button
          type="button"
          onclick={() => setLanguage(opt.code as any)}
          class="min-h-[34px] min-w-[32px] px-2.5 rounded-lg text-[12px] font-semibold transition-colors cursor-pointer {$currentLanguage === opt.code
            ? 'bg-[var(--accent)] text-[var(--accent-fg)]'
            : 'text-[var(--text-secondary)] hover:text-[var(--text-primary)]'}"
          aria-pressed={$currentLanguage === opt.code}
        >
          {opt.label}
        </button>
      {/each}
    </div>

    <button
      type="button"
      onclick={() => openAssistant()}
      class="hidden md:inline-flex items-center gap-2 min-h-[40px] px-3.5 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-card)] text-[13.5px] font-medium text-[var(--text-primary)] hover:border-[var(--accent)] hover:text-[var(--accent)] v-press cursor-pointer"
      aria-label={copy.talkToVerdant}
    >
      <Icon name="mic" size={15} class="text-[var(--accent)]" />
      <span>{copy.talkToVerdant}</span>
    </button>

    <button
      type="button"
      onclick={toggleTheme}
      class="hidden sm:flex h-10 w-10 items-center justify-center rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-card)] text-[var(--text-secondary)] hover:text-[var(--text-primary)] hover:bg-[var(--bg-raised)] v-press cursor-pointer"
      aria-label="Toggle theme"
      title={isDark ? 'Switch to light theme' : 'Switch to dark theme'}
    >
      <Icon name={isDark ? 'sun' : 'moon'} size={16} />
    </button>

    <div class="relative">
      <button
        type="button"
        onclick={() => (showAlerts = !showAlerts)}
        class="relative flex h-10 w-10 items-center justify-center rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-card)] text-[var(--text-secondary)] hover:text-[var(--text-primary)] hover:bg-[var(--bg-raised)] v-press cursor-pointer"
        aria-label="Field alerts"
      >
        <Icon name="bell" size={17} />
        {#if unreadCount > 0}
          <span class="absolute -top-1 -right-1 min-w-[18px] h-[18px] px-1 rounded-full bg-[var(--status-danger-text)] text-white text-[10.5px] font-mono font-semibold flex items-center justify-center">
            {unreadCount > 9 ? '9+' : unreadCount}
          </span>
        {/if}
      </button>

      {#if showAlerts}
        <div
          class="fixed inset-0 z-40"
          onclick={() => (showAlerts = false)}
          role="presentation"
        ></div>
        <div class="absolute right-0 mt-2 w-[min(320px,calc(100vw-24px))] z-50 v-card p-3 shadow-lg">
          <div class="flex items-center justify-between pb-2 mb-2 border-b border-[var(--border-hairline)]">
            <span class="text-[13px] font-semibold text-[var(--text-primary)]">
              {$currentLanguage === 'hi' ? `खेत सूचनाएं (${unreadCount})` : $currentLanguage === 'kn' ? `ಹೊಲದ ಸೂಚನೆಗಳು (${unreadCount})` : `Field reminders (${unreadCount})`}
            </span>
            <a href="/guidance" onclick={() => (showAlerts = false)} class="text-[12px] font-medium text-[var(--accent)] hover:underline">
              {copy.navWatering}
            </a>
          </div>
          {#if alerts.length === 0}
            <p class="text-[12px] text-[var(--text-muted)] py-3 text-center">
              {$currentLanguage === 'hi' ? 'अभी कोई जरूरी सूचना नहीं है।' : $currentLanguage === 'kn' ? 'ಈಗ ಯಾವುದೇ ತುರ್ತು ಸೂಚನೆ ಇಲ್ಲ.' : 'Nothing urgent right now.'}
            </p>
          {:else}
            <div class="space-y-2 max-h-64 overflow-y-auto">
              {#each alerts.slice(0, 6) as alert}
                <a
                  href={`/fields/${alert.field_id}`}
                  onclick={() => (showAlerts = false)}
                  class="block rounded-lg p-2.5 hover:bg-[var(--bg-raised)] border border-[var(--border-hairline)] transition-colors"
                >
                  <div class="flex items-center justify-between gap-2">
                    <span class="text-[12.5px] font-semibold text-[var(--text-primary)] truncate">{alert.field_name}</span>
                  </div>
                  <p class="text-[12px] text-[var(--text-secondary)] mt-0.5 line-clamp-2">{alert.message}</p>
                </a>
              {/each}
            </div>
          {/if}
        </div>
      {/if}
    </div>

    <a
      href="/settings"
      class="flex items-center justify-center rounded-full border border-[var(--border-hairline)] bg-[var(--accent)] text-[var(--accent-fg)] h-10 w-10 text-[12px] font-bold hover:opacity-90 transition-opacity shrink-0"
      aria-label={copy.navSettings}
      title={profile?.full_name || 'Account settings'}
    >
      {initials}
    </a>
  </div>
</header>
