<script lang="ts">
	import { onMount } from 'svelte';
	import * as echarts from 'echarts';
	import { currentLanguage } from '$lib/i18n';
	import { getChartPalette, observeChartContainer } from '$lib/chartTheme';

	export interface MoisturePoint {
		time: string;
		moisture: number | null;
		predicted?: boolean;
		source?: string;
	}

	interface Props {
		title?: string;
		subtitle?: string;
		readings?: MoisturePoint[];
		predicted24h?: number | null;
		fc?: number | null;
		madp?: number | null;
		thresholdHigh?: number | null;
		pwp?: number | null;
		freshnessLabel?: string;
		height?: number;
	}

	let {
		title = '',
		subtitle = '',
		readings = [],
		predicted24h = null,
		fc = null,
		madp = null,
		thresholdHigh = null,
		pwp = null,
		freshnessLabel = '',
		height = 290
	}: Props = $props();

	let chartCopy = $derived.by(() => {
		if ($currentLanguage === 'hi') {
			return {
				defaultTitle: 'मिट्टी की नमी का रुझान',
				defaultSubtitle: 'दर्ज की गई नमी और अगले 24 घंटे का अनुमान',
				measuredName: 'मापी गई नमी',
				estimateName: '24 घंटे अनुमान',
				estimateAxis: '+24 घंटे',
				suitableMin: 'न्यूनतम सीमा',
				suitableMax: 'अधिकतम सीमा',
				fieldCapacity: 'पूर्ण क्षमता',
				dryStress: 'सूखा स्तर',
				rangeLabel: 'सही सीमा',
				optimalBand: 'सही सीमा के भीतर',
				belowMin: 'न्यूनतम सीमा से कम',
				aboveMax: 'अधिकतम सीमा से अधिक',
				dryZone: 'जड़ों के लिए बहुत कम नमी',
				emptyTitle: 'अभी कोई मिट्टी की जाँच दर्ज नहीं है',
				emptyBody: 'नमी का ग्राफ और 24 घंटे का अनुमान देखने के लिए सेंसर जोड़ें या हाथ से जाँच दर्ज करें।'
			};
		}
		if ($currentLanguage === 'kn') {
			return {
				defaultTitle: 'ಮಣ್ಣಿನ ತೇವಾಂಶ ಪ್ರವೃತ್ತಿ',
				defaultSubtitle: 'ದಾಖಲಾದ ತೇವಾಂಶ ಮತ್ತು ಮುಂದಿನ 24 ಗಂಟೆಯ ಅಂದಾಜು',
				measuredName: 'ಅಳೆದ ತೇವಾಂಶ',
				estimateName: '24 ಗಂಟೆ ಅಂದಾಜು',
				estimateAxis: '+24 ಗಂಟೆ',
				suitableMin: 'ಕನಿಷ್ಠ ಮಿತಿ',
				suitableMax: 'ಗರಿಷ್ಠ ಮಿತಿ',
				fieldCapacity: 'ಪೂರ್ಣ ಸಾಮರ್ಥ್ಯ',
				dryStress: 'ಒಣಗುವ ಹಂತ',
				rangeLabel: 'ಸೂಕ್ತ ಮಿತಿ',
				optimalBand: 'ಸೂಕ್ತ ಮಿತಿಯಲ್ಲಿದೆ',
				belowMin: 'ಕನಿಷ್ಠ ಮಿತಿಗಿಂತ ಕಡಿಮೆ',
				aboveMax: 'ಗರಿಷ್ಠ ಮಿತಿಗಿಂತ ಹೆಚ್ಚು',
				dryZone: 'ಬೇರುಗಳಿಗೆ ಬಹಳ ಕಡಿಮೆ ತೇವಾಂಶ',
				emptyTitle: 'ಇನ್ನೂ ಯಾವುದೇ ಮಣ್ಣಿನ ತಪಾಸಣೆ ದಾಖಲಾಗಿಲ್ಲ',
				emptyBody: 'ತೇವಾಂಶದ ಗ್ರಾಫ್ ಮತ್ತು 24 ಗಂಟೆ ಅಂದಾಜನ್ನು ನೋಡಲು ಸೆನ್ಸರ್ ಸೇರಿಸಿ ಅಥವಾ ತಪಾಸಣೆ ದಾಖಲಿಸಿ.'
			};
		}
		return {
			defaultTitle: 'Soil moisture trend',
			defaultSubtitle: 'Recorded soil readings with 24-hour estimate',
			measuredName: 'Measured moisture',
			estimateName: '24h estimate',
			estimateAxis: '+24h est.',
			suitableMin: 'Suitable min',
			suitableMax: 'Suitable max',
			fieldCapacity: 'Field capacity',
			dryStress: 'Dry stress level',
			rangeLabel: 'Suitable',
			optimalBand: 'Within suitable range',
			belowMin: 'Below suitable minimum',
			aboveMax: 'Above suitable maximum',
			dryZone: 'Dry stress zone',
			emptyTitle: 'No sensor readings recorded yet',
			emptyBody: 'Record a soil moisture check or connect a field sensor to view moisture trends over time.'
		};
	});

	let chartContainer: HTMLDivElement | null = $state(null);
	let chartInstance: echarts.ECharts | null = null;

	let validReadings = $derived((readings || []).filter((r) => r.moisture !== null && r.moisture !== undefined));

	function renderChart() {
		if (!chartContainer || validReadings.length === 0) return;
		if (!chartInstance) {
			chartInstance = echarts.init(chartContainer);
		}

		const palette = getChartPalette();
		const labels = validReadings.map((r) => r.time);
		const measuredSeries: (number | null)[] = validReadings.map((r) => (r.predicted ? null : r.moisture));
		const forecastSeries: (number | null)[] = validReadings.map(() => null);

		const lastMeasuredIdx = measuredSeries.length - 1;
		const hasExplicitPredicted = validReadings.some((r) => r.predicted);
		if (hasExplicitPredicted) {
			validReadings.forEach((r, idx) => {
				if (r.predicted) {
					forecastSeries[idx] = r.moisture;
				}
			});
			// Bridge from last measured point into forecast series
			for (let i = validReadings.length - 1; i >= 0; i--) {
				if (!validReadings[i].predicted) {
					forecastSeries[i] = validReadings[i].moisture;
					break;
				}
			}
		} else if (predicted24h !== null && predicted24h !== undefined && lastMeasuredIdx >= 0) {
			labels.push(chartCopy.estimateAxis);
			measuredSeries.push(null);
			forecastSeries[lastMeasuredIdx] = measuredSeries[lastMeasuredIdx];
			forecastSeries.push(Number(predicted24h.toFixed(1)));
		}

		const upperBound = thresholdHigh ?? fc;
		const upperLabel = thresholdHigh != null ? chartCopy.suitableMax : chartCopy.fieldCapacity;

		const markLineData: any[] = [];
		if (upperBound != null) {
			markLineData.push({
				yAxis: upperBound,
				lineStyle: { color: palette.accent, type: 'dotted', width: 1 },
				label: { formatter: `${upperLabel} ${upperBound}%`, color: palette.accent, fontSize: 10, position: 'insideEndTop' }
			});
		}
		if (madp != null) {
			markLineData.push({
				yAxis: madp,
				lineStyle: { color: palette.warning, type: 'dashed', width: 1.2 },
				label: { formatter: `${chartCopy.suitableMin} ${madp}%`, color: palette.warning, fontSize: 10, position: 'insideEndTop' }
			});
		}
		if (pwp != null && (madp == null || pwp < madp - 4)) {
			markLineData.push({
				yAxis: pwp,
				lineStyle: { color: palette.danger, type: 'dotted', width: 1 },
				label: { formatter: `${chartCopy.dryStress} ${pwp}%`, color: palette.danger, fontSize: 10, position: 'insideEndBottom' }
			});
		}

		const series: echarts.SeriesOption[] = [
			{
				name: chartCopy.measuredName,
				type: 'line',
				data: measuredSeries,
				smooth: 0.25,
				symbol: 'circle',
				symbolSize: 6,
				itemStyle: { color: palette.accent },
				lineStyle: { width: 2.4, color: palette.accent },
				markLine: markLineData.length ? { symbol: 'none', silent: true, data: markLineData } : undefined
			}
		];

		if (forecastSeries.some((v) => v !== null)) {
			series.push({
				name: chartCopy.estimateName,
				type: 'line',
				data: forecastSeries,
				smooth: 0.2,
				symbol: 'diamond',
				symbolSize: 7,
				itemStyle: { color: palette.forecastLine },
				lineStyle: { width: 2, type: 'dashed', color: palette.forecastLine }
			});
		}

		const allValues = [...measuredSeries, ...forecastSeries].filter((v): v is number => v !== null);
		const boundVals = [pwp, madp, upperBound].filter((v): v is number => v != null);
		const minVal = Math.min(...allValues, ...(boundVals.length ? boundVals : allValues));
		const maxVal = Math.max(...allValues, ...(boundVals.length ? boundVals : allValues));
		const yMin = Math.max(0, Math.floor((minVal - 8) / 5) * 5);
		const yMax = Math.min(100, Math.ceil((maxVal + 8) / 5) * 5);

		const option: echarts.EChartsOption = {
			animationDuration: 320,
			grid: { containLabel: true, top: 24, right: 28, bottom: forecastSeries.some((v) => v !== null) ? 42 : 24, left: 10 },
			tooltip: {
				trigger: 'axis',
				confine: true,
				backgroundColor: palette.tooltipBg,
				borderColor: palette.tooltipBorder,
				borderWidth: 1,
				padding: [10, 12],
				textStyle: { color: palette.textPrimary, fontSize: 12, fontFamily: 'Manrope, sans-serif' },
				formatter: (params: any) => {
					const list = Array.isArray(params) ? params : [params];
					const valid = list.filter((item: any) => item.value !== null && item.value !== undefined);
					if (!valid.length) return '';
					const label = valid[0].axisValueLabel || valid[0].name;
					const rows = valid
						.map((item: any) => {
							const v = Number(item.value);
							let status = chartCopy.optimalBand;
							let col = palette.accent;
							if (pwp != null && v <= pwp) {
								status = chartCopy.dryZone;
								col = palette.danger;
							} else if (madp != null && v < madp) {
								status = chartCopy.belowMin;
								col = palette.warning;
							} else if (upperBound != null && v > upperBound) {
								status = chartCopy.aboveMax;
								col = palette.forecastLine;
							}
							return `<div style="margin-top:4px;display:flex;align-items:center;justify-content:space-between;gap:14px;">
								<span style="color:${palette.textSecondary};font-size:12px;">${item.seriesName}</span>
								<strong style="font-family:'JetBrains Mono',monospace;font-variant-numeric:tabular-nums;color:${palette.textPrimary};">${v.toFixed(1)}%</strong>
							</div>
							<div style="font-size:11px;color:${col};margin-top:2px;">${status}</div>`;
						})
						.join('');
					return `<div style="font-size:11px;font-weight:600;color:${palette.textMuted};">${label}</div>${rows}`;
				}
			},
			legend: forecastSeries.some((v) => v !== null)
				? {
						bottom: 0,
						icon: 'circle',
						itemWidth: 8,
						itemHeight: 8,
						textStyle: { color: palette.textSecondary, fontSize: 11 }
					}
				: undefined,
			xAxis: {
				type: 'category',
				data: labels,
				boundaryGap: false,
				axisLine: { lineStyle: { color: palette.axisLine } },
				axisTick: { show: false },
				axisLabel: { color: palette.textMuted, fontSize: 11 }
			},
			yAxis: {
				type: 'value',
				min: yMin,
				max: yMax,
				axisLabel: { formatter: '{value}%', color: palette.textMuted, fontSize: 11 },
				splitLine: { lineStyle: { color: palette.gridLine, type: 'dashed' } }
			},
			series
		};

		chartInstance.setOption(option, true);
	}

	onMount(() => {
		renderChart();
		return observeChartContainer(
			chartContainer,
			() => chartInstance,
			() => renderChart(),
			() => {
				chartInstance = null;
			}
		);
	});

	$effect(() => {
		validReadings;
		predicted24h;
		fc;
		madp;
		thresholdHigh;
		pwp;
		chartCopy;
		if (validReadings.length > 0 && chartContainer) {
			renderChart();
		}
	});
