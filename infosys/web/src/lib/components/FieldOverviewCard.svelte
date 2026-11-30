<script lang="ts">
	import Icon from './Icon.svelte';
	import MoistureRangeBar from './MoistureRangeBar.svelte';
	import { currentLanguage } from '$lib/i18n';
	import {
		pt,
		getStatusMeta,
		resolveStatusCode,
		formatLitresCompact
	} from '$lib/plainLanguage';
	import { getCropEmblem } from '$lib/cropIdentity';
	import type { FieldDecision } from '$lib/types';

	interface Props {
		decision: FieldDecision;
		defaultExpanded?: boolean;
		compact?: boolean;
	}

	let { decision, defaultExpanded = false, compact = false }: Props = $props();

	let manualExpand = $state<boolean | null>(null);
	let expanded = $derived(manualExpand ?? defaultExpanded);

	let copy = $derived(pt($currentLanguage));
	let meta = $derived(getStatusMeta(decision, $currentLanguage));
	let statusCode = $derived(resolveStatusCode(decision));

	let labels = $derived.by(() => {
		if ($currentLanguage === 'hi') {
			return {
				acresUnit: 'एकड़',
				outlook24h: '24 घंटे नमी अनुमान',
				pausedStale: 'रोका गया (पुरानी रीडिंग)',
				waterBalance: 'फसल पानी आवश्यकता (FAO-56)',
				pausedNewCheck: 'नई जांच तक रोका गया',
				rainForecast: 'बारिश पूर्वानुमान (24 / 72 घंटे)',
				waterLogged7d: '7 दिन में दिया गया पानी',
				weatherPrefix: 'मौसम',
				confidencePrefix: 'भरोसा',
				openReport: 'पूरी खेत रिपोर्ट खोलें →',
				detailsToggle: 'विवरण'
			};
		}
		if ($currentLanguage === 'kn') {
			return {
				acresUnit: 'ಎಕರೆ',
				outlook24h: '24 ಗಂಟೆ ತೇವಾಂಶ ಅಂದಾಜು',
				pausedStale: 'ತಡೆಹಿಡಿಯಲಾಗಿದೆ (ಹಳೆಯ ಅಳತೆ)',
				waterBalance: 'ನೀರಿನ ಲೆಕ್ಕಾಚಾರ (FAO-56)',
				pausedNewCheck: 'ಹೊಸ ಅಳತೆಯವರೆಗೆ ತಡೆಹಿಡಿಯಲಾಗಿದೆ',
				rainForecast: 'ಮಳೆ ಮುನ್ಸೂಚನೆ (24 / 72 ಗಂಟೆ)',
				waterLogged7d: '7 ದಿನಗಳಲ್ಲಿ ನೀಡಿದ ನೀರು',
				weatherPrefix: 'ಹವಾಮಾನ',
				confidencePrefix: 'ವಿಶ್ವಾಸಾರ್ಹತೆ',
				openReport: 'ಸಂಪೂರ್ಣ ಹೊಲದ ವರದಿ ತೆರೆಯಿರಿ →',
				detailsToggle: 'ವಿವರಗಳು'
			};
		}
		return {
			acresUnit: 'ac',
			outlook24h: '24h moisture outlook',
			pausedStale: 'Paused (stale reading)',
			waterBalance: 'Water balance (FAO-56)',
			pausedNewCheck: 'Paused until new check',
			rainForecast: 'Rain forecast (24h / 72h)',
			waterLogged7d: '7-day water logged',
			weatherPrefix: 'Weather',
			confidencePrefix: 'Confidence',
			openReport: 'Open complete field report →',
			detailsToggle: 'Details'
		};
	});

	let primaryActionHref = $derived.by(() => {
		if (statusCode === 'measurement_needed' || statusCode === 'check_before_watering' || statusCode === 'sensor_needs_attention') {
			return `/readings?field=${decision.field_id}`;
		}
		if (!decision.has_coordinates) {
			return `/fields/${decision.field_id}`;
		}
		return `/fields/${decision.field_id}`;
	});

	let primaryActionText = $derived.by(() => {
		if ($currentLanguage === 'en') {
			if (decision.action_prompt && decision.action_prompt.trim()) {
				return decision.action_prompt;
			}
			if (decision.next_steps?.length) {
				return decision.next_steps[0];
			}
		}
		return meta.shortAction;
	});

	let primaryButtonLabel = $derived.by(() => {
		if (statusCode === 'measurement_needed' || statusCode === 'check_before_watering') {
			return copy.recordReadingCta;
		}
		if (statusCode === 'sensor_needs_attention') {
			return copy.checkSensorCta;
		}
		return copy.reviewFieldCta;
	});

	let plainMessage = $derived.by(() => {
		if (decision.plain_summary && decision.plain_summary.trim()) {
			return decision.plain_summary;
		}
		if (decision.reasons?.length) {
			return decision.reasons[0];
		}
		return '';
	});
	let emblem = $derived(getCropEmblem(decision.crop_type));
