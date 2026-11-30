<script lang="ts">
	import Icon from '../Icon.svelte';
	import VerdantLogo from '../VerdantLogo.svelte';
	import { t, currentLanguage, setLanguage } from '$lib/i18n';
	import { pt } from '$lib/plainLanguage';
	import { clearAuthSession } from '$lib/api';
	import { openAssistant } from '$lib/stores/assistant';
	import { page } from '$app/stores';
	import { onMount } from 'svelte';

	interface Props {
		showMoreSheet?: boolean;
		onToggleMoreSheet?: () => void;
	}

	let { showMoreSheet = false, onToggleMoreSheet }: Props = $props();

	let copy = $derived(pt($currentLanguage));
	let isDark = $state(false);

	onMount(() => {
		isDark = document.documentElement.classList.contains('dark');
	});

	function toggleTheme() {
		const next = !document.documentElement.classList.contains('dark');
		document.documentElement.classList.toggle('dark', next);
		try {
			localStorage.setItem('theme', next ? 'dark' : 'light');
		} catch {}
		isDark = next;
	}

	let leftItems = $derived([
		{ href: '/', icon: 'home', label: copy.navHome },
		{ href: '/fields', icon: 'layers', label: copy.navFields }
	]);

	let rightItems = $derived([
		{ href: '/weather', icon: 'cloud-rain', label: copy.navWeather },
		{ href: '/reports', icon: 'bar-chart', label: copy.navReports }
	]);

	let drawerItems = $derived([
		{ href: '/', icon: 'home', label: copy.navHome },
		{ href: '/fields', icon: 'layers', label: copy.navFields },
		{ href: '/guidance', icon: 'droplets', label: copy.navWatering },
		{ href: '/weather', icon: 'cloud-rain', label: copy.navWeather },
		{ href: '/reports', icon: 'bar-chart', label: copy.navReports },
		{ href: '/chat', icon: 'message-square', label: $currentLanguage === 'hi' ? 'चैट थ्रेड्स' : $currentLanguage === 'kn' ? 'ಚಾಟ್‌ಗಳು' : $currentLanguage === 'ta' ? 'உரையாடல்கள்' : 'Chat threads' },
		{ href: '/readings', icon: 'clipboard-list', label: copy.navRecord },
		{ href: '/fields/new', icon: 'plus', label: $currentLanguage === 'hi' ? 'नया खेत जोड़ें' : $currentLanguage === 'kn' ? 'ಹೊಸ ಹೊಲ ಸೇರಿಸಿ' : $currentLanguage === 'ta' ? 'புதிய வயல் சேர்' : 'Add a field' },
		{ href: '/settings', icon: 'settings', label: copy.navSettings },
		{ href: '/settings/diagnostics', icon: 'cpu', label: $currentLanguage === 'hi' ? 'सिस्टम जाँच' : $currentLanguage === 'kn' ? 'ಸಿಸ್ಟಮ್ ಸ್ಥಿತಿ' : $currentLanguage === 'ta' ? 'அமைப்பு நிலை' : 'System status' },
		{ href: '/help', icon: 'help-circle', label: copy.navHelp }
	]);

	function isItemActive(pathname: string, href: string) {
		if (href === '/') return pathname === '/' || pathname === '/dashboard';
		if (href === '/fields') return pathname === '/fields' || /^\/fields\/\d+/.test(pathname);
		return pathname === href || pathname.startsWith(`${href}/`);
	}

	function handleSignOut() {
		clearAuthSession();
		if (typeof window !== 'undefined') {
			window.location.href = '/login';
		}
	}
</script>

