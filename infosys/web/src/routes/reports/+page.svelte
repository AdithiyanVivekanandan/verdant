<script lang="ts">
  import { onMount } from 'svelte';
  import Icon from '$lib/components/Icon.svelte';
  import Chart from '$lib/components/Chart.svelte';
  import { api, ApiError, getCachedMeta } from '$lib/api';
  import { currentLanguage } from '$lib/i18n';
  import { resolveMoistureProvenance } from '$lib/cropIdentity';
  import { pt, formatLitresCompact, formatTimeAgoIso } from '$lib/plainLanguage';
  import type {
    ChartSpec,
    FarmDecisionOverview,
    FieldDecision,
    WaterUsage,
    WaterUsageTrends
  } from '$lib/types';

  type WindowKey = 'weekly' | 'monthly' | '90d' | 'all';
  type BreakdownTab = 'crop' | 'field';

  const PERIOD_TO_DAYS: Record<WindowKey, number> = {
    weekly: 7,
    monthly: 30,
    '90d': 90,
    all: 0
  };

  let loading = $state(true);
  let error = $state('');
  let windowKey: WindowKey = $state('monthly');
  let selectedFieldId: string = $state('all');
  let breakdownTab: BreakdownTab = $state('crop');
  let fields: FieldDecision[] = $state([]);

  let usage: WaterUsage | null = $state(null);
  let trends: WaterUsageTrends | null = $state(null);
  let cachedAt: string | null = $state(null);

  let copy = $derived(pt($currentLanguage));

  let labels = $derived.by(() => {
    if ($currentLanguage === 'hi') {
      return {
        pageTitle: 'आपकी भूमि की प्रतिक्रिया।',
        subtitle: 'चुनी हुई समय-सीमा में खेत नमी तुलना और मापा गया सिंचाई इतिहास',
        comparisonBarTitle: 'खेत नमी तुलना',
        comparisonBarSub: 'प्रत्येक खेत की वर्तमान या अनुमानित मिट्टी नमी',
        windowAria: 'समय अवधि चुनें',
        fieldAria: 'खेत चुनें',
        allFieldsOpt: 'सभी खेत',
        winWeekly: 'पिछले 7 दिन',
        winMonthly: 'पिछले 30 दिन',
        win90d: 'पिछले 90 दिन',
        winAll: 'पूरा दर्ज इतिहास',
        periodLabels: {
          weekly: 'पिछले 7 दिन',
          monthly: 'पिछले 30 दिन',
          '90d': 'पिछले 90 दिन',
          all: 'पूरा दर्ज इतिहास'
        } as Record<WindowKey, string>,
        downloadCsv: 'CSV डाउनलोड करें',
        kpiWindowTitle: 'चुनी गई अवधि में कुल पानी',
        kpiMeasuredEvents: (n: number) => `${n} मापे गए कार्य`,
        kpi7dTitle: 'पिछले 7 दिन का कुल पानी',
        kpi7dSub: 'ताज़ा 7-दिन जांच',
        kpiUnmeasuredTitle: 'बिना माप वाले कार्य',
        kpiUnmeasuredSub: 'कोई अनुमानित संख्या नहीं जोड़ी गई',
        kpiAllTimeTitle: 'कुल दर्ज इतिहास',
        kpiAllTimeSub: (n: number) => `कुल ${n} मापे गए कार्य`,
        emptyWindowTitle: (p: string) => `${p} में कोई मापी गई सिंचाई दर्ज नहीं है`,
        emptyWindowBody: (litres: number, count: number) => `पिछले महीनों में ${Math.round(litres).toLocaleString()} L पानी दर्ज हुआ है (${count} मापे गए कार्य)।`,
        viewAllBtn: 'पूरा इतिहास देखें',
        chartMonthlyBase: 'मासिक पानी उपयोग',
        chartDailyBase: 'दैनिक पानी उपयोग',
        chartTrendSub: 'केवल मापी गई सिंचाई मात्रा शामिल है',
        waterDeliveredSeries: 'दिया गया पानी (L)',
        zeroDeliveredTitle: (t: string) => t,
        zeroDeliveredBody: 'इस अवधि में 0 L दर्ज हुआ है। पुराना रिकॉर्ड देखने के लिए 90 दिन या पूरा इतिहास चुनें।',
        comparisonTitle: 'फसल और खेत के अनुसार तुलना',
        tabByCrop: 'फसल के अनुसार',
        tabByField: 'खेत के अनुसार',
        chartCropTitle: 'फसल के अनुसार पानी उपयोग',
        chartFieldTitle: 'खेत के अनुसार पानी उपयोग',
        chartExactSub: 'चुनी हुई अवधि का वास्तविक जोड़',
        noCropTotals: 'इस अवधि में फसल के अनुसार कोई मापा डेटा नहीं है।',
        noFieldTotals: 'इस अवधि में खेत के अनुसार कोई मापा डेटा नहीं है।',
        breakdownHeading: (p: string) => `फसल / खेत विवरण (${p})`,
        eventsHeading: (n: number) => `सिंचाई इतिहास (${n})`,
        measuredEventsCount: (n: number) => `${n} मापे गए कार्य`,
        thCrop: 'फसल',
        thField: 'खेत',
        thVolume: 'मात्रा',
        thEvents: 'कार्य',
        thDate: 'तारीख',
        thMethod: 'तरीका',
        thDelivered: 'दिया पानी',
        notMeasured: 'मापा नहीं गया',
        noEventsWindow: 'इस अवधि में कोई सिंचाई कार्य दर्ज नहीं है।',
        csvHeaders: ['खेत', 'तारीख', 'मापा पानी (L)', 'अवधि (मिनट)', 'तरीका'],
        csvUnmeasured: 'मापा नहीं गया'
      };
    }
    if ($currentLanguage === 'kn') {
      return {
        pageTitle: 'ನಿಮ್ಮ ಭೂಮಿಯ ಪ್ರತಿಕ್ರಿಯೆ.',
        subtitle: 'ಆಯ್ದ ಅವಧಿಯಲ್ಲಿ ಹೊಲಗಳ ತೇವಾಂಶ ಹೋಲಿಕೆ ಮತ್ತು ಅಳೆದ ನೀರಾವರಿ ಇತಿಹಾಸ',
        comparisonBarTitle: 'ಹೊಲದ ತೇವಾಂಶ ಹೋಲಿಕೆ',
        comparisonBarSub: 'ಪ್ರತಿ ಹೊಲದ ಪ್ರಸ್ತುತ ಅಥವಾ ಅಂದಾಜು ತೇವಾಂಶ',
        windowAria: 'ಕಾಲಾವಧಿ ಆಯ್ಕೆಮಾಡಿ',
        fieldAria: 'ಹೊಲ ಆಯ್ಕೆಮಾಡಿ',
        allFieldsOpt: 'ಎಲ್ಲಾ ಹೊಲಗಳು',
        winWeekly: 'ಕಳೆದ 7 ದಿನಗಳು',
        winMonthly: 'ಕಳೆದ 30 ದಿನಗಳು',
        win90d: 'ಕಳೆದ 90 ದಿನಗಳು',
        winAll: 'ಎಲ್ಲಾ ದಾಖಲಾದ ಇತಿಹಾಸ',
        periodLabels: {
          weekly: 'ಕಳೆದ 7 ದಿನಗಳು',
          monthly: 'ಕಳೆದ 30 ದಿನಗಳು',
          '90d': 'ಕಳೆದ 90 ದಿನಗಳು',
          all: 'ಎಲ್ಲಾ ದಾಖಲಾದ ಇತಿಹಾಸ'
        } as Record<WindowKey, string>,
        downloadCsv: 'CSV ಡೌನ್‌ಲೋಡ್ ಮಾಡಿ',
        kpiWindowTitle: 'ಆಯ್ದ ಅವಧಿಯ ಒಟ್ಟು ನೀರು',
        kpiMeasuredEvents: (n: number) => `${n} ಅಳೆದ ನೀರಾವರಿಗಳು`,
        kpi7dTitle: 'ಕಳೆದ 7 ದಿನದ ಒಟ್ಟು ನೀರು',
        kpi7dSub: 'ಇತ್ತೀಚಿನ 7 ದಿನದ ಲೆಕ್ಕ',
        kpiUnmeasuredTitle: 'ಅಳತೆ ಇಲ್ಲದ ದಾಖಲೆಗಳು',
        kpiUnmeasuredSub: 'ಯಾವುದೇ ಅಂದಾಜು ಸೇರಿಸಿಲ್ಲ',
        kpiAllTimeTitle: 'ಒಟ್ಟು ದಾಖಲಾದ ಇತಿಹಾಸ',
        kpiAllTimeSub: (n: number) => `ಒಟ್ಟು ${n} ಅಳೆದ ದಾಖಲೆಗಳು`,
        emptyWindowTitle: (p: string) => `${p} ಅವಧಿಯಲ್ಲಿ ಅಳೆದ ನೀರಾವರಿ ದಾಖಲಾಗಿಲ್ಲ`,
        emptyWindowBody: (litres: number, count: number) => `ಹಿಂದಿನ ತಿಂಗಳುಗಳಲ್ಲಿ ${Math.round(litres).toLocaleString()} L ನೀರು ದಾಖಲಾಗಿದೆ (${count} ಅಳೆದ ದಾಖಲೆಗಳು).`,
        viewAllBtn: 'ಎಲ್ಲಾ ಇತಿಹಾಸ ನೋಡಿ',
        chartMonthlyBase: 'ತಿಂಗಳ ನೀರಿನ ಬಳಕೆ',
        chartDailyBase: 'ದೈನಂದಿನ ನೀರಿನ ಬಳಕೆ',
        chartTrendSub: 'ಅಳೆದ ನೀರಾವರಿ ಪ್ರಮಾಣ ಮಾತ್ರ ಸೇರಿಸಲಾಗಿದೆ',
        waterDeliveredSeries: 'ಕೊಟ್ಟ ನೀರು (L)',
        zeroDeliveredTitle: (t: string) => t,
        zeroDeliveredBody: 'ಈ ಅವಧಿಯಲ್ಲಿ 0 L ದಾಖಲಾಗಿದೆ. ಹಳೆಯ ದಾಖಲೆ ನೋಡಲು 90 ದಿನ ಅಥವಾ ಪೂರ್ಣ ಇತಿಹಾಸ ಆಯ್ಕೆಮಾಡಿ.',
        comparisonTitle: 'ಬೆಳೆ ಮತ್ತು ಹೊಲದ ಪ್ರಕಾರ ಹೋಲಿಕೆ',
        tabByCrop: 'ಬೆಳೆ ಪ್ರಕಾರ',
        tabByField: 'ಹೊಲ ಪ್ರಕಾರ',
        chartCropTitle: 'ಬೆಳೆಗೆ ಬಳಸಿದ ನೀರು',
        chartFieldTitle: 'ಹೊಲಕ್ಕೆ ಬಳಸಿದ ನೀರು',
        chartExactSub: 'ಆಯ್ದ ಅವಧಿಯ ನಿಖರ ಒಟ್ಟು',
        noCropTotals: 'ಈ ಅವಧಿಯಲ್ಲಿ ಬೆಳೆ ಪ್ರಕಾರ ಅಳೆದ ನೀರು ದಾಖಲಾಗಿಲ್ಲ.',
        noFieldTotals: 'ಈ ಅವಧಿಯಲ್ಲಿ ಹೊಲ ಪ್ರಕಾರ ಅಳೆದ ನೀರು ದಾಖಲಾಗಿಲ್ಲ.',
        breakdownHeading: (p: string) => `ವಿವರಗಳು (${p})`,
        eventsHeading: (n: number) => `ನೀರಾವರಿ ಇತಿಹಾಸ (${n})`,
        measuredEventsCount: (n: number) => `${n} ಅಳೆದ ದಾಖಲೆಗಳು`,
        thCrop: 'ಬೆಳೆ',
        thField: 'ಹೊಲ',
        thVolume: 'ಪ್ರಮಾಣ',
        thEvents: 'ಸಂಖ್ಯೆ',
        thDate: 'ದಿನಾಂಕ',
        thMethod: 'ವಿಧಾನ',
        thDelivered: 'ಕೊಟ್ಟ ನೀರು',
        notMeasured: 'ಅಳೆದಿಲ್ಲ',
        noEventsWindow: 'ಈ ಅವಧಿಯಲ್ಲಿ ಯಾವುದೇ ನೀರಾವರಿ ದಾಖಲಾಗಿಲ್ಲ.',
        csvHeaders: ['ಹೊಲ', 'ದಿನಾಂಕ', 'ಅಳೆದ ನೀರು (L)', 'ಅವಧಿ (ನಿಮಿಷ)', 'ವಿಧಾನ'],
        csvUnmeasured: 'ಅಳೆದಿಲ್ಲ'
      };
    }
    return {
      pageTitle: 'How your land responded.',
      subtitle: 'Field moisture comparison and measured watering history across your selected window',
      comparisonBarTitle: 'Field moisture comparison',
      comparisonBarSub: 'Latest measured vs stale vs model estimate per field',
      windowAria: 'Select time window',
      fieldAria: 'Select field filter',
      allFieldsOpt: 'All fields',
      winWeekly: 'Last 7 days',
      winMonthly: 'Last 30 days',
      win90d: 'Last 90 days',
      winAll: 'All recorded history',
      periodLabels: {
        weekly: 'Last 7 days',
        monthly: 'Last 30 days',
        '90d': 'Last 90 days',
        all: 'All recorded history'
      } as Record<WindowKey, string>,
      downloadCsv: 'Download CSV',
      kpiWindowTitle: 'Water delivered',
      kpiMeasuredEvents: (n: number) => `${n} measured ${n === 1 ? 'event' : 'events'}`,
      kpi7dTitle: 'Last 7 days total',
      kpi7dSub: 'Rolling 7-day check',
      kpiUnmeasuredTitle: 'Unmeasured events',
      kpiUnmeasuredSub: 'Logged without flow volume',
      kpiAllTimeTitle: 'All recorded history',
      kpiAllTimeSub: (n: number) => `${n} measured events total`,
      emptyWindowTitle: (p: string) => `No measured watering events in ${p.toLowerCase()}`,
      emptyWindowBody: (litres: number, count: number) => `${Math.round(litres).toLocaleString()} L was logged in earlier months (${count} measured events).`,
      viewAllBtn: 'View all recorded history',
      chartMonthlyBase: 'Water used by month',
      chartDailyBase: 'Water used by day',
      chartTrendSub: 'Only measured irrigation deliveries are included in volume totals',
      waterDeliveredSeries: 'Water delivered',
      zeroDeliveredTitle: (t: string) => t,
      zeroDeliveredBody: '0 L delivered in this selected window. Switch to Last 90 days or All recorded history to see past deliveries.',
      comparisonTitle: 'Water comparison by crop or field',
      tabByCrop: 'By crop',
      tabByField: 'By field',
      chartCropTitle: 'Water used by crop',
      chartFieldTitle: 'Water used by field',
      chartExactSub: 'Exact total for the selected date window',
      noCropTotals: 'No measured crop totals in this window.',
      noFieldTotals: 'No measured field totals in this window.',
      breakdownHeading: (p: string) => `${breakdownTab === 'crop' ? 'By crop' : 'By field'} (${p})`,
      eventsHeading: (n: number) => `Watering history (${n})`,
      measuredEventsCount: (n: number) => `${n} measured events`,
      thCrop: 'Crop',
      thField: 'Field',
      thVolume: 'Volume',
      thEvents: 'Events',
      thDate: 'Date',
      thMethod: 'Method',
      thDelivered: 'Delivered',
      notMeasured: 'Not measured',
      noEventsWindow: 'No watering events recorded in this date window.',
      csvHeaders: ['Field', 'Date', 'Measured Volume (L)', 'Duration (min)', 'Method'],
      csvUnmeasured: 'Unmeasured'
    };
  });

  async function loadReports(target: WindowKey = windowKey, fieldFilter: string = selectedFieldId) {
    windowKey = target;
    selectedFieldId = fieldFilter;
    loading = true;
    error = '';
    try {
      const days = PERIOD_TO_DAYS[target];
      const fieldQs = fieldFilter !== 'all' ? `&field_id=${encodeURIComponent(fieldFilter)}` : '';
      const [uRes, tRes] = await Promise.all([
        api.get<WaterUsage>(`/api/v1/analytics/water-usage?period=${target}${fieldQs}`),
        api.get<WaterUsageTrends>(`/api/v1/analytics/water-usage/trends?days=${days}${fieldQs}`)
      ]);
      usage = uRes;
      trends = tRes;
      cachedAt = getCachedMeta(uRes)?.cachedAt || null;
    } catch (err: any) {
      error = err instanceof ApiError ? err.message : copy.errorNetworkRetry;
    } finally {
      loading = false;
    }
  }

  onMount(async () => {
    void api
      .get<FarmDecisionOverview>('/api/v1/decision/farm')
      .then((res) => (fields = res?.decisions || []))
      .catch(() => null);
    await loadReports('monthly', 'all');
  });

  let activeSeriesPoints = $derived.by(() => {
    const daily = usage?.daily_series || trends?.daily || [];
    const monthly = usage?.monthly_series || trends?.monthly || [];
    if ((windowKey === 'all' || windowKey === '90d') && daily.length > 24 && monthly.length > 0) {
      return monthly;
    }
    return daily;
  });

  let periodLabelText = $derived(labels.periodLabels[windowKey] || usage?.period_label || windowKey);

  let seriesTitle = $derived.by(() => {
    const usingMonthly =
      (windowKey === 'all' || windowKey === '90d') &&
      (usage?.daily_series?.length || 0) > 24 &&
      (usage?.monthly_series?.length || 0) > 0;
    const base = usingMonthly ? labels.chartMonthlyBase : labels.chartDailyBase;
    return `${base} (${periodLabelText})`;
  });

  let trendChartSpec = $derived.by((): ChartSpec => {
    const pts = activeSeriesPoints;
    return {
      id: 'water-usage-trend',
      title: seriesTitle,
      subtitle: labels.chartTrendSub,
      kind: 'bar',
      x_axis_labels: pts.map((p) => p.bucket || ''),
      y_axis_unit: ' L',
      series: [
        {
          name: labels.waterDeliveredSeries,
          type: 'bar',
          unit: ' L',
          values: pts.map((p) => Number(p.litres ?? 0))
        }
      ]
    };
  });

  let comparisonSpec = $derived.by((): ChartSpec | null => {
    if (breakdownTab === 'crop') {
      const rows = usage?.by_crop || [];
      if (rows.length === 0) return null;
      return {
        id: 'water-by-crop',
        title: `${labels.chartCropTitle} (${periodLabelText})`,
        subtitle: labels.chartExactSub,
        kind: 'bar',
        x_axis_labels: rows.map((r) => r.crop_type),
        y_axis_unit: ' L',
        series: [
          {
            name: labels.waterDeliveredSeries,
            type: 'bar',
            unit: ' L',
            values: rows.map((r) => Number(r.total_litres || 0))
          }
        ]
      };
    }
    const rows = usage?.by_field || [];
    if (rows.length === 0) return null;
    const shortName = (n: string) => (n.length > 18 ? n.replace(/\s*\([^)]*\)\s*$/, '').trim() : n);
    return {
      id: 'water-by-field',
      title: `${labels.chartFieldTitle} (${periodLabelText})`,
      subtitle: labels.chartExactSub,
      kind: 'bar',
      x_axis_labels: rows.map((r) => shortName(r.field_name)),
      y_axis_unit: ' L',
      series: [
        {
          name: labels.waterDeliveredSeries,
          type: 'bar',
          unit: ' L',
          values: rows.map((r) => Number(r.total_litres || 0))
        }
      ]
    };
  });

  let eventList = $derived(usage?.events || []);

  function exportCsv() {
    const header = labels.csvHeaders.join(',');
    const rows = eventList.map((ev) =>
      [
        `"${(ev.field_name || '').replace(/"/g, '""')}"`,
        `"${ev.start_time || ''}"`,
        ev.water_volume_litres ?? labels.csvUnmeasured,
        ev.duration_minutes ?? '',
        `"${ev.application_method || 'manual'}"`
      ].join(',')
    );
    const blob = new Blob([[header, ...rows].join('\n')], { type: 'text/csv;charset=utf-8;' });
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = `verdant-water-report-${windowKey}-${new Date().toISOString().slice(0, 10)}.csv`;
    a.click();
    URL.revokeObjectURL(url);
  }