</script>

<article class="v-card p-4 sm:p-5 flex flex-col justify-between gap-4 hover:border-[var(--border-strong)]">
	<div class="space-y-3.5">
		<!-- 1. Distinctive Crop Emblem + Field name & crop + 2. Status badge -->
		<div class="flex flex-wrap items-start justify-between gap-2.5">
			<div class="flex items-start gap-3 min-w-0">
				<div class="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl border text-[12px] font-bold mt-0.5 {emblem.bgClass} {emblem.textClass} {emblem.borderClass}">
					{emblem.shortCode}
				</div>
				<div class="min-w-0">
					<a
						href={`/fields/${decision.field_id}`}
						class="text-[17px] font-semibold tracking-[-0.015em] text-[var(--text-primary)] hover:text-[var(--accent)] transition-colors block truncate"
					>
						{decision.field_name}
					</a>
					<p class="text-[13.5px] text-[var(--text-secondary)] mt-0.5 truncate">
						{decision.crop_type}{#if decision.growth_stage} · {decision.growth_stage}{/if}
						{#if decision.area_acres} · {decision.area_acres} {labels.acresUnit}{/if}
						{#if !decision.has_coordinates}
							<span class="text-[var(--status-warn-text)]"> · {copy.noWeatherLocation}</span>
						{/if}
					</p>
				</div>
			</div>

			<span class="inline-flex items-center gap-1.5 rounded-full border px-2.5 py-1 text-[12.5px] font-medium shrink-0 {meta.badgeBg} {meta.badgeText}">
				<Icon name={meta.icon} size={14} strokeWidth={1.8} />
				<span>{$currentLanguage === 'en' ? (decision.status_label || meta.label) : meta.label}</span>
			</span>
		</div>

		<!-- 3. Consistent Moisture Range Bar (Measured vs Stale vs Model Estimate) -->
		<div class="rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-raised)] px-3.5 py-3">
			<MoistureRangeBar
				currentMoisture={decision.current_moisture}
				predicted24h={decision.predicted_moisture_24h}
				modelOutOfDistribution={decision.model_out_of_distribution}
				thresholdLow={decision.threshold_low}
				thresholdHigh={decision.threshold_high}
				thresholdCropBand={decision.threshold_crop_band}
				thresholdSoilAdjusted={decision.threshold_soil_adjusted}
				cropType={decision.crop_type}
				soilType={decision.soil_type}
				growthStage={decision.growth_stage}
				reliable={decision.reliable_for_decision !== false}
				readingAgeHours={decision.reading_age_hours}
				lastReadingAt={decision.last_reading_at}
				readingSource={decision.reading_source}
				dataFreshness={decision.data_freshness}
				compact={compact}
			/>
		</div>

		<!-- 4. Plain human explanation + single clear next step -->
		<div class="space-y-1.5">
			{#if !compact && plainMessage}
				<p class="text-[14.5px] text-[var(--text-primary)] leading-relaxed">{plainMessage}</p>
			{/if}
			<p class="text-[14px] font-medium text-[var(--accent)]">
				{copy.nextStep}: <span class="font-normal text-[var(--text-secondary)]">{primaryActionText}</span>
			</p>
		</div>
	</div>

	<div class="space-y-3 pt-1">
		<!-- Primary CTA (full touch size >= 46px) + Progressive disclosure toggle -->
		<div class="flex flex-wrap items-center gap-2">
			<a
				href={primaryActionHref}
				class="v-btn-primary min-h-[46px] px-4 text-[14.5px] flex-1 sm:flex-none justify-center v-press"
			>
				<span>{primaryButtonLabel}</span>
				<Icon name="arrow-right" size={16} />
			</a>

			<button
				type="button"
				onclick={() => (manualExpand = !expanded)}
				class="v-btn-ghost min-h-[46px] px-3 text-[13.5px] text-[var(--text-secondary)] v-press"
				aria-expanded={expanded}
			>
				<span>{compact ? labels.detailsToggle : expanded ? copy.hideTechnicalDetails : copy.showTechnicalDetails}</span>
				<Icon name={expanded ? 'chevron-up' : 'chevron-down'} size={15} />
			</button>
		</div>

		<!-- 5. Expandable technical details for experienced farmers -->
		{#if expanded}
			<div class="rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-page)] p-3.5 space-y-2.5 text-[12.5px]">
				{#if compact && plainMessage}
					<p class="text-[var(--text-primary)] leading-relaxed">{plainMessage}</p>
				{/if}
				{#if decision.expanded_explanation}
					<p class="text-[var(--text-secondary)] leading-relaxed">{decision.expanded_explanation}</p>
				{/if}

				<div class="grid grid-cols-2 gap-x-4 gap-y-2 pt-1 border-t border-[var(--border-hairline)]">
					<div>
						<span class="text-[var(--text-muted)] block">{labels.outlook24h}</span>
						<span class="font-mono tabular-nums text-[var(--text-primary)] font-medium">
							{decision.predicted_moisture_24h != null ? `${decision.predicted_moisture_24h.toFixed(1)}%` : labels.pausedStale}
						</span>
					</div>
					<div>
						<span class="text-[var(--text-muted)] block">{labels.waterBalance}</span>
						<span class="font-mono tabular-nums text-[var(--text-primary)] font-medium">
							{#if decision.reliable_for_decision === false}
								{labels.pausedNewCheck}
							{:else if decision.fao56_net_mm != null}
								{decision.fao56_net_mm.toFixed(1)} mm ({formatLitresCompact(decision.fao56_gross_litres)})
							{:else}
								—
							{/if}
						</span>
					</div>
					<div>
						<span class="text-[var(--text-muted)] block">{labels.rainForecast}</span>
						<span class="font-mono tabular-nums text-[var(--text-primary)] font-medium">
							{decision.has_coordinates
								? `${decision.forecast_24h_rain_mm.toFixed(1)} / ${decision.forecast_72h_rain_mm.toFixed(1)} mm`
								: copy.noWeatherLocation}
						</span>
					</div>
					<div>
						<span class="text-[var(--text-muted)] block">{labels.waterLogged7d}</span>
						<span class="font-mono tabular-nums text-[var(--text-primary)] font-medium">
							{formatLitresCompact(decision.water_used_7d_litres)}
						</span>
					</div>
				</div>

				{#if decision.model_out_of_distribution && decision.raw_model_prediction != null}
					<p class="text-[12px] text-[var(--text-muted)]">
						{copy.predictionNoteLimited}
					</p>
				{/if}

				{#if decision.weather_source_label}
					<p class="text-[12px] text-[var(--text-muted)]">{labels.weatherPrefix}: {decision.weather_source_label}</p>
				{/if}

				{#if decision.confidence_text || decision.confidence}
					<p class="text-[12px] text-[var(--text-muted)]">
						{labels.confidencePrefix}: {decision.confidence_text || decision.confidence}
					</p>
				{/if}

				<div class="pt-1">
					<a href={`/fields/${decision.field_id}`} class="text-[12.5px] font-medium text-[var(--accent)] hover:underline">
						{labels.openReport}
					</a>
				</div>
			</div>
		{/if}
	</div>
</article>