<!-- Mobile bottom dock matching mobile reference: Home | Fields | Voice FAB | Weather | Reports -->
<nav class="mobile-bottom-nav" aria-label={$t('nav.mainNavigation')}>
	{#each leftItems as item}
		{@const active = isItemActive($page.url.pathname, item.href)}
		<a href={item.href} class="bottom-action {active ? 'active' : ''}" aria-current={active ? 'page' : undefined}>
			<Icon name={item.icon} size={20} strokeWidth={active ? 2.1 : 1.65} />
			<span class="action-label">{item.label}</span>
		</a>
	{/each}

	<div class="fab-slot">
		<button
			type="button"
			class="voice-fab v-press"
			onclick={() => openAssistant()}
			aria-label={copy.talkToVerdant}
		>
			<Icon name="mic" size={23} strokeWidth={2} />
		</button>
	</div>

	{#each rightItems as item}
		{@const active = isItemActive($page.url.pathname, item.href)}
		<a href={item.href} class="bottom-action {active ? 'active' : ''}" aria-current={active ? 'page' : undefined}>
			<Icon name={item.icon} size={20} strokeWidth={active ? 2.1 : 1.65} />
			<span class="action-label">{item.label}</span>
		</a>
	{/each}
</nav>

{#if showMoreSheet}
	<div class="sheet-backdrop" onclick={onToggleMoreSheet} role="presentation"></div>
	<div class="mobile-drawer" role="dialog" aria-modal="true" aria-label="Navigation menu">
		<div class="flex items-center justify-between px-4 h-14 border-b border-[var(--border-hairline)] shrink-0">
			<VerdantLogo size={26} wordmarkClass="text-[20px]" />
			<button
				type="button"
				class="flex h-11 w-11 items-center justify-center rounded-xl text-[var(--text-secondary)] hover:bg-[var(--bg-raised)]"
				onclick={onToggleMoreSheet}
				aria-label="Close menu"
			>
				<Icon name="x" size={20} />
			</button>
		</div>

		<div class="flex-1 overflow-y-auto px-3 py-3 space-y-1.5">
			{#each drawerItems as item}
				{@const active = isItemActive($page.url.pathname, item.href)}
				<a
					href={item.href}
					class="flex items-center gap-3 min-h-[48px] px-3.5 rounded-xl text-[14.5px] font-medium transition-colors {active
						? 'bg-[var(--accent-soft)] text-[var(--accent)] font-semibold'
						: 'text-[var(--text-primary)] hover:bg-[var(--bg-raised)]'}"
					onclick={onToggleMoreSheet}
				>
					<Icon name={item.icon} size={18} class={active ? 'text-[var(--accent)]' : 'text-[var(--text-muted)]'} />
					<span>{item.label}</span>
				</a>
			{/each}
		</div>

		<div class="p-3.5 border-t border-[var(--border-hairline)] space-y-2.5 shrink-0 bg-[var(--bg-card)]">
			<div class="grid grid-cols-2 gap-2">
				<button
					type="button"
					onclick={toggleTheme}
					class="flex items-center justify-center gap-1.5 min-h-[44px] px-2.5 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-page)] text-[13px] font-medium text-[var(--text-primary)] whitespace-nowrap"
				>
					<Icon name={isDark ? 'sun' : 'moon'} size={15} />
					<span>{isDark ? 'Light' : 'Dark'}</span>
				</button>

				<select
					value={$currentLanguage}
					onchange={(e) => setLanguage((e.target as HTMLSelectElement).value as any)}
					class="v-input min-h-[44px] px-2.5 pr-7 text-[13px]"
					aria-label="Choose language"
				>
					<option value="en">English</option>
					<option value="hi">हिंदी</option>
					<option value="kn">ಕನ್ನಡ</option>
					<option value="ta">தமிழ்</option>
				</select>
			</div>

			<button
				type="button"
				class="flex items-center justify-center gap-2 w-full min-h-[46px] rounded-xl border border-[var(--border-hairline)] text-[14px] font-medium text-[var(--status-danger-text)] bg-[var(--status-danger-bg)]"
				onclick={handleSignOut}
			>
				<Icon name="log-out" size={16} />
				<span>{$currentLanguage === 'hi' ? 'बाहर निकलें' : $currentLanguage === 'kn' ? 'ಸೈನ್ ಔಟ್' : $currentLanguage === 'ta' ? 'வெளியேறு' : 'Sign out'}</span>
			</button>
		</div>
	</div>
{/if}

<style>
	.mobile-bottom-nav {
		position: fixed;
		left: 0;
		right: 0;
		bottom: 0;
		z-index: 40;
		display: flex;
		align-items: center;
		justify-content: space-around;
		height: calc(64px + env(safe-area-inset-bottom));
		padding-bottom: env(safe-area-inset-bottom);
		padding-left: env(safe-area-inset-left);
		padding-right: env(safe-area-inset-right);
		border-top: 1px solid var(--border-hairline);
		background-color: color-mix(in srgb, var(--bg-card) 96%, transparent);
		backdrop-filter: blur(12px);
		box-sizing: border-box;
	}

	@media (min-width: 768px) {
		.mobile-bottom-nav {
			display: none;
		}
	}

	.bottom-action {
		flex: 1;
		min-width: 0;
		min-height: 54px;
		padding: 4px 2px;
		display: flex;
		flex-direction: column;
		align-items: center;
		justify-content: center;
		gap: 3px;
		border: 0;
		background: transparent;
		color: var(--text-secondary);
		text-decoration: none;
		font-size: 11.5px;
		font-weight: 500;
		cursor: pointer;
		transition: color 140ms var(--ease-out), transform 120ms var(--ease-out);
	}

	.bottom-action:active {
		transform: scale(0.95);
	}

	.action-label {
		max-width: 100%;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}

	.bottom-action.active {
		color: var(--accent);
		font-weight: 700;
	}

	.fab-slot {
		position: relative;
		width: 68px;
		display: flex;
		align-items: center;
		justify-content: center;
		flex-shrink: 0;
	}

	.voice-fab {
		position: relative;
		top: -12px;
		width: 56px;
		height: 56px;
		border-radius: 9999px;
		border: 3px solid var(--bg-page);
		background-color: var(--accent);
		color: var(--accent-fg);
		display: flex;
		align-items: center;
		justify-content: center;
		cursor: pointer;
		box-shadow: 0 8px 20px rgba(24, 78, 59, 0.28);
		transition: transform 140ms var(--ease-out), background-color 140ms var(--ease-out);
	}

	.voice-fab:hover {
		background-color: var(--accent-hover);
	}

	.sheet-backdrop {
		position: fixed;
		inset: 0;
		z-index: 998;
		background: rgba(16, 24, 20, 0.45);
		backdrop-filter: blur(3px);
	}

	.mobile-drawer {
		position: fixed;
		top: 0;
		left: 0;
		bottom: 0;
		width: min(312px, 84vw);
		height: 100dvh;
		z-index: 999;
		display: flex;
		flex-direction: column;
		background: var(--bg-card);
		border-right: 1px solid var(--border-hairline);
		padding-top: env(safe-area-inset-top);
		padding-bottom: env(safe-area-inset-bottom);
		box-shadow: 12px 0 32px rgba(0, 0, 0, 0.14);
	}
</style>
