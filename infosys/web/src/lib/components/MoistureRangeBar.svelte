<script lang="ts">
	import { currentLanguage } from '$lib/i18n';
	import { resolveMoistureProvenance } from '$lib/cropIdentity';

	interface Props {
		currentMoisture?: number | null;
		predicted24h?: number | null;
		modelOutOfDistribution?: boolean;
		thresholdLow?: number | null;
		thresholdHigh?: number | null;
		thresholdCropBand?: boolean;
		thresholdSoilAdjusted?: boolean;
		cropType?: string;
		soilType?: string;
		growthStage?: string | null;
		reliable?: boolean;
		readingAgeHours?: number | null;
		lastReadingAt?: string | null;
		readingSource?: string | null;
		dataFreshness?: string;
		compact?: boolean;
		hideHeader?: boolean;
	}

	let {
		currentMoisture = null,
		predicted24h = null,
		modelOutOfDistribution = false,
		thresholdLow = 35,
		thresholdHigh = 75,
		thresholdCropBand = true,
		thresholdSoilAdjusted = false,
		cropType = '',
		soilType = '',
		growthStage = null,
		reliable = false,
		readingAgeHours = null,
		lastReadingAt = null,
		readingSource = null,
		dataFreshness = '',
		compact = false,
		hideHeader = false
	}: Props = $props();

	let low = $derived(Math.max(5, Math.min(85, thresholdLow ?? 35)));
	let high = $derived(Math.max(low + 8, Math.min(96, thresholdHigh ?? 75)));

	let prov = $derived(
		resolveMoistureProvenance(
			{
				current_moisture: currentMoisture,
				predicted_moisture_24h: predicted24h,
				reliable_for_decision: reliable,
				reading_age_hours: readingAgeHours,
				last_reading_at: lastReadingAt,
				reading_source: readingSource,
				data_freshness: dataFreshness
			},
			$currentLanguage
		)
	);

	function clampPct(v: number | null | undefined): number {
		if (v === null || v === undefined || !Number.isFinite(v)) return 0;
		return Math.max(2, Math.min(98, v));
	}

	let activeVal = $derived(
		currentMoisture !== null && currentMoisture !== undefined
			? currentMoisture
			: prov.kind === 'estimated'
				? predicted24h
				: null
	);

	let deltaLabel = $derived.by(() => {
		if (activeVal === null || activeVal === undefined) return '';
		if (activeVal < low) {
			const diff = Math.max(0.5, low - activeVal);
			if ($currentLanguage === 'hi') return `${diff.toFixed(0)}% सीमा से कम`;
			if ($currentLanguage === 'kn') return `ಮಿತಿಗಿಂತ ${diff.toFixed(0)}% ಕಡಿಮೆ`;
			return `${diff.toFixed(0)}% below suitable range`;
		}
		if (activeVal > high) {
			const diff = Math.max(0.5, activeVal - high);
			if ($currentLanguage === 'hi') return `${diff.toFixed(0)}% सीमा से अधिक`;
			if ($currentLanguage === 'kn') return `ಮಿತಿಗಿಂತ ${diff.toFixed(0)}% ಹೆಚ್ಚು`;
			return `${diff.toFixed(0)}% above suitable range`;
		}
		if ($currentLanguage === 'hi') return 'सही सीमा के भीतर';
		if ($currentLanguage === 'kn') return 'ಸೂಕ್ತ ಮಿತಿಯಲ್ಲಿದೆ';
		return 'Within suitable range';
	});

	let zoneCopy = $derived.by(() => {
		if ($currentLanguage === 'hi') {
			return {
				below: 'कम नमी',
				suitable: `उपयुक्त (${low}–${high}%)`,
				above: 'अधिक नमी',
				suitableShort: `उपयुक्त: ${low}% – ${high}%`
			};
		}
		if ($currentLanguage === 'kn') {
			return {
				below: 'ಕಡಿಮೆ',
				suitable: `ಸೂಕ್ತ (${low}–${high}%)`,
				above: 'ಹೆಚ್ಚು',
				suitableShort: `ಸೂಕ್ತ: ${low}% – ${high}%`
			};
		}
		return {
			below: 'Below range',
			suitable: `Suitable (${low}–${high}%)`,
			above: 'Above range',
			suitableShort: `Suitable: ${low}% – ${high}%`
		};
	});

	let provenanceLine = $derived.by(() => {
		if (!thresholdCropBand) {
			if ($currentLanguage === 'hi') return 'सामान्य संदर्भ सीमा';
			if ($currentLanguage === 'kn') return 'ಸಾಮಾನ್ಯ ಮಿತಿ';
			return 'General reference band';
		}
		const parts: string[] = [];
		if (cropType) parts.push(cropType);
		if (growthStage) parts.push(growthStage);
		if (thresholdSoilAdjusted && soilType) parts.push(soilType);
		return parts.join(' · ') || 'Crop & soil band';
	});
