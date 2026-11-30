<script lang="ts">
	import '../app.css';
	import AppSidebar from '$lib/components/layout/AppSidebar.svelte';
	import TopBar from '$lib/components/layout/TopBar.svelte';
	import MobileNavigation from '$lib/components/layout/MobileNavigation.svelte';
	import PageContainer from '$lib/components/layout/PageContainer.svelte';
	import SarvamAssistant from '$lib/components/SarvamAssistant.svelte';
	import Icon from '$lib/components/Icon.svelte';
	import { page } from '$app/stores';
	import { goto } from '$app/navigation';
	import { t, currentLanguage } from '$lib/i18n';
	import { pt, formatTimeAgoIso } from '$lib/plainLanguage';
	import { getAuthToken, offlineCacheStatus } from '$lib/api';
	import { flushOfflineMutations, refreshPendingCount } from '$lib/offlineQueue';
	import { assistantOpen, closeAssistant } from '$lib/stores/assistant';
	import { onMount } from 'svelte';

	let { children } = $props();

	let sidebarCollapsed = $state(false);
	let showMoreSheet = $state(false);
	let authChecked = $state(false);
	let browserOffline = $state(false);

	let isAuthPage = $derived($page.url.pathname.startsWith('/auth') || $page.url.pathname === '/login');
	let copy = $derived(pt($currentLanguage));

	onMount(() => {
		const syncSidebar = () => (sidebarCollapsed = window.innerWidth < 1024);
		const syncOnline = () => {
			browserOffline = typeof navigator !== 'undefined' ? !navigator.onLine : false;
			if (!browserOffline) {
				offlineCacheStatus.update((prev) => ({ ...prev, isOffline: false }));
				flushOfflineMutations().catch(() => {});
			}
		};

		syncSidebar();
		syncOnline();
		refreshPendingCount();
		if (typeof navigator !== 'undefined' && 'serviceWorker' in navigator && import.meta.env.PROD) {
			navigator.serviceWorker.register('/sw.js').catch(() => {});
		}
		window.addEventListener('resize', syncSidebar);
		window.addEventListener('online', syncOnline);
		window.addEventListener('offline', syncOnline);

		if (!isAuthPage && !getAuthToken()) {
			goto('/login');
		} else {
			authChecked = true;
		}

		return () => {
			window.removeEventListener('resize', syncSidebar);
			window.removeEventListener('online', syncOnline);
			window.removeEventListener('offline', syncOnline);
		};
	});

	$effect(() => {
		if (!isAuthPage && typeof window !== 'undefined' && !getAuthToken()) {
			goto('/login');
		} else {
			authChecked = true;
		}
	});
</script>

{#if isAuthPage}
	<div class="min-h-screen bg-[var(--bg-page)] text-[var(--text-primary)]">
		{@render children()}
	</div>
{:else if authChecked}
	<div class="flex min-h-screen bg-[var(--bg-page)] text-[var(--text-primary)]">
		<a href="#main" class="skip-to-content">
			{$t('common.skipToContent')}
		</a>

		<AppSidebar collapsed={sidebarCollapsed} onToggle={() => (sidebarCollapsed = !sidebarCollapsed)} />

		<div class="flex min-w-0 flex-1 flex-col">
			<TopBar onToggleDrawer={() => (showMoreSheet = !showMoreSheet)} />

			{#if browserOffline || $offlineCacheStatus.usingCached}
				<div
					role="status"
					class="mx-auto w-full max-w-[1440px] px-4 sm:px-6 lg:px-8 pt-3"
				>
					<div class="rounded-lg border border-[color-mix(in_srgb,var(--status-warn-text)_35%,transparent)] bg-[var(--status-warn-bg)] px-4 py-3 flex flex-col sm:flex-row sm:items-center justify-between gap-2.5">
						<div class="flex items-start gap-2.5 min-w-0">
							<Icon name="wifi-off" size={18} class="text-[var(--status-warn-text)] shrink-0 mt-0.5" />
							<div class="min-w-0">
								<p class="text-[13.5px] font-semibold text-[var(--text-primary)]">{copy.offlineBannerTitle}</p>
								<p class="text-[12.5px] text-[var(--text-secondary)] mt-0.5 leading-relaxed">
									{copy.offlineBannerBody}
									{#if $offlineCacheStatus.cachedAt}
										<span class="font-medium text-[var(--text-primary)]">
											({formatTimeAgoIso($offlineCacheStatus.cachedAt, $currentLanguage)})
										</span>
									{/if}
								</p>
							</div>
						</div>
						<button
							type="button"
							onclick={() => window.location.reload()}
							class="v-btn-secondary min-h-[40px] px-3.5 text-[13px] shrink-0 self-start sm:self-center"
						>
							<Icon name="refresh-cw" size={14} />
							<span>{copy.retryLabel}</span>
						</button>
					</div>
				</div>
			{/if}

			<PageContainer>
				{@render children()}
			</PageContainer>
		</div>

		<MobileNavigation showMoreSheet={showMoreSheet} onToggleMoreSheet={() => (showMoreSheet = !showMoreSheet)} />

		<SarvamAssistant open={$assistantOpen} onClose={closeAssistant} />
	</div>
{/if}

<style>
	.skip-to-content {
		position: absolute;
		width: 1px;
		height: 1px;
		padding: 0;
		margin: -1px;
		overflow: hidden;
		clip: rect(0, 0, 0, 0);
		white-space: nowrap;
		border: 0;
	}

	.skip-to-content:focus-visible {
		position: fixed;
		width: auto;
		height: auto;
		padding: 8px 16px;
		margin: 0;
		overflow: visible;
		clip: auto;
		white-space: normal;
		left: 16px;
		top: 16px;
		z-index: 50;
		border-radius: 6px;
		background-color: var(--accent);
		color: var(--accent-fg);
		text-decoration: none;
		font-weight: 600;
	}
</style>
