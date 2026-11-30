import type * as echarts from 'echarts';

export interface ChartPalette {
	isDark: boolean;
	textPrimary: string;
	textSecondary: string;
	textMuted: string;
	gridLine: string;
	axisLine: string;
	tooltipBg: string;
	tooltipBorder: string;
	accent: string;
	secondaryLine: string;
	forecastLine: string;
	warning: string;
	danger: string;
	barColor: string;
}

export function getChartPalette(): ChartPalette {
	const isDark = typeof document !== 'undefined' && document.documentElement.classList.contains('dark');
	return {
		isDark,
		textPrimary: isDark ? '#F1F3EF' : '#171B17',
		textSecondary: isDark ? '#C2C9C3' : '#373E37',
		textMuted: isDark ? '#9CA69D' : '#4A524A',
		gridLine: isDark ? 'rgba(52, 60, 54, 0.7)' : 'rgba(24, 28, 24, 0.11)',
		axisLine: isDark ? '#2E352F' : '#DCDAD1',
		tooltipBg: isDark ? '#1C201D' : '#FFFEFA',
		tooltipBorder: isDark ? '#2E352F' : '#DCDAD1',
		accent: isDark ? '#7CC49E' : '#184E3B',
		secondaryLine: isDark ? '#78B4E0' : '#1D689C',
		forecastLine: isDark ? '#78B4E0' : '#1D689C',
		warning: isDark ? '#E9B664' : '#B45309',
		danger: isDark ? '#F08D86' : '#C82829',
		barColor: isDark ? 'rgba(124, 196, 158, 0.58)' : 'rgba(24, 78, 59, 0.78)'
	};
}

export function observeChartContainer(
	container: HTMLElement | null,
	getInstance: () => echarts.ECharts | null,
	onThemeChange: () => void,
	onDispose: () => void
): () => void {
	const resizeObs = new ResizeObserver(() => {
		const inst = getInstance();
		if (inst) {
			inst.resize();
		} else {
			onThemeChange();
		}
	});
	if (container) resizeObs.observe(container);
	const themeObs = new MutationObserver(onThemeChange);
	themeObs.observe(document.documentElement, { attributes: true, attributeFilter: ['class'] });
	return () => {
		resizeObs.disconnect();
		themeObs.disconnect();
		getInstance()?.dispose();
		onDispose();
	};
}
