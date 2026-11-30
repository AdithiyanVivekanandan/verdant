<script lang="ts">
  import Icon from '../Icon.svelte';
  import VerdantLogo from '../VerdantLogo.svelte';
  import { t, currentLanguage, setLanguage } from '$lib/i18n';
  import { pt } from '$lib/plainLanguage';
  import { clearAuthSession } from '$lib/api';
  import { page } from '$app/stores';

  interface Props {
    collapsed?: boolean;
    onToggle?: () => void;
  }

  let { collapsed = false, onToggle }: Props = $props();

  let copy = $derived(pt($currentLanguage));

  let navItems = $derived([
    { href: '/', icon: 'home', label: copy.navHome },
    { href: '/fields', icon: 'layers', label: copy.navFields },
    { href: '/guidance', icon: 'droplets', label: copy.navWatering },
    { href: '/weather', icon: 'cloud-rain', label: copy.navWeather },
    { href: '/reports', icon: 'bar-chart', label: copy.navReports },
    { href: '/readings', icon: 'clipboard-list', label: copy.navRecord },
    { href: '/chat', icon: 'message-square', label: $currentLanguage === 'hi' ? 'चैट थ्रेड्स' : $currentLanguage === 'kn' ? 'ಚಾಟ್‌ಗಳು' : $currentLanguage === 'ta' ? 'உரையாடல்கள்' : 'Chat threads' }
  ]);

  let bottomItems = $derived([
    { href: '/settings', icon: 'settings', label: copy.navSettings },
    { href: '/settings/diagnostics', icon: 'cpu', label: $currentLanguage === 'hi' ? 'सिस्टम जाँच' : $currentLanguage === 'kn' ? 'ಸಿಸ್ಟಮ್ ಸ್ಥಿತಿ' : $currentLanguage === 'ta' ? 'அமைப்பு நிலை' : 'System status', dot: true },
    { href: '/help', icon: 'help-circle', label: copy.navHelp }
  ]);

  function isItemActive(pathname: string, href: string) {
    if (href === '/') return pathname === '/' || pathname === '/dashboard';
    if (href === '/fields') return pathname === '/fields' || /^\/fields\/\d+/.test(pathname);
    if (href === '/settings') return pathname === href;
    return pathname === href || pathname.startsWith(`${href}/`);
  }

  function handleSignOut() {
    clearAuthSession();
    if (typeof window !== 'undefined') {
      window.location.href = '/login';
    }
  }
</script>

<aside
  class="hidden md:flex flex-col sticky top-0 h-[100dvh] shrink-0 bg-[var(--bg-card)] border-r border-[var(--border-hairline)] transition-[width] duration-200 z-40 overflow-hidden {collapsed ? 'w-[72px]' : 'w-[248px]'}"
  aria-label={$t('nav.mainNavigation')}