</script>

<div class="space-y-2.5" aria-label={provenanceLine}>
	{#if !hideHeader}
		<div class="flex flex-wrap items-center justify-between gap-2">
			<div class="flex flex-wrap items-baseline gap-2 min-w-0">
				<span
					class="font-editorial {compact ? 'text-[26px] sm:text-[28px]' : 'text-[34px] sm:text-[38px]'} font-semibold tabular-nums leading-none tracking-[-0.025em] {prov.kind === 'estimated'
						? 'text-[var(--status-info)]'
						: 'text-[var(--text-primary)]'}"
				>
					{prov.displayValue}
				</span>

				{#if deltaLabel}
					<span class="text-[13px] font-semibold {prov.toneClass}">
						{activeVal !== null && activeVal < low ? '↓ ' : ''}{deltaLabel}
					</span>
				{/if}
			</div>

			<span
				class="inline-flex items-center gap-1.5 rounded-full border px-2.5 py-1 text-[12px] font-semibold max-w-full {prov.badgeBgClass}"
			>
				<span
					class="h-2 w-2 rounded-full shrink-0 {prov.kind === 'measured'
						? 'bg-[var(--status-ok-text)]'
						: prov.kind === 'stale'
							? 'bg-[var(--status-warn-text)]'
							: prov.kind === 'estimated'
								? 'bg-[var(--status-info)]'
								: 'bg-[var(--text-muted)]/50'}"
					aria-hidden="true"
				></span>
				<span class="truncate">{prov.badgeLabel}</span>
			</span>
		</div>
	{/if}

	<!-- Callout pill above active reading pin when expanded -->
	{#if !compact && activeVal !== null && activeVal !== undefined}
		<div class="relative h-5 w-full select-none" aria-hidden="true">
			<span
				class="absolute -translate-x-1/2 bottom-0 font-mono text-[12px] font-bold tabular-nums text-[var(--text-primary)]"
				style="left: {Math.max(8, Math.min(92, clampPct(activeVal)))}%;"
			>
				{activeVal.toFixed(1)}%
			</span>
		</div>
	{/if}

	<!-- 3-Segment Horizontal Moisture Range Bar (Below / Suitable / Above) -->
	<div
		class="relative h-3 w-full rounded-full overflow-visible"
		role="img"
		aria-label={`${prov.displayValue}, ${prov.badgeLabel}, ${zoneCopy.suitable}`}
	>
		<div class="flex h-full w-full rounded-full overflow-hidden border border-black/5 dark:border-white/10">
			<div
				class="h-full transition-[width] duration-300 ease-out"
				style="width: {low}%; background-color: #F3C4A3;"
			></div>
			<div
				class="h-full transition-[width] duration-300 ease-out"
				style="width: {high - low}%; background-color: #6CC093;"
			></div>
			<div
				class="h-full transition-[width] duration-300 ease-out"
				style="width: {100 - high}%; background-color: #FCE3CA;"
			></div>
		</div>

		<!-- 24h predicted marker (small subtle diamond) -->
		{#if predicted24h !== null && predicted24h !== undefined && currentMoisture !== null && !compact}
			<div
				class="absolute top-1/2 -translate-y-1/2 -translate-x-1/2 h-3 w-3 rotate-45 border-2 border-[var(--status-info)] bg-[var(--bg-card)] shadow-xs transition-[left] duration-300 ease-out"
				style="left: {clampPct(predicted24h)}%;"
				title={`Predicted tomorrow: ~${predicted24h.toFixed(1)}%`}
			></div>
		{/if}

		<!-- Crisp vertical pin marker at current measurement -->
		{#if activeVal !== null && activeVal !== undefined}
			<div
				class="absolute -top-1 -bottom-1 -translate-x-1/2 flex items-center justify-center transition-[left] duration-300 ease-out"
				style="left: {clampPct(activeVal)}%;"
			>
				{#if compact}
					<span
						class="h-4.5 w-4.5 rounded-full border-2 border-[#FFFFFF] dark:border-[#18221D] shadow-sm {prov.kind === 'measured'
							? activeVal < low
								? 'bg-[#D6783A]'
								: activeVal > high
									? 'bg-[#D59D2E]'
									: 'bg-[#184E3B]'
							: 'bg-[#C87D2F]'}"
					></span>
				{:else}
					<span class="h-5 w-[3.5px] rounded-full bg-[#192820] dark:bg-[#F5F7F5] shadow-xs"></span>
				{/if}
			</div>
		{/if}
	</div>

	{#if compact}
		<div class="flex flex-wrap items-center justify-between gap-2 text-[12.5px] text-[var(--text-secondary)]">
			<span class="font-medium text-[var(--text-primary)]">{zoneCopy.suitableShort}</span>
			{#if !thresholdCropBand}
				<span class="text-[var(--status-warn-text)]">{provenanceLine}</span>
			{:else if cropType}
				<span class="text-[var(--text-muted)]">{provenanceLine}</span>
			{/if}
		</div>
	{:else}
		<!-- Axis scale labels matching Soil Moisture reference -->
		<div class="relative flex items-center justify-between text-[11.5px] font-mono tabular-nums text-[var(--text-muted)]">
			<span>0%</span>
			<span>{low}%</span>
			<span>{high}%</span>
			<span>100%</span>
		</div>

		<!-- Legend row (Below range · Suitable · Above range) -->
		<div class="flex flex-wrap items-center justify-between gap-2 pt-0.5 text-[12.5px] text-[var(--text-secondary)]">
			<div class="flex flex-wrap items-center gap-x-4 gap-y-1">
				<span class="inline-flex items-center gap-1.5">
					<span class="h-2.5 w-2.5 rounded-full" style="background-color: #F3C4A3;"></span>
					<span>{zoneCopy.below}</span>
				</span>
				<span class="inline-flex items-center gap-1.5 font-medium text-[var(--text-primary)]">
					<span class="h-2.5 w-2.5 rounded-full" style="background-color: #6CC093;"></span>
					<span>{zoneCopy.suitable}</span>
				</span>
				<span class="inline-flex items-center gap-1.5">
					<span class="h-2.5 w-2.5 rounded-full" style="background-color: #FCE3CA;"></span>
					<span>{zoneCopy.above}</span>
				</span>
			</div>

			{#if predicted24h !== null && predicted24h !== undefined && currentMoisture !== null}
				<span class="font-mono text-[12px] tabular-nums text-[var(--status-info)] font-medium">
					{$currentLanguage === 'hi' ? 'कल अनुमान' : $currentLanguage === 'kn' ? 'ನಾಳೆ ಅಂದಾಜು' : '24h est.'}: ~{predicted24h.toFixed(1)}%{modelOutOfDistribution ? ' *' : ''}
				</span>
			{/if}
		</div>
	{/if}
</div>