</script>

<div class="v-card p-5">
	<div class="flex flex-wrap items-start justify-between gap-3 mb-4">
		<div>
			<h3 class="text-[15px] font-semibold text-[var(--text-primary)] tracking-[-0.01em]">{title || chartCopy.defaultTitle}</h3>
			<p class="text-[13px] text-[var(--text-secondary)] mt-0.5">{subtitle || chartCopy.defaultSubtitle}</p>
		</div>
		<div class="flex flex-wrap items-center gap-2 text-[12px] text-[var(--text-secondary)]">
			{#if freshnessLabel}
				<span class="font-mono text-[11px] px-2 py-0.5 rounded bg-[var(--bg-raised)] border border-[var(--border-hairline)]">
					{freshnessLabel}
				</span>
			{/if}
			{#if madp != null && (thresholdHigh != null || fc != null)}
				<span class="font-mono tabular-nums text-[11px] text-[var(--text-muted)]">
					{chartCopy.rangeLabel} {madp}–{thresholdHigh ?? fc}%
				</span>
			{:else if madp != null}
				<span class="font-mono tabular-nums text-[11px] text-[var(--text-muted)]">
					{chartCopy.suitableMin} {madp}%
				</span>
			{/if}
		</div>
	</div>

	{#if validReadings.length === 0}
		<div class="h-[220px] flex flex-col items-center justify-center text-center px-4 rounded-lg border border-dashed border-[var(--border-hairline)] bg-[var(--bg-page)]">
			<p class="text-[13px] font-medium text-[var(--text-primary)]">{chartCopy.emptyTitle}</p>
			<p class="text-[12px] text-[var(--text-secondary)] mt-1 max-w-sm">
				{chartCopy.emptyBody}
			</p>
		</div>
	{:else}
		<div bind:this={chartContainer} style="height: {height}px; width: 100%;"></div>
	{/if}
</div>