>
  <div class="flex items-center justify-between h-14 px-4 border-b border-[var(--border-hairline)] shrink-0">
    <a href="/" class="flex items-center min-w-0">
      <VerdantLogo size={28} showWordmark={!collapsed} wordmarkClass="text-[20px]" />
    </a>

    {#if onToggle}
      <button
        type="button"
        onclick={onToggle}
        class="p-2 rounded-lg text-[var(--text-muted)] hover:text-[var(--text-primary)] hover:bg-[var(--bg-raised)] transition-colors cursor-pointer"
        aria-label={collapsed ? 'Expand sidebar' : 'Collapse sidebar'}
      >
        <Icon name={collapsed ? 'chevron-right' : 'chevron-left'} size={15} />
      </button>
    {/if}
  </div>

  <nav class="relative flex-1 px-3 py-3 space-y-1 overflow-y-auto">
    {#each navItems as item}
      {@const active = isItemActive($page.url.pathname, item.href)}
      <a
        href={item.href}
        class="flex items-center gap-2.5 min-h-[42px] px-3 rounded-xl text-[13.5px] transition-colors {active
          ? 'bg-[var(--accent-soft)] text-[var(--accent)] font-semibold'
          : 'text-[var(--text-secondary)] font-medium hover:bg-[var(--bg-raised)] hover:text-[var(--text-primary)]'}"
        title={collapsed ? item.label : undefined}
        aria-current={active ? 'page' : undefined}
      >
        <Icon name={item.icon} size={17} strokeWidth={active ? 1.9 : 1.5} class={active ? 'text-[var(--accent)]' : 'text-[var(--text-muted)]'} />
        {#if !collapsed}
          <span class="truncate">{item.label}</span>
        {/if}
      </a>
    {/each}

    <div class="pt-3">
      <a
        href="/fields/new"
        class="v-btn-primary w-full justify-center min-h-[44px] px-3 text-[13.5px] shadow-xs"
        title={collapsed ? ($currentLanguage === 'hi' ? 'नया खेत जोड़ें' : $currentLanguage === 'kn' ? 'ಹೊಸ ಹೊಲ ಸೇರಿಸಿ' : 'Add a field') : undefined}
      >
        <Icon name="plus" size={16} />
        {#if !collapsed}
          <span>{$currentLanguage === 'hi' ? 'नया खेत जोड़ें' : $currentLanguage === 'kn' ? 'ಹೊಸ ಹೊಲ ಸೇರಿಸಿ' : 'Add a field'}</span>
        {/if}
      </a>
    </div>

    <!-- Subtle editorial hillside silhouette accent like the design language -->
    {#if !collapsed}
      <div class="pointer-events-none select-none pt-6 opacity-[0.42] dark:opacity-[0.22]" aria-hidden="true">
        <svg viewBox="0 0 220 96" class="w-full h-24" preserveAspectRatio="none">
          <path d="M0 78 C55 58 125 60 220 44 L220 96 L0 96 Z" fill="#C8DEC8" />
          <path d="M0 84 C65 72 135 50 220 58 L220 96 L0 96 Z" fill="#B5D1B6" />
          <path d="M0 78 C55 58 125 60 220 44" fill="none" stroke="#FAF8F2" stroke-width="1.2" opacity="0.7" />
        </svg>
      </div>
    {/if}
  </nav>

  <div class="px-3 py-3 border-t border-[var(--border-hairline)] space-y-1 shrink-0 bg-[var(--bg-card)]">
    {#each bottomItems as item}
      {@const active = isItemActive($page.url.pathname, item.href)}
      <a
        href={item.href}
        class="flex items-center justify-between gap-2 min-h-[38px] px-3 rounded-xl text-[13px] transition-colors {active
          ? 'bg-[var(--accent-soft)] text-[var(--accent)] font-semibold'
          : 'text-[var(--text-secondary)] font-medium hover:bg-[var(--bg-raised)] hover:text-[var(--text-primary)]'}"
        title={collapsed ? item.label : undefined}
      >
        <span class="flex items-center gap-2.5 min-w-0">
          <Icon name={item.icon} size={16} class={active ? 'text-[var(--accent)]' : 'text-[var(--text-muted)]'} />
          {#if !collapsed}
            <span class="truncate">{item.label}</span>
          {/if}
        </span>
        {#if item.dot && !collapsed}
          <span class="h-2 w-2 rounded-full bg-emerald-500 shrink-0" aria-hidden="true"></span>
        {/if}
      </a>
    {/each}

    {#if !collapsed}
      <div class="pt-2 px-1">
        <label class="flex items-center gap-2 min-h-[40px] px-2.5 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-page)] text-[12px] text-[var(--text-secondary)]">
          <Icon name="globe" size={14} class="text-[var(--text-muted)] shrink-0" />
          <select
            value={$currentLanguage}
            onchange={(e) => setLanguage((e.target as HTMLSelectElement).value as any)}
            class="bg-transparent text-[13px] font-medium text-[var(--text-primary)] focus:outline-none w-full cursor-pointer"
            aria-label="Language"
          >
            <option value="en">English</option>
            <option value="hi">हिंदी (Hindi)</option>
            <option value="kn">ಕನ್ನಡ (Kannada)</option>
            <option value="ta">தமிழ் (Tamil)</option>
          </select>
        </label>
      </div>
    {/if}

    <button
      type="button"
      onclick={handleSignOut}
      class="flex items-center gap-2.5 w-full min-h-[38px] px-3 mt-1 rounded-xl text-[13px] font-medium text-[var(--status-danger-text)] hover:bg-[var(--status-danger-bg)] transition-colors cursor-pointer"
      title={collapsed ? 'Sign out' : undefined}
    >
      <Icon name="log-out" size={16} />
      {#if !collapsed}
        <span>{$currentLanguage === 'hi' ? 'बाहर निकलें' : $currentLanguage === 'kn' ? 'ಸೈನ್ ಔಟ್' : $currentLanguage === 'ta' ? 'வெளியேறு' : 'Sign out'}</span>
      {/if}
    </button>
  </div>
</aside>
