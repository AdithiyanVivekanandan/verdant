<script lang="ts">
	import { onMount, onDestroy } from 'svelte';
	import Icon from './Icon.svelte';
	import Chart from './Chart.svelte';
	import MoistureRangeBar from './MoistureRangeBar.svelte';
	import FieldTerrain3D from './FieldTerrain3D.svelte';
	import { api, ApiError, getCachedMeta } from '$lib/api';
	import { currentLanguage } from '$lib/i18n';
	import { pt, formatTimeAgoIso } from '$lib/plainLanguage';
	import { getCropEmblem } from '$lib/cropIdentity';
	import { openAssistant } from '$lib/stores/assistant';
	import type { FarmBriefResponse, BriefFieldItem, FieldDecision } from '$lib/types';

	interface Props {
		onLoaded?: () => void;
		priorityField?: FieldDecision | null;
		weatherField?: FieldDecision | null;
	}

	let { onLoaded, priorityField = null, weatherField = null }: Props = $props();

	let loading = $state(true);
	let refreshing = $state(false);
	let error = $state('');
	let brief: FarmBriefResponse | null = $state(null);
	let cachedAt: string | null = $state(null);
	let expanded = $state(false);
	let showVisualSection = $state(false);
	let speaking = $state(false);
	let openGroups: Record<string, boolean> = $state({});
	let lastLangLoaded = '';

	let copy = $derived(pt($currentLanguage));

	async function loadBrief(lang: string, forceRefresh = false) {
		if (forceRefresh) refreshing = true;
		else if (!brief) loading = true;
		error = '';

		try {
			const res = await api.get<FarmBriefResponse>(
				`/api/v1/brief/today?lang=${encodeURIComponent(lang)}${forceRefresh ? '&refresh=true' : ''}`
			);
			brief = res;
			cachedAt = getCachedMeta(res)?.cachedAt || null;

			// Initialize default open state for groups when not explicitly toggled yet
			const nextOpen: Record<string, boolean> = { ...openGroups };
			for (const g of res.field_groups || []) {
				if (nextOpen[g.id] === undefined) {
					nextOpen[g.id] = Boolean(g.default_open);
				}
			}
			openGroups = nextOpen;
			if (res.detail_level === 'detailed') {
				showVisualSection = true;
			}
		} catch (err: any) {
			if (brief) {
				cachedAt = cachedAt || brief.generated_at;
			} else {
				error = err instanceof ApiError ? err.message : copy.errorNetworkRetry;
			}
		} finally {
			loading = false;
			refreshing = false;
			onLoaded?.();
		}
	}

	onMount(() => {
		lastLangLoaded = $currentLanguage;
		loadBrief($currentLanguage, false);
	});

	$effect(() => {
		const lang = $currentLanguage;
		if (lastLangLoaded && lang !== lastLangLoaded) {
			lastLangLoaded = lang;
			loadBrief(lang, false);
		}
	});

	onDestroy(() => {
		stopSpeaking();
	});

	function stopSpeaking() {
		if (typeof window !== 'undefined' && 'speechSynthesis' in window) {
			window.speechSynthesis.cancel();
		}
		speaking = false;
	}

	function toggleSpeakBrief() {
		if (!brief || typeof window === 'undefined' || !('speechSynthesis' in window)) return;
		if (speaking) {
			stopSpeaking();
			return;
		}
		const parts = [brief.summary_greeting, brief.summary_intro, brief.summary_headline];
		for (const p of brief.priority_insights.slice(0, 2)) {
			parts.push(p.title, p.body);
		}
		if (brief.weather_insight?.available) {
			parts.push(brief.weather_insight.summary_text);
		}
		const text = parts.filter(Boolean).join('. ');
		const utter = new SpeechSynthesisUtterance(text);
		utter.lang = brief.language === 'hi' ? 'hi-IN' : brief.language === 'kn' ? 'kn-IN' : 'en-IN';
		utter.rate = 0.96;
		utter.onend = () => (speaking = false);
		utter.onerror = () => (speaking = false);
		speaking = true;
		window.speechSynthesis.speak(utter);
	}

	function toggleGroup(id: string) {
		openGroups = { ...openGroups, [id]: !openGroups[id] };
	}

	function severityDot(sev: string): string {
		switch (sev) {
			case 'urgent':
				return 'bg-[var(--status-danger-text)]';
			case 'attention':
				return 'bg-[var(--status-warn-text)]';
			case 'ok':
				return 'bg-[var(--status-ok-text)]';
			default:
				return 'bg-[var(--accent)]';
		}
	}

	function severityBorder(sev: string): string {
		switch (sev) {
			case 'urgent':
				return 'border-[color-mix(in_srgb,var(--status-danger-text)_30%,transparent)] bg-[var(--status-danger-bg)]/35';
			case 'attention':
				return 'border-[color-mix(in_srgb,var(--status-warn-text)_30%,transparent)] bg-[var(--status-warn-bg)]/35';
			default:
				return 'border-[var(--border-hairline)]';
		}
	}

	function maxRainScale(bars: Array<{ rain_mm: number }> | undefined): number {
		if (!bars || bars.length === 0) return 10;
		return Math.max(10, ...bars.map((b) => b.rain_mm));
	}

	function askExplain(prompt: string, ctx: Record<string, any> | undefined | null) {
		openAssistant(prompt, ctx || null);
	}

	function fieldStatusTone(item: BriefFieldItem): string {
		if (!item.reliable_for_decision) {
			return 'bg-[var(--status-warn-bg)] text-[var(--status-warn-text)]';
		}
		if (item.status_code === 'irrigation_recommended') {
			return 'bg-[var(--status-danger-bg)] text-[var(--status-danger-text)]';
		}
		if (item.status_code === 'no_watering_needed') {
			return 'bg-[var(--status-ok-bg)] text-[var(--status-ok-text)]';
		}
		return 'bg-[var(--status-neutral-bg)] text-[var(--status-neutral-text)]';
	}
	let rainAlertCount = $derived.by(() => {
		if (!brief) return 0;
		return brief.weather_insight?.available && brief.weather_insight.next_24h_rain_mm >= 5 ? 1 : 0;
	});

	let needsCheckCount = $derived.by(() => {
		if (!brief) return 0;
		return (
			(brief.stats?.urgent_watering_fields || 0) +
			(brief.stats?.stale_or_sensor_fields || 0) +
			(brief.stats?.missing_reading_fields || 0) +
			(brief.stats?.possible_excess_fields || 0)
		);
	});

	function natureBadgeTone(nature?: string): string {
		switch (nature) {
			case 'resolution':
				return 'bg-[var(--status-ok-bg)] text-[var(--status-ok-text)]';
			case 'forecast':
				return 'bg-[var(--accent-soft)] text-[var(--accent)]';
			case 'farmer_action':
				return 'bg-[var(--bg-raised)] text-[var(--text-primary)]';
			case 'measurement':
				return 'bg-[var(--bg-raised)] text-[var(--text-secondary)]';
			default:
				return 'bg-[var(--status-warn-bg)] text-[var(--status-warn-text)]';
		}
	}
