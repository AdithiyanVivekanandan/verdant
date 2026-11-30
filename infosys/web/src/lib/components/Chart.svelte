<script lang="ts">
	import { onMount } from 'svelte';
	import * as echarts from 'echarts';
	import { getChartPalette, observeChartContainer } from '$lib/chartTheme';
	import type { ChartSpec } from '$lib/types';

	interface Props {
		spec: ChartSpec;
		height?: number;
		compact?: boolean;
		embedded?: boolean;
	}

	let { spec, height = 240, compact = false, embedded = false }: Props = $props();

	let chartContainer: HTMLDivElement | null = $state(null);
	let chartInstance: echarts.ECharts | null = null;

	function renderChart() {
		if (!chartContainer || !spec || !spec.series || spec.series.length === 0) return;
		if (chartContainer.clientWidth === 0) return;
		if (!chartInstance) {
			chartInstance = echarts.init(chartContainer, undefined, { renderer: 'svg' });
		}

		const palette = getChartPalette();
		const colors = [palette.accent, palette.secondaryLine, palette.warning, palette.danger];

		const echartsSeries: echarts.SeriesOption[] = spec.series.map((s, idx) => {
			const color = s.type === 'bar' ? palette.barColor : colors[idx % colors.length];
			const base: any = {
				name: s.name,
				type: s.type || 'line',
				data: s.values,
				smooth: s.type === 'line' ? 0.22 : undefined,
				symbol: s.type === 'line' ? 'circle' : undefined,
				symbolSize: s.type === 'line' ? 5 : undefined,
				connectNulls: false,
				itemStyle: {
					color,
					borderRadius: s.type === 'bar' ? [4, 4, 0, 0] : undefined
				},
				lineStyle:
					s.type === 'line'
						? {
								width: s.dashed ? 2 : 2.2,
								color,
								type: s.dashed ? 'dashed' : 'solid'
							}
						: undefined,
				barMaxWidth: s.type === 'bar' ? 28 : undefined
			};

			if (idx === 0 && s.type === 'line' && (spec.threshold_low != null || spec.threshold_high != null)) {
				const markLines: any[] = [];
				if (spec.threshold_low != null) {
					markLines.push({
						yAxis: spec.threshold_low,
						name: 'Low threshold',
						lineStyle: { color: palette.warning, type: 'dashed', width: 1 },
						label: {
							formatter: `Min ${spec.threshold_low}${spec.y_axis_unit || ''}`,
							color: palette.warning,
							fontSize: 10,
							position: 'insideEndTop'
						}
					});
				}
				if (spec.threshold_high != null) {
					markLines.push({
						yAxis: spec.threshold_high,
						name: 'High threshold',
						lineStyle: { color: palette.accent, type: 'dotted', width: 1 },
						label: {
							formatter: `Max ${spec.threshold_high}${spec.y_axis_unit || ''}`,
							color: palette.accent,
							fontSize: 10,
							position: 'insideStartTop'
						}
					});
				}
				if (markLines.length > 0) {
					base.markLine = { symbol: 'none', silent: true, data: markLines };
				}
			}

			return base;
		});

		const unitTrim = (spec.y_axis_unit || '').trim();
		const formatAxisValue = (val: number) => {
			if (unitTrim === 'L' || unitTrim === 'litres' || Math.abs(val) >= 10000) {
				if (Math.abs(val) >= 100000) return `${(val / 1000).toFixed(0)}k${unitTrim ? ' ' + unitTrim : ''}`;
				if (Math.abs(val) >= 10000) return `${(val / 1000).toFixed(1)}k${unitTrim ? ' ' + unitTrim : ''}`;
				if (Math.abs(val) >= 1000) return `${(val / 1000).toFixed(1)}k${unitTrim ? ' ' + unitTrim : ''}`;
				return `${Math.round(val)}${unitTrim ? ' ' + unitTrim : ''}`;
			}
			return `${val}${spec.y_axis_unit ? spec.y_axis_unit : ''}`;
		};

		const containerW = chartContainer.clientWidth || (typeof window !== 'undefined' ? window.innerWidth : 800);
		const denseNarrowX = containerW < 480 && (spec.x_axis_labels?.length || 0) >= 4;

		const option: echarts.EChartsOption = {
			animationDuration: 180,
			grid: {
				containLabel: true,
				top: compact ? 24 : 30,
				right: compact ? 12 : 16,
				bottom: spec.series.length > 1 ? (denseNarrowX ? 54 : 42) : denseNarrowX ? 34 : 24,
				left: compact ? 6 : 10
			},
			tooltip: {
				trigger: 'axis',
				confine: true,
				backgroundColor: palette.tooltipBg,
				borderColor: palette.tooltipBorder,
				borderWidth: 1,
				padding: [8, 12],
				textStyle: { color: palette.textPrimary, fontSize: 12, fontFamily: 'Manrope, sans-serif' },
				formatter: (params: any) => {
					const items = Array.isArray(params) ? params : [params];
					if (!items.length) return '';
					const label = items[0].axisValueLabel || items[0].name || '';
					const rows = items
						.filter((item: any) => item.value !== null && item.value !== undefined)
						.map((item: any) => {
							const unit = spec.series[item.seriesIndex]?.unit ?? spec.y_axis_unit ?? '';
							const val =
								typeof item.value === 'number'
									? item.value >= 100
										? Math.round(item.value).toLocaleString()
										: item.value.toFixed(1)
									: item.value;
							return `<div style="display:flex;align-items:center;justify-content:space-between;gap:14px;margin-top:4px;font-size:12px;">
								<span style="display:inline-flex;align-items:center;gap:6px;color:${palette.textSecondary};">
									<span style="width:7px;height:7px;border-radius:50%;background:${item.color};"></span>
									${item.seriesName}
								</span>
								<strong style="font-family:'JetBrains Mono',monospace;font-variant-numeric:tabular-nums;color:${palette.textPrimary};">${val}${unit}</strong>
							</div>`;
						})
						.join('');
					return `<div style="font-size:11px;font-weight:600;color:${palette.textMuted};margin-bottom:2px;">${label}</div>${rows}`;
				}
			},
			legend:
				spec.series.length > 1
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
				data: spec.x_axis_labels || [],
				axisLine: { lineStyle: { color: palette.axisLine } },
				axisTick: { show: false },
				axisLabel: denseNarrowX
					? {
							color: palette.textMuted,
							fontSize: 10,
							interval: 0,
							rotate: 26,
							width: 68,
							overflow: 'truncate'
						}
					: { color: palette.textMuted, fontSize: 11, hideOverlap: true }
			},
			yAxis: {
				type: 'value',
				minInterval: unitTrim === 'L' ? 1 : undefined,
				splitNumber: compact ? 4 : 5,
				axisLine: { show: false },
				axisTick: { show: false },
				axisLabel: {
					color: palette.textMuted,
					fontSize: 11,
					formatter: formatAxisValue
				},
				splitLine: { lineStyle: { color: palette.gridLine, type: 'dashed' } }
			},
			series: echartsSeries
		};

		chartInstance.setOption(option, true);
	}

	let stopObserver: (() => void) | null = null;

	onMount(() => {
		return () => {
			stopObserver?.();
			stopObserver = null;
		};
	});

	$effect(() => {
		const el = chartContainer;
		spec;
		if (el && !stopObserver) {
			stopObserver = observeChartContainer(
				el,
				() => chartInstance,
				() => renderChart(),
				() => {
					chartInstance = null;
				}
			);
		}
		renderChart();
	});
</script>

<div class={embedded ? '' : `v-card ${compact ? 'p-3.5' : 'p-5'}`}>
	{#if !embedded}
		<div class="flex items-start justify-between gap-3 mb-2">
			<div>
				<h4 class="text-[13px] font-semibold text-[var(--text-primary)] leading-snug">{spec.title}</h4>
				{#if spec.subtitle}
					<p class="text-[12px] text-[var(--text-secondary)] mt-0.5">{spec.subtitle}</p>
				{/if}
			</div>
			{#if spec.data_freshness}
				<span class="text-[11px] font-mono px-2 py-0.5 rounded bg-[var(--bg-raised)] border border-[var(--border-hairline)] text-[var(--text-secondary)] shrink-0">
					{spec.data_freshness}
				</span>
			{/if}
		</div>
	{/if}

	{#if !spec.x_axis_labels?.length || !spec.series?.length}
		<div class="h-36 flex items-center justify-center text-[13px] text-[var(--text-muted)] border border-dashed border-[var(--border-hairline)] rounded-lg">
			No series data available for this chart.
		</div>
	{:else}
		<div bind:this={chartContainer} style="height: {height}px; width: 100%;"></div>
	{/if}
</div>