</script>

<svelte:head>
  <title>{copy.navReports} - Verdant</title>
</svelte:head>

<div class="space-y-6 v-settle" data-loaded={String(!loading)}>
  <div class="flex flex-col sm:flex-row sm:items-end justify-between gap-4 pb-4 border-b border-[var(--border-hairline)]">
    <div>
      <h1 class="font-editorial text-[28px] sm:text-[32px] font-medium tracking-[-0.02em] text-[var(--text-primary)] leading-tight">
        {labels.pageTitle}
      </h1>
      <p class="text-[14px] text-[var(--text-secondary)] mt-1">
        {labels.subtitle}
        {#if cachedAt}
          · {copy.cachedDataWarning} ({formatTimeAgoIso(cachedAt, $currentLanguage)})
        {/if}
      </p>
    </div>

    <div class="flex flex-wrap items-center gap-2">
      <select
        value={windowKey}
        onchange={(e) => loadReports((e.target as HTMLSelectElement).value as WindowKey, selectedFieldId)}
        class="v-input w-auto min-h-[44px] text-[13.5px]"
        aria-label={labels.windowAria}
      >
        <option value="weekly">{labels.winWeekly}</option>
        <option value="monthly">{labels.winMonthly}</option>
        <option value="90d">{labels.win90d}</option>
        <option value="all">{labels.winAll}</option>
      </select>

      {#if fields.length > 0}
        <select
          value={selectedFieldId}
          onchange={(e) => loadReports(windowKey, (e.target as HTMLSelectElement).value)}
          class="v-input w-auto min-h-[44px] text-[13.5px]"
          aria-label={labels.fieldAria}
        >
          <option value="all">{labels.allFieldsOpt}</option>
          {#each fields as f}
            <option value={String(f.field_id)}>{f.field_name}</option>
          {/each}
        </select>
      {/if}

      <button type="button" onclick={exportCsv} disabled={eventList.length === 0} class="v-btn-secondary v-press min-h-[44px] px-4 text-[13.5px] disabled:opacity-50">
        <Icon name="download" size={15} />
        <span>{labels.downloadCsv}</span>
      </button>
    </div>
  </div>

  {#if error}
    <div role="alert" class="rounded-lg border border-[color-mix(in_srgb,var(--status-danger-text)_30%,transparent)] bg-[var(--status-danger-bg)] p-4 text-[14px] text-[var(--status-danger-text)] flex flex-wrap items-center justify-between gap-2">
      <span>{error}</span>
      <button type="button" onclick={() => loadReports(windowKey, selectedFieldId)} class="v-btn-secondary min-h-[40px] px-3.5 text-[13px]">
        {copy.retryLabel}
      </button>
    </div>
  {/if}

  <!-- Mockup 09 Field Moisture Comparison Card (Real /decision/farm provenance) -->
  {#if fields.length > 0}
    <section class="v-card p-5 space-y-4">
      <div class="flex flex-wrap items-baseline justify-between gap-2">
        <div>
          <h2 class="text-[16px] font-semibold text-[var(--text-primary)]">{labels.comparisonBarTitle}</h2>
          <p class="text-[13px] text-[var(--text-secondary)] mt-0.5">{labels.comparisonBarSub}</p>
        </div>
        <span class="font-mono text-[12px] text-[var(--text-muted)] uppercase">
          {periodLabelText}
        </span>
      </div>

      <div class="space-y-3.5">
        {#each fields as f (f.field_id)}
          {@const prov = resolveMoistureProvenance(f, $currentLanguage)}
          {@const val = f.current_moisture != null ? Math.max(4, Math.min(100, Math.round(f.current_moisture))) : 0}
          <a href={`/fields/${f.field_id}`} class="block group">
            <div class="flex flex-col sm:flex-row sm:items-baseline justify-between gap-0.5 sm:gap-2 text-[14px]">
              <span class="font-medium text-[var(--text-primary)] group-hover:text-[var(--accent)] transition-colors leading-snug">
                {f.field_name} <span class="text-[var(--text-muted)] font-normal">({f.crop_type})</span>
              </span>
              <span class="font-mono text-[13px] sm:text-[13.5px] font-semibold tabular-nums shrink-0 {prov.toneClass}">
                {prov.displayValue}
                {#if prov.ageLabel}
                  <span class="font-sans text-[12px] font-normal text-[var(--text-muted)]">· {prov.ageLabel}</span>
                {/if}
              </span>
            </div>
            <div class="mt-1.5 h-2.5 w-full rounded-full bg-[var(--bg-raised)] border border-[var(--border-hairline)] overflow-hidden">
              {#if f.current_moisture != null}
                <div
                  class="h-full rounded-full transition-all duration-300 {prov.kind === 'measured'
                    ? 'bg-[var(--accent)]'
                    : prov.kind === 'estimated'
                      ? 'bg-[var(--info-text)] opacity-80'
                      : 'bg-[var(--status-warn-text)] opacity-80'}"
                  style={`width: ${val}%;`}
                ></div>
              {/if}
            </div>
          </a>
        {/each}
      </div>
    </section>
  {/if}

  {#if loading}
    <div class="grid grid-cols-2 lg:grid-cols-4 gap-4">
      {#each [1, 2, 3, 4] as _}
        <div class="v-card h-24 bg-[var(--bg-raised)]"></div>
      {/each}
    </div>
  {:else if usage}
    <!-- Unified Window KPI Cards (synchronized with selected window and field) -->
    <div class="grid grid-cols-2 lg:grid-cols-4 gap-3 sm:gap-3.5">
      <div class="v-card p-3.5 sm:p-4 flex flex-col justify-between min-w-0">
        <div class="text-[12px] sm:text-[12.5px] text-[var(--text-secondary)] leading-snug">{labels.kpiWindowTitle} ({periodLabelText})</div>
        <div class="text-[20px] sm:text-[24px] font-semibold font-mono tabular-nums whitespace-nowrap text-[var(--text-primary)] mt-1">
          {Math.round(usage.total_litres || 0).toLocaleString()} L
        </div>
        <div class="text-[11.5px] sm:text-[12px] text-[var(--text-muted)] mt-1 font-mono tabular-nums">
          {labels.kpiMeasuredEvents(usage.measured_event_count)}
        </div>
      </div>

      <div class="v-card p-3.5 sm:p-4 flex flex-col justify-between min-w-0">
        <div class="text-[12px] sm:text-[12.5px] text-[var(--text-secondary)] leading-snug">{labels.kpi7dTitle}</div>
        <div class="text-[20px] sm:text-[24px] font-semibold font-mono tabular-nums whitespace-nowrap text-[var(--text-primary)] mt-1">
          {Math.round(usage.recent_7d_litres || 0).toLocaleString()} L
        </div>
        <div class="text-[11.5px] sm:text-[12px] text-[var(--text-muted)] mt-1">
          {labels.kpi7dSub}
        </div>
      </div>

      <div class="v-card p-3.5 sm:p-4 flex flex-col justify-between min-w-0">
        <div class="text-[12px] sm:text-[12.5px] text-[var(--text-secondary)] leading-snug">{labels.kpiUnmeasuredTitle} ({periodLabelText})</div>
        <div class="text-[20px] sm:text-[24px] font-semibold font-mono tabular-nums whitespace-nowrap text-[var(--text-primary)] mt-1">
          {usage.unmeasured_event_count}
        </div>
        <div class="text-[11.5px] sm:text-[12px] text-[var(--text-muted)] mt-1">
          {labels.kpiUnmeasuredSub}
        </div>
      </div>

      <div class="v-card p-3.5 sm:p-4 flex flex-col justify-between min-w-0">
        <div class="text-[12px] sm:text-[12.5px] text-[var(--text-secondary)] leading-snug">{labels.kpiAllTimeTitle}</div>
        <div class="text-[20px] sm:text-[24px] font-semibold font-mono tabular-nums whitespace-nowrap text-[var(--text-primary)] mt-1">
          {formatLitresCompact(usage.all_time_total_litres ?? usage.total_litres)}
        </div>
        <div class="text-[11.5px] sm:text-[12px] text-[var(--text-muted)] mt-1 font-mono tabular-nums">
          {labels.kpiAllTimeSub(usage.all_time_measured_events ?? usage.measured_event_count)}
        </div>
      </div>
    </div>

    <!-- Clear explanation when recent window is 0 L while older history exists -->
    {#if (usage.total_litres || 0) === 0 && (usage.all_time_total_litres || 0) > 0 && windowKey !== 'all'}
      <div class="v-card p-4 sm:p-5 bg-[var(--bg-raised)] flex flex-col sm:flex-row sm:items-center justify-between gap-3">
        <div class="space-y-1">
          <p class="text-[14.5px] font-semibold text-[var(--text-primary)]">
            {labels.emptyWindowTitle(periodLabelText)}
          </p>
          <p class="text-[13px] text-[var(--text-secondary)]">
            {labels.emptyWindowBody(usage.all_time_total_litres || 0, usage.all_time_measured_events || 0)}
          </p>
        </div>
        <button
          type="button"
          onclick={() => loadReports('all', selectedFieldId)}
          class="v-btn-primary min-h-[44px] px-4 text-[13.5px] shrink-0"
        >
          {labels.viewAllBtn}
        </button>
      </div>
    {/if}

    <!-- Dominant Report Chart: Measured water consumption over time -->
    {#if activeSeriesPoints.length > 0}
      <Chart spec={trendChartSpec} height={260} />
    {:else}
      <div class="v-card p-6 py-10 text-center space-y-2">
        <h2 class="text-[15px] font-semibold text-[var(--text-primary)]">{labels.zeroDeliveredTitle(seriesTitle)}</h2>
        <p class="text-[13px] text-[var(--text-secondary)] max-w-lg mx-auto">
          {labels.zeroDeliveredBody}
        </p>
      </div>
    {/if}

    <!-- Crop / Field Comparison + Events Breakdown -->
    <div class="grid grid-cols-1 lg:grid-cols-12 gap-5">
      <div class="lg:col-span-5 v-card overflow-hidden">
        <div class="px-5 py-3.5 border-b border-[var(--border-hairline)] flex flex-wrap items-center justify-between gap-2">
          <h2 class="text-[15px] font-semibold text-[var(--text-primary)]">{labels.breakdownHeading(periodLabelText)}</h2>
          <div class="inline-flex rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-page)] p-0.5">
            <button
              type="button"
              onclick={() => (breakdownTab = 'crop')}
              class="min-h-[32px] px-2.5 rounded-md text-[12px] font-medium cursor-pointer {breakdownTab === 'crop'
                ? 'bg-[var(--accent)] text-[var(--accent-fg)]'
                : 'text-[var(--text-secondary)] hover:text-[var(--text-primary)]'}"
            >
              {labels.tabByCrop}
            </button>
            <button
              type="button"
              onclick={() => (breakdownTab = 'field')}
              class="min-h-[32px] px-2.5 rounded-md text-[12px] font-medium cursor-pointer {breakdownTab === 'field'
                ? 'bg-[var(--accent)] text-[var(--accent-fg)]'
                : 'text-[var(--text-secondary)] hover:text-[var(--text-primary)]'}"
            >
              {labels.tabByField}
            </button>
          </div>
        </div>

        {#if comparisonSpec}
          <div class="px-4 pt-3">
            <Chart spec={comparisonSpec} height={190} embedded={true} />
          </div>
        {/if}

        {#if breakdownTab === 'crop'}
          {#if usage.by_crop && usage.by_crop.length > 0}
            <div class="md:hidden divide-y divide-[var(--border-hairline)] border-t border-[var(--border-hairline)]">
              {#each usage.by_crop as c}
                <div class="p-4 flex items-center justify-between gap-3">
                  <div>
                    <p class="text-[14px] font-semibold text-[var(--text-primary)]">{c.crop_type}</p>
                    <p class="text-[12.5px] text-[var(--text-muted)]">{labels.measuredEventsCount(c.events ?? 0)}</p>
                  </div>
                  <span class="font-mono text-[15px] font-semibold tabular-nums text-[var(--text-primary)]">
                    {Math.round(c.total_litres || 0).toLocaleString()} L
                  </span>
                </div>
              {/each}
            </div>

            <div class="hidden md:block overflow-x-auto border-t border-[var(--border-hairline)]">
              <table class="w-full text-left text-[13px]">
                <thead>
                  <tr class="border-b border-[var(--border-hairline)] bg-[var(--bg-raised)] text-[12px] text-[var(--text-secondary)]">
                    <th class="py-2.5 px-4">{labels.thCrop}</th>
                    <th class="py-2.5 px-4 text-right">{labels.thVolume}</th>
                    <th class="py-2.5 px-4 text-right">{labels.thEvents}</th>
                  </tr>
                </thead>
                <tbody class="divide-y divide-[var(--border-hairline)]">
                  {#each usage.by_crop as c}
                    <tr>
                      <td class="py-2.5 px-4 font-medium text-[var(--text-primary)]">{c.crop_type}</td>
                      <td class="py-2.5 px-4 text-right font-mono tabular-nums text-[var(--text-primary)]">
                        {Math.round(c.total_litres || 0).toLocaleString()} L
                      </td>
                      <td class="py-2.5 px-4 text-right font-mono tabular-nums text-[var(--text-secondary)]">
                        {c.events ?? 0}
                      </td>
                    </tr>
                  {/each}
                </tbody>
              </table>
            </div>
          {:else}
            <p class="p-5 text-[13.5px] text-[var(--text-muted)]">{labels.noCropTotals}</p>
          {/if}
        {:else}
          {#if usage.by_field && usage.by_field.length > 0}
            <div class="md:hidden divide-y divide-[var(--border-hairline)] border-t border-[var(--border-hairline)]">
              {#each usage.by_field as f}
                <div class="p-4 flex items-center justify-between gap-3">
                  <div>
                    <p class="text-[14px] font-semibold text-[var(--text-primary)]">{f.field_name}</p>
                    <p class="text-[12.5px] text-[var(--text-muted)]">{f.crop_type || '—'} · {labels.measuredEventsCount(f.events ?? 0)}</p>
                  </div>
                  <span class="font-mono text-[15px] font-semibold tabular-nums text-[var(--text-primary)]">
                    {Math.round(f.total_litres || 0).toLocaleString()} L
                  </span>
                </div>
              {/each}
            </div>

            <div class="hidden md:block overflow-x-auto border-t border-[var(--border-hairline)]">
              <table class="w-full text-left text-[13px]">
                <thead>
                  <tr class="border-b border-[var(--border-hairline)] bg-[var(--bg-raised)] text-[12px] text-[var(--text-secondary)]">
                    <th class="py-2.5 px-4">{labels.thField}</th>
                    <th class="py-2.5 px-4 text-right">{labels.thVolume}</th>
                    <th class="py-2.5 px-4 text-right">{labels.thEvents}</th>
                  </tr>
                </thead>
                <tbody class="divide-y divide-[var(--border-hairline)]">
                  {#each usage.by_field as f}
                    <tr>
                      <td class="py-2.5 px-4 font-medium text-[var(--text-primary)]">{f.field_name}</td>
                      <td class="py-2.5 px-4 text-right font-mono tabular-nums text-[var(--text-primary)]">
                        {Math.round(f.total_litres || 0).toLocaleString()} L
                      </td>
                      <td class="py-2.5 px-4 text-right font-mono tabular-nums text-[var(--text-secondary)]">
                        {f.events ?? 0}
                      </td>
                    </tr>
                  {/each}
                </tbody>
              </table>
            </div>
          {:else}
            <p class="p-5 text-[13.5px] text-[var(--text-muted)]">{labels.noFieldTotals}</p>
          {/if}
        {/if}
      </div>

      <div class="lg:col-span-7 v-card overflow-hidden">
        <div class="px-5 py-3.5 border-b border-[var(--border-hairline)] flex items-center justify-between gap-2">
          <h2 class="text-[15px] font-semibold text-[var(--text-primary)]">
            {labels.eventsHeading(eventList.length)}
          </h2>
        </div>

        {#if eventList.length > 0}
          <!-- Mobile cards -->
          <div class="md:hidden divide-y divide-[var(--border-hairline)]">
            {#each eventList.slice(0, 30) as ev}
              <div class="p-4 flex items-start justify-between gap-3">
                <div class="min-w-0">
                  <a href={`/fields/${ev.field_id}`} class="text-[14px] font-semibold text-[var(--text-primary)] hover:text-[var(--accent)] truncate block">
                    {ev.field_name || `Field ${ev.field_id}`}
                  </a>
                  <p class="text-[12.5px] text-[var(--text-secondary)] mt-0.5">
                    {ev.start_time ? new Date(ev.start_time).toLocaleDateString([], { month: 'short', day: 'numeric', year: 'numeric' }) : '—'} · {ev.application_method || 'manual'}
                  </p>
                </div>
                <span class="font-mono text-[14px] font-semibold tabular-nums text-[var(--text-primary)] shrink-0">
                  {ev.water_volume_litres != null ? `${Math.round(ev.water_volume_litres).toLocaleString()} L` : labels.notMeasured}
                </span>
              </div>
            {/each}
          </div>

          <!-- Desktop table -->
          <div class="hidden md:block overflow-x-auto max-h-[420px]">
            <table class="w-full text-left text-[13px]">
              <thead class="sticky top-0 bg-[var(--bg-raised)]">
                <tr class="border-b border-[var(--border-hairline)] text-[12px] text-[var(--text-secondary)]">
                  <th class="py-2.5 px-4">{labels.thField}</th>
                  <th class="py-2.5 px-4">{labels.thDate}</th>
                  <th class="py-2.5 px-4">{labels.thMethod}</th>
                  <th class="py-2.5 px-4 text-right">{labels.thDelivered}</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-[var(--border-hairline)]">
                {#each eventList.slice(0, 50) as ev}
                  <tr>
                    <td class="py-2.5 px-4 font-medium">
                      <a href={`/fields/${ev.field_id}`} class="text-[var(--text-primary)] hover:text-[var(--accent)] hover:underline">
                        {ev.field_name || `Field ${ev.field_id}`}
                      </a>
                    </td>
                    <td class="py-2.5 px-4 font-mono tabular-nums text-[12.5px] text-[var(--text-secondary)]">
                      {ev.start_time ? new Date(ev.start_time).toLocaleString([], { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' }) : '—'}
                    </td>
                    <td class="py-2.5 px-4 text-[var(--text-secondary)]">{ev.application_method || 'manual'}</td>
                    <td class="py-2.5 px-4 text-right font-mono tabular-nums text-[var(--text-primary)]">
                      {ev.water_volume_litres != null ? `${Math.round(ev.water_volume_litres).toLocaleString()} L` : labels.notMeasured}
                    </td>
                  </tr>
                {/each}
              </tbody>
            </table>
          </div>
        {:else}
          <p class="p-5 text-[13.5px] text-[var(--text-muted)]">{labels.noEventsWindow}</p>
        {/if}
      </div>
    </div>
  {/if}
</div>