</script>

<section
	class="v-card overflow-hidden"
	aria-label={brief?.brief_title || 'Farm Brief'}
	data-brief-loaded={String(!loading)}
>
	{#if loading && !brief}
		<div class="p-4 sm:px-5 sm:py-4 space-y-2">
			<div class="h-3.5 w-32 rounded bg-[var(--bg-raised)]"></div>
			<div class="h-5 w-4/5 rounded bg-[var(--bg-raised)]"></div>
			<div class="h-3.5 w-2/3 rounded bg-[var(--bg-raised)]"></div>
		</div>
	{:else if error && !brief}
		<div class="p-4 sm:px-5 flex flex-wrap items-center justify-between gap-3">
			<div class="flex items-center gap-2 text-[13.5px] text-[var(--status-danger-text)]">
				<Icon name="alert-triangle" size={16} />
				<span>{error}</span>
			</div>
			<button
				type="button"
				onclick={() => loadBrief($currentLanguage, true)}
				class="v-btn-secondary min-h-[40px] px-3 text-[13px]"
			>
				{copy.retryLabel}
			</button>
		</div>
	{:else if brief}
		<!-- Centerpiece "Your farm today" Hero Banner + Embedded Priority Field Card -->
		<div class="relative overflow-hidden">
			<!-- WASM-Accelerated 3D Terraced Horizon Backdrop fading cleanly under copy -->
			<div class="pointer-events-none absolute inset-0 overflow-hidden" aria-hidden="true">
				<div class="absolute right-0 top-0 h-[250px] w-full sm:w-[74%] opacity-85 dark:opacity-55">
					<FieldTerrain3D
						variant="hero"
						moisturePct={priorityField?.current_moisture ?? 46}
						rainMm={brief.weather_insight?.next_24h_rain_mm ?? weatherField?.forecast_24h_rain_mm ?? 0}
						windMs={weatherField?.wind_speed_ms ?? 1.2}
						class="h-full w-full"
					/>
				</div>
				<div
					class="absolute inset-0 bg-gradient-to-r from-[var(--bg-card)] via-[var(--bg-card)]/92 to-transparent dark:via-[var(--bg-card)]/86"
				></div>
				<div
					class="absolute inset-0 bg-gradient-to-b from-transparent via-[var(--bg-card)]/35 to-[var(--bg-card)]"
				></div>
			</div>

			<div class="relative z-10 px-4 py-5 sm:px-6 sm:py-6 space-y-5">
				<!-- Editorial Serif Decision Headline + Full Farm Brief Trigger -->
				<div class="space-y-2">
					<div class="flex flex-col sm:flex-row sm:items-start justify-between gap-2.5 sm:gap-4">
						<h1 class="font-editorial text-[26px] sm:text-[34px] font-medium text-[var(--text-primary)] leading-[1.12] tracking-[-0.02em] max-w-xl">
							{brief.summary_headline}
						</h1>
						<button
							type="button"
							onclick={() => (expanded = !expanded)}
							aria-expanded={expanded}
							aria-controls="farm-brief-panel"
							class="self-start shrink-0 inline-flex items-center gap-1.5 min-h-[38px] px-3.5 rounded-full border border-[var(--border-hairline)] bg-[var(--bg-card)]/92 backdrop-blur-xs text-[13px] font-semibold text-[var(--text-primary)] hover:border-[var(--accent)] hover:text-[var(--accent)] shadow-2xs v-press cursor-pointer"
						>
							<span>
								{expanded
									? ($currentLanguage === 'hi' ? 'संक्षिप्त बंद करें' : $currentLanguage === 'kn' ? 'ವರದಿ ಮುಚ್ಚಿ' : 'Close brief')
									: ($currentLanguage === 'hi' ? 'पूरी रिपोर्ट →' : $currentLanguage === 'kn' ? 'ಪೂರ್ಣ ವರದಿ →' : 'Full Farm Brief →')}
							</span>
						</button>
					</div>

					<p class="text-[14.5px] sm:text-[15.5px] text-[var(--text-secondary)] leading-relaxed max-w-2xl">
						{brief.collapsed_line_1}
					</p>

					<div class="flex flex-wrap items-center gap-x-2.5 gap-y-1 pt-0.5 text-[13px] font-medium text-[var(--text-secondary)]">
						{#if brief.weather_insight?.available && brief.weather_insight.temperature_c != null}
							<span class="inline-flex items-center gap-1 text-[var(--text-primary)] font-semibold">
								<Icon
									name={brief.weather_insight.next_24h_rain_mm >= 0.3 ? 'cloud-rain' : 'sun'}
									size={15}
									class={brief.weather_insight.next_24h_rain_mm >= 0.3 ? 'text-[var(--status-info)]' : 'text-amber-500'}
								/>
								{Math.round(brief.weather_insight.temperature_c)}°C
							</span>
							<span aria-hidden="true">·</span>
							<span>
								{brief.weather_insight.next_24h_rain_mm >= 0.3
									? ($currentLanguage === 'hi' ? 'हल्की बारिश' : $currentLanguage === 'kn' ? 'ಮಳೆ ಸಾಧ್ಯತೆ' : `${brief.weather_insight.next_24h_rain_mm.toFixed(1)} mm rain`)
									: ($currentLanguage === 'hi' ? 'शुष्क' : $currentLanguage === 'kn' ? 'ಒಣ ಹವೆ' : 'Dry')}
							</span>
						{:else}
							<span>{brief.today_label}</span>
						{/if}
						{#if weatherField?.location || priorityField?.location}
							<span aria-hidden="true">·</span>
							<span>{weatherField?.location || priorityField?.location}</span>
						{/if}
						{#if cachedAt}
							<span class="px-2 py-0.5 rounded-full bg-[var(--status-warn-bg)] text-[var(--status-warn-text)] text-[11.5px]">
								{formatTimeAgoIso(cachedAt, $currentLanguage)}
							</span>
						{/if}
					</div>
				</div>

				<!-- Focal Priority Field White/Ivory Card with 3D WASM Crop Plot Preview -->
				{#if priorityField}
					{@const emblem = getCropEmblem(priorityField.crop_type)}
					<div class="rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-card)]/96 backdrop-blur-sm p-4 sm:p-5 shadow-[0_6px_24px_rgba(20,42,29,0.06)] space-y-4">
						<div class="flex flex-col sm:flex-row sm:items-center gap-4">
							<a
								href={`/fields/${priorityField.field_id}`}
								class="relative shrink-0 w-full sm:w-[120px] h-[96px] sm:h-[116px] rounded-xl overflow-hidden border border-[var(--border-hairline)] block group"
								aria-label={`Inspect ${priorityField.field_name}`}
							>
								<FieldTerrain3D
									variant="card"
									moisturePct={priorityField.current_moisture}
									rainMm={priorityField.forecast_24h_rain_mm ?? 0}
									badgeCode={emblem.shortCode}
									class="h-full w-full transition-transform duration-300 group-hover:scale-[1.03]"
								/>
							</a>

							<div class="min-w-0 flex-1 space-y-2.5">
								<div class="flex items-start justify-between gap-2">
									<a href={`/fields/${priorityField.field_id}`} class="min-w-0 group">
										<p class="text-[17px] sm:text-[18px] font-semibold text-[var(--text-primary)] group-hover:text-[var(--accent)] truncate">
											{priorityField.field_name} · {priorityField.crop_type}
										</p>
										<p class="text-[13px] text-[var(--text-secondary)] truncate mt-0.5">
											{priorityField.growth_stage || priorityField.soil_type}{#if priorityField.area_acres} · {priorityField.area_acres} {$currentLanguage === 'hi' ? 'एकड़' : $currentLanguage === 'kn' ? 'ಎಕರೆ' : 'acres'}{/if}{#if priorityField.location} · {priorityField.location}{/if}
										</p>
									</a>
									<a
										href={`/fields/${priorityField.field_id}`}
										aria-label={`Open ${priorityField.field_name}`}
										class="flex h-9 w-9 items-center justify-center rounded-lg text-[var(--text-muted)] hover:bg-[var(--bg-raised)] hover:text-[var(--accent)] shrink-0"
									>
										<Icon name="chevron-right" size={18} />
									</a>
								</div>

								<MoistureRangeBar
									currentMoisture={priorityField.current_moisture}
									predicted24h={priorityField.predicted_moisture_24h}
									modelOutOfDistribution={priorityField.model_out_of_distribution}
									thresholdLow={priorityField.threshold_low}
									thresholdHigh={priorityField.threshold_high}
									thresholdCropBand={priorityField.threshold_crop_band}
									thresholdSoilAdjusted={priorityField.threshold_soil_adjusted}
									cropType={priorityField.crop_type}
									soilType={priorityField.soil_type}
									growthStage={priorityField.growth_stage}
									reliable={priorityField.reliable_for_decision !== false}
									readingAgeHours={priorityField.reading_age_hours}
									lastReadingAt={priorityField.last_reading_at}
									readingSource={priorityField.reading_source}
									dataFreshness={priorityField.data_freshness}
									compact={true}
								/>
							</div>
						</div>

						<div class="grid grid-cols-1 min-[360px]:grid-cols-2 gap-2.5 pt-0.5">
							<a href="/guidance" class="v-btn-primary min-h-[48px] justify-center text-[14px] sm:text-[14.5px] rounded-xl px-3 v-press">
								<Icon name="droplets" size={16} />
								<span>{$currentLanguage === 'hi' ? 'सिंचाई देखें' : $currentLanguage === 'kn' ? 'ನೀರಾವರಿ ಯೋಜನೆ' : 'Plan watering'}</span>
							</a>
							<a href={`/readings?field=${priorityField.field_id}`} class="v-btn-secondary min-h-[48px] justify-center text-[14px] sm:text-[14.5px] rounded-xl px-3 bg-[var(--bg-card)] v-press">
								<Icon name="layers" size={16} />
								{#if $currentLanguage === 'en'}
									<span class="sm:hidden">Soil check</span>
									<span class="hidden sm:inline">{copy.recordReadingCta}</span>
								{:else}
									<span>{copy.recordReadingCta}</span>
								{/if}
							</a>
						</div>
					</div>
				{/if}

				<!-- Quiet 3-Stat Summary Row + Journal Toggle -->
				<button
					type="button"
					onclick={() => (expanded = !expanded)}
					aria-expanded={expanded}
					aria-controls="farm-brief-panel"
					class="w-full pt-2 flex flex-wrap items-center justify-between gap-3 text-left cursor-pointer group"
				>
					<div class="flex flex-wrap items-center gap-x-5 gap-y-1.5 text-[13.5px]">
						<span class="inline-flex items-center gap-1.5">
							<Icon name="layers" size={14} class="text-[var(--accent)]" />
							<strong class="font-mono font-semibold text-[var(--text-primary)]">{brief.stats.scoped_fields}</strong>
							<span class="text-[var(--text-secondary)]">{$currentLanguage === 'hi' ? 'खेत' : $currentLanguage === 'kn' ? 'ಹೊಲಗಳು' : 'fields'}</span>
						</span>
						<span class="inline-flex items-center gap-1.5">
							<Icon name="alert-triangle" size={14} class={needsCheckCount > 0 ? 'text-[var(--status-warn-text)]' : 'text-[var(--text-muted)]'} />
							<strong class="font-mono font-semibold {needsCheckCount > 0 ? 'text-[var(--status-warn-text)]' : 'text-[var(--text-primary)]'}">{needsCheckCount}</strong>
							<span class="text-[var(--text-secondary)]">{$currentLanguage === 'hi' ? 'जाँच जरूरी' : $currentLanguage === 'kn' ? 'ಪರಿಶೀಲನೆ' : 'need check'}</span>
						</span>
						<span class="inline-flex items-center gap-1.5">
							<Icon name="cloud-rain" size={14} class="text-[var(--status-info)]" />
							<strong class="font-mono font-semibold text-[var(--text-primary)]">{rainAlertCount}</strong>
							<span class="text-[var(--text-secondary)]">{$currentLanguage === 'hi' ? 'बारिश संकेत' : $currentLanguage === 'kn' ? 'ಮಳೆ ಎಚ್ಚರಿಕೆ' : 'rain alert'}</span>
						</span>
					</div>
					<span class="inline-flex items-center gap-1 text-[13.5px] font-semibold text-[var(--accent)] group-hover:underline">
						<span>
							{expanded
								? ($currentLanguage === 'hi' ? 'जर्नल छुपाएं' : $currentLanguage === 'kn' ? 'ದಿನಚರಿ ಮುಚ್ಚಿ' : 'Hide journal & details')
								: ($currentLanguage === 'hi' ? 'बदलाव व समयरेखा देखें' : $currentLanguage === 'kn' ? 'ಬದಲಾವಣೆ ಮತ್ತು ದಿನಚರಿ' : 'See what changed & journal')}
						</span>
						<Icon name={expanded ? 'chevron-up' : 'chevron-down'} size={15} />
					</span>
				</button>
			</div>
		</div>

		<!-- Smoothly Expanding Inline Daily Briefing -->
		<div id="farm-brief-panel" class="brief-expand {expanded ? 'is-open' : ''}">
			<div class="brief-expand-inner">
				<div class="border-t border-[var(--border-hairline)] bg-[var(--bg-page)]/55 px-4 py-4 sm:px-5 sm:py-5 space-y-5">
					{#if cachedAt}
						<div class="rounded-lg border border-[color-mix(in_srgb,var(--status-warn-text)_30%,transparent)] bg-[var(--status-warn-bg)] px-3.5 py-2.5 text-[12.5px] text-[var(--status-warn-text)] flex items-center gap-2">
							<Icon name="wifi-off" size={15} class="shrink-0" />
							<span>{copy.cachedDataWarning} ({formatTimeAgoIso(cachedAt, $currentLanguage)})</span>
						</div>
					{/if}

					<!-- A. Today's Summary -->
					<div class="flex flex-col sm:flex-row sm:items-start justify-between gap-3">
						<div class="space-y-1 min-w-0">
							<h2 class="text-[17px] font-semibold tracking-[-0.01em] text-[var(--text-primary)]">
								{brief.summary_greeting}. {brief.summary_intro}
							</h2>
							<p class="text-[13.5px] text-[var(--text-secondary)] leading-relaxed">
								{brief.summary_detail}
							</p>
						</div>

						<div class="flex flex-wrap items-center gap-2 shrink-0">
							<button
								type="button"
								onclick={toggleSpeakBrief}
								class="v-btn-secondary min-h-[40px] px-3 text-[12.5px]"
								aria-label={speaking ? 'Stop reading brief' : 'Listen to brief'}
							>
								<Icon name={speaking ? 'volume-x' : 'volume-2'} size={14} />
								<span>
									{speaking
										? ($currentLanguage === 'hi' ? 'रोकें' : $currentLanguage === 'kn' ? 'ನಿಲ್ಲಿಸಿ' : 'Stop')
										: ($currentLanguage === 'hi' ? 'सुनें' : $currentLanguage === 'kn' ? 'ಕೇಳಿ' : 'Listen')}
								</span>
							</button>

							<button
								type="button"
								disabled={refreshing}
								onclick={() => loadBrief($currentLanguage, true)}
								class="v-btn-ghost min-h-[40px] px-3 text-[12.5px]"
								aria-label="Update brief"
							>
								<Icon name="refresh-cw" size={14} />
								<span>{refreshing ? '...' : ($currentLanguage === 'hi' ? 'ताज़ा करें' : $currentLanguage === 'kn' ? 'ನವೀಕರಿಸಿ' : 'Refresh')}</span>
							</button>
						</div>
					</div>

					<!-- What changed since your last visit -->
					{#if brief.changes_since_last_visit?.length}
						<div class="rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-card)] p-4 space-y-2.5">
							<h3 class="text-[14px] font-semibold text-[var(--text-primary)]">
								{$currentLanguage === 'hi' ? 'पिछली बार से क्या बदला है' : $currentLanguage === 'kn' ? 'ಕೊನೆಯ ಭೇಟಿಯ ನಂತರ ಬದಲಾದದ್ದು' : 'What changed since your last visit'}
							</h3>
							<div class="space-y-2">
								{#each brief.changes_since_last_visit as ch}
									<div class="flex items-start justify-between gap-2 text-[13px]">
										<div class="min-w-0">
											<span class="font-medium text-[var(--text-primary)]">{ch.title}:</span>
											<span class="text-[var(--text-secondary)]"> {ch.detail}</span>
										</div>
										{#if ch.action_href}
											<a href={ch.action_href} class="text-[12.5px] font-medium text-[var(--accent)] shrink-0 hover:underline">→</a>
										{/if}
									</div>
								{/each}
							</div>
						</div>
					{/if}

					<!-- B. Priority Insights -->
					{#if brief.priority_insights?.length}
						<div class="space-y-2.5">
							<h3 class="text-[14px] font-semibold text-[var(--text-primary)]">
								{$currentLanguage === 'hi' ? 'सबसे पहले ध्यान दें' : $currentLanguage === 'kn' ? 'ಮೊದಲು ಗಮನಿಸಿ' : 'Priority focus'}
							</h3>
							<div class="space-y-2.5">
								{#each brief.priority_insights as insight (insight.id)}
									<div class="rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-card)] p-4 space-y-2.5 {severityBorder(insight.severity)}">
										<div class="flex items-start justify-between gap-2">
											<div class="min-w-0 space-y-1">
												<p class="text-[14.5px] font-semibold text-[var(--text-primary)]">{insight.title}</p>
												<p class="text-[13.5px] text-[var(--text-secondary)] leading-relaxed">{insight.body}</p>
											</div>
										</div>

										<div class="flex flex-wrap items-center gap-2 pt-0.5">
											<a href={insight.action_href} class="v-btn-primary min-h-[42px] px-4 text-[13px]">
												<span>{insight.action_label}</span>
												<Icon name="arrow-right" size={14} />
											</a>
											<button
												type="button"
												onclick={() => askExplain(insight.explain_prompt, insight.explain_context || undefined)}
												class="v-btn-ghost min-h-[42px] px-3 text-[13px] text-[var(--accent)]"
											>
												<Icon name="help-circle" size={14} />
												<span>{insight.explain_label}</span>
											</button>
										</div>
									</div>
								{/each}
							</div>
						</div>
					{/if}

					<!-- C. Compact Weather Insight -->
					<div class="rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-card)] p-4 space-y-3">
						<div class="flex flex-wrap items-center justify-between gap-2">
							<div class="flex items-center gap-2 min-w-0">
								<Icon name="cloud-rain" size={17} class="text-[var(--accent)] shrink-0" />
								<div class="min-w-0">
									<h3 class="text-[14.5px] font-semibold text-[var(--text-primary)] truncate">
										{copy.weatherTitle}
										{#if brief.weather_insight.field_name}
											<span class="font-normal text-[var(--text-secondary)]"> — {brief.weather_insight.field_name}</span>
										{/if}
									</h3>
									<p class="text-[12px] text-[var(--text-muted)] truncate">
										{brief.weather_insight.source_label} · {brief.weather_insight.freshness_label}
									</p>
								</div>
							</div>

							<a href="/weather" class="text-[13px] font-medium text-[var(--accent)] hover:underline shrink-0">
								{copy.navWeather} →
							</a>
						</div>

						<p class="text-[13.5px] text-[var(--text-secondary)]">{brief.weather_insight.summary_text}</p>

						{#if brief.weather_insight.available}
							<div class="grid grid-cols-3 gap-2 text-[13px] pt-1">
								<div>
									<span class="text-[12px] text-[var(--text-muted)] block">
										{$currentLanguage === 'hi' ? 'तापमान' : $currentLanguage === 'kn' ? 'ತಾಪಮಾನ' : 'Temp'}
									</span>
									<span class="font-mono font-semibold tabular-nums text-[var(--text-primary)]">
										{brief.weather_insight.temperature_c != null ? `${brief.weather_insight.temperature_c.toFixed(1)}°C` : '—'}
									</span>
								</div>
								<div>
									<span class="text-[12px] text-[var(--text-muted)] block">
										{$currentLanguage === 'hi' ? 'बारिश (24घं)' : $currentLanguage === 'kn' ? 'ಮಳೆ (24ಗಂ)' : 'Rain (24h)'}
									</span>
									<span class="font-mono font-semibold tabular-nums text-[var(--text-primary)]">
										{brief.weather_insight.next_24h_rain_mm.toFixed(1)} mm ({Math.round(brief.weather_insight.next_24h_rain_prob)}%)
									</span>
								</div>
								<div>
									<span class="text-[12px] text-[var(--text-muted)] block">
										{$currentLanguage === 'hi' ? 'बारिश (72घं)' : $currentLanguage === 'kn' ? 'ಮಳೆ (72ಗಂ)' : 'Rain (72h)'}
									</span>
									<span class="font-mono font-semibold tabular-nums text-[var(--text-primary)]">
										{brief.weather_insight.next_72h_rain_mm.toFixed(1)} mm
									</span>
								</div>
							</div>

							<!-- Compact hourly rainfall bar strip -->
							{#if brief.weather_insight.rain_bars?.length}
								{@const scaleMax = maxRainScale(brief.weather_insight.rain_bars)}
								<div class="pt-2 border-t border-[var(--border-hairline)]">
									<div class="grid grid-cols-6 gap-2 items-end h-16">
										{#each brief.weather_insight.rain_bars as bar}
											{@const heightPct = Math.max(8, Math.round((bar.rain_mm / scaleMax) * 100))}
											<div class="flex flex-col items-center justify-end h-full gap-1 min-w-0">
												<span class="text-[12px] font-mono tabular-nums text-[var(--text-secondary)] truncate">
													{bar.rain_mm > 0 ? `${bar.rain_mm.toFixed(1)}` : '0'}
												</span>
												<div
													class="w-full max-w-[26px] rounded-t {bar.rain_mm > 0 ? 'bg-[var(--status-info)]' : 'bg-[var(--bg-raised)]'}"
													style="height: {Math.max(4, Math.round(heightPct * 0.42))}px;"
													title={`${bar.label}: ${bar.rain_mm} mm (${bar.rain_prob}%)`}
												></div>
												<span class="text-[12px] font-mono tabular-nums text-[var(--text-secondary)] truncate">
													{bar.label}
												</span>
											</div>
										{/each}
									</div>
								</div>
							{/if}
						{/if}

						{#if brief.weather_insight.unverified_fields?.length}
							<p class="text-[12px] text-[var(--status-warn-text)] pt-1 border-t border-[var(--border-hairline)]">
								{$currentLanguage === 'hi'
									? 'स्थान दर्ज नहीं (निर्देशांक जोड़ें)'
									: $currentLanguage === 'kn'
										? 'ಸ್ಥಳ ದೃಢೀಕರಿಸಲಾಗಿಲ್ಲ (ಸ್ಥಳ ಸೇರಿಸಿ)'
										: 'Location not added'}: {brief.weather_insight.unverified_fields.join(', ')}
							</p>
						{/if}
					</div>

					<!-- D. Grouped Field Insights -->
					{#if brief.field_groups?.length}
						<div class="space-y-2.5">
							<h3 class="text-[14px] font-semibold text-[var(--text-primary)]">
								{$currentLanguage === 'hi' ? 'खेतों की स्थिति (समूह में)' : $currentLanguage === 'kn' ? 'ಹೊಲಗಳ ಸ್ಥಿತಿ' : 'Field insights'}
							</h3>
							<div class="space-y-2">
								{#each brief.field_groups as group (group.id)}
									<div class="rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-card)] overflow-hidden">
										<button
											type="button"
											onclick={() => toggleGroup(group.id)}
											aria-expanded={Boolean(openGroups[group.id])}
											class="w-full min-h-[48px] px-4 py-3 flex items-center justify-between gap-3 text-left hover:bg-[var(--bg-raised)]/60 transition-colors cursor-pointer"
										>
											<div class="flex items-center gap-2.5 min-w-0">
												<span class="h-2.5 w-2.5 rounded-full shrink-0 {severityDot(group.severity)}"></span>
												<div class="min-w-0">
													<p class="text-[14px] font-semibold text-[var(--text-primary)]">{group.title}</p>
													<p class="text-[12.5px] text-[var(--text-secondary)]">{group.description}</p>
												</div>
											</div>
											<Icon name={openGroups[group.id] ? 'chevron-up' : 'chevron-down'} size={16} class="shrink-0 text-[var(--text-muted)]" />
										</button>

										{#if openGroups[group.id]}
											<div class="divide-y divide-[var(--border-hairline)] border-t border-[var(--border-hairline)]">
												{#each group.fields as item (item.field_id)}
													<div class="p-3.5 sm:px-4 space-y-2.5">
														<div class="flex flex-wrap items-start justify-between gap-2">
															<div class="min-w-0">
																<a href={`/fields/${item.field_id}`} class="text-[14px] font-semibold text-[var(--text-primary)] hover:text-[var(--accent)]">
																	{item.field_name}
																</a>
																<p class="text-[12.5px] text-[var(--text-secondary)]">
																	{item.crop_type} · {item.human_age}
																</p>
															</div>

															<span class="px-2 py-0.5 rounded text-[11.5px] font-medium shrink-0 {fieldStatusTone(item)}">
																{item.status_label}
															</span>
														</div>

														<MoistureRangeBar
															compact={true}
															currentMoisture={item.current_moisture}
															thresholdLow={item.threshold_low}
															thresholdHigh={item.threshold_high}
															cropType={item.crop_type}
															reliable={item.reliable_for_decision}
														/>

														<div class="flex flex-wrap items-center gap-2 pt-0.5">
															<a href={item.action_href} class="v-btn-secondary min-h-[40px] px-3 text-[12.5px]">
																<span>{item.action_label}</span>
															</a>
															<button
																type="button"
																onclick={() => askExplain(item.explain_prompt, item.explain_context)}
																class="v-btn-ghost min-h-[40px] px-2.5 text-[12.5px] text-[var(--accent)]"
															>
																<Icon name="help-circle" size={14} />
																<span>{item.explain_label}</span>
															</button>
														</div>
													</div>
												{/each}
											</div>
										{/if}
									</div>
								{/each}
							</div>
						</div>
					{/if}

					<!-- E. Real Farm Activity Timeline -->
					<div class="rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-card)] p-4 space-y-3">
						<div class="flex items-center justify-between gap-2">
							<h3 class="text-[14.5px] font-semibold text-[var(--text-primary)]">
								{$currentLanguage === 'hi' ? 'खेत समयरेखा' : $currentLanguage === 'kn' ? 'ಹೊಲದ ಘಟನೆಗಳ ಪಟ್ಟಿ' : 'Farm timeline'}
							</h3>
							<span class="text-[12px] text-[var(--text-muted)]">{brief.timezone}</span>
						</div>

						{#if !brief.timeline || brief.timeline.length === 0}
							<p class="text-[13px] text-[var(--text-secondary)]">
								{$currentLanguage === 'hi' ? 'हाल में कोई नया बदलाव दर्ज नहीं हुआ है।' : $currentLanguage === 'kn' ? 'ಇತ್ತೀಚೆಗೆ ಯಾವುದೇ ಹೊಸ ಚಟುವಟಿಕೆ ದಾಖಲಾಗಿಲ್ಲ.' : 'No recent activity recorded yet.'}
							</p>
						{:else}
							<ol class="relative border-l border-[var(--border-hairline)] ml-2 space-y-3.5 pl-4">
								{#each brief.timeline.slice(0, 8) as ev (ev.event_key)}
									<li class="relative">
										<span
											class="absolute -left-[21px] top-1.5 h-2.5 w-2.5 rounded-full border-2 border-[var(--bg-card)] {ev.event_nature === 'resolution' || ev.status === 'completed' || ev.status === 'resolved'
												? 'bg-[var(--status-ok-text)]'
												: ev.event_nature === 'forecast'
													? 'bg-[var(--status-warn-text)]'
													: 'bg-[var(--accent)]'}"
										></span>
										<div class="flex flex-wrap items-baseline justify-between gap-2">
											<div class="flex flex-wrap items-center gap-1.5 min-w-0">
												{#if ev.nature_label}
													<span class="px-2 py-0.5 rounded text-[11.5px] font-semibold tracking-wide shrink-0 {natureBadgeTone(ev.event_nature)}">
														{ev.nature_label}
													</span>
												{/if}
												{#if ev.action_href}
													<a href={ev.action_href} class="text-[13.5px] font-medium text-[var(--text-primary)] hover:text-[var(--accent)]">
														{ev.title}
													</a>
												{:else}
													<span class="text-[13.5px] font-medium text-[var(--text-primary)]">{ev.title}</span>
												{/if}
											</div>
											<span class="font-mono text-[11.5px] tabular-nums text-[var(--text-muted)] shrink-0">
												{ev.time_label}
											</span>
										</div>
										<p class="text-[12.5px] text-[var(--text-secondary)] mt-0.5">{ev.description}</p>
									</li>
								{/each}
							</ol>
						{/if}
					</div>

					<!-- F. Optional Visual & Glossary -->
					<div class="rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-card)] overflow-hidden">
						<button
							type="button"
							onclick={() => (showVisualSection = !showVisualSection)}
							aria-expanded={showVisualSection}
							class="w-full min-h-[46px] px-4 py-2.5 flex items-center justify-between gap-2 text-left text-[13.5px] font-medium text-[var(--text-primary)] hover:bg-[var(--bg-raised)]/50 cursor-pointer"
						>
							<span>
								{$currentLanguage === 'hi' ? 'नमी ग्राफ और सरल शब्दावली' : $currentLanguage === 'kn' ? 'ತೇವಾಂಶದ ಗ್ರಾಫ್ ಮತ್ತು ಪದಗಳ ಅರ್ಥ' : 'Moisture chart, terms & data notes'}
							</span>
							<Icon name={showVisualSection ? 'chevron-up' : 'chevron-down'} size={15} />
						</button>

						{#if showVisualSection}
							<div class="p-4 border-t border-[var(--border-hairline)] space-y-4">
								{#if brief.primary_visual}
									<Chart spec={brief.primary_visual} height={220} compact={true} />
								{/if}

								{#if brief.freshness_meta?.notes?.length}
									<ul class="space-y-1 text-[12.5px] text-[var(--text-secondary)]">
										{#each brief.freshness_meta.notes as note}
											<li>· {note}</li>
										{/each}
									</ul>
								{/if}

								{#if brief.glossary?.length}
									<dl class="grid grid-cols-1 sm:grid-cols-2 gap-3 pt-2 border-t border-[var(--border-hairline)]">
										{#each brief.glossary as g}
											<div>
												<dt class="text-[12.5px] font-semibold text-[var(--text-primary)]">{g.term}</dt>
												<dd class="text-[12px] text-[var(--text-secondary)] mt-0.5 leading-relaxed">{g.explanation}</dd>
											</div>
										{/each}
									</dl>
								{/if}
							</div>
						{/if}
					</div>
				</div>
			</div>
		</div>
	{/if}
</section>

<style>
	.brief-expand {
		display: grid;
		grid-template-rows: 0fr;
		opacity: 0;
		transition: grid-template-rows 220ms cubic-bezier(0.22, 1, 0.36, 1), opacity 180ms ease;
	}

	.brief-expand.is-open {
		grid-template-rows: 1fr;
		opacity: 1;
	}

	.brief-expand-inner {
		overflow: hidden;
		min-height: 0;
	}

	@media (prefers-reduced-motion: reduce) {
		.brief-expand {
			transition: none;
		}
	}
</style>
