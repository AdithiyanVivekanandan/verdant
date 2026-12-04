<script lang="ts">
  import { onMount } from 'svelte';
  import Icon from '$lib/components/Icon.svelte';
  import FarmBrief from '$lib/components/FarmBrief.svelte';
  import Chart from '$lib/components/Chart.svelte';
  import MoistureEChart, { type MoisturePoint } from '$lib/components/MoistureEChart.svelte';
  import IrrigationScheduleList from '$lib/components/IrrigationScheduleList.svelte';
  import { api, ApiError } from '$lib/api';
  import { currentLanguage } from '$lib/i18n';
  import { pt, formatLitresCompact, resolveStatusCode } from '$lib/plainLanguage';
  import { getCropEmblem, resolveMoistureProvenance } from '$lib/cropIdentity';
  import type {
    FarmDecisionOverview,
    FieldDecision,
    TodaySchedule,
    FieldSummary,
    ChartSpec,
    WeatherForecast,
    WeatherForecastDay
  } from '$lib/types';

  let loading = $state(true);
  let error = $state('');
  let overview: FarmDecisionOverview | null = $state(null);
  let selectedFieldId: number | null = $state(null);
  let todaySchedule: TodaySchedule | null = $state(null);
  let fieldSummaries: FieldSummary[] = $state([]);
  let homeForecast: WeatherForecast | null = $state(null);
  let refreshingSchedule = $state(false);
  let showDetails = $state(false);

  let copy = $derived(pt($currentLanguage));

  let homeLabels = $derived.by(() => {
    if ($currentLanguage === 'hi') {
      return {
        rainAheadTitle: 'आने वाली बारिश',
        readSkyLink: 'मौसम देखें →',
        noCoordRain: 'बारिश का सटीक अनुमान देखने के लिए अपने खेत की लोकेशन जोड़ें।',
        addCoordCta: 'खेत स्थान जोड़ें →',
        rainSummaryDry: 'अगले 48 घंटे मौसम सूखा है — मिट्टी की जाँच के आधार पर सिंचाई तय करें।',
        rainSummarySoon: (mm: number) => `जल्द अच्छी बारिश (${mm.toFixed(1)} mm) की संभावना है — पानी देने से पहले इसे ध्यान में रखें।`,
        otherFieldsTitle: 'अन्य खेत',
        allFieldsLink: (n: number) => `सभी ${n} खेत →`,
        overviewHeading: 'सभी खेतों में मिट्टी की नमी',
        overviewSub: 'केवल मापे गए खेत दिखाए जा रहे हैं',
        measuredSeries: 'मापी गई नमी',
        minSeries: 'न्यूनतम सीमा',
        maxSeries: 'अधिकतम सीमा',
        unmeasuredPrefix: 'अमापित खेत (अभी कोई रीडिंग नहीं):',
        staleNote: 'नोट: कुछ खेतों की अंतिम रीडिंग पुरानी है — नई जांच के बाद सलाह बदलेगी।',
        noFieldsTitle: 'अभी कोई खेत नहीं जुड़ा है',
        noFieldsBody: 'मिट्टी की नमी और मौसम सलाह के लिए अपना पहला खेत जोड़ें।',
        addFirstField: 'पहला खेत जोड़ें',
        last7dLogged: 'पिछले 7 दिन का पानी',
        scheduleEntries: 'आज की सिंचाई सूची',
        fieldChart: 'खेत का चार्ट:',
        soilMoistureTitle: 'मिट्टी की नमी',
        todaysSchedule: 'आज का सिंचाई समय',
        updating: 'अपडेट हो रहा है...',
        updateSchedule: 'सूची अपडेट करें'
      };
    }
    if ($currentLanguage === 'kn') {
      return {
        rainAheadTitle: 'ಮುಂದಿನ ಮಳೆ',
        readSkyLink: 'ಹವಾಮಾನ ನೋಡಿ →',
        noCoordRain: 'ನಿಖರ ಮಳೆ ಮುನ್ಸೂಚನೆ ಪಡೆಯಲು ಹೊಲದ ಸ್ಥಳವನ್ನು ಸೇರಿಸಿ.',
        addCoordCta: 'ಹೊಲದ ಸ್ಥಳ ಸೇರಿಸಿ →',
        rainSummaryDry: 'ಮುಂದಿನ 48 ಗಂಟೆ ಒಣ ಹವೆ — ಮಣ್ಣಿನ ಅಳತೆಯಂತೆ ನೀರು ನಿರ್ಧರಿಸಿ.',
        rainSummarySoon: (mm: number) => `ಶೀಘ್ರದಲ್ಲೇ ಮಳೆ (${mm.toFixed(1)} mm) ನಿರೀಕ್ಷಿತ — ನೀರು ಕೊಡುವ ಮೊದಲು ಗಮನಿಸಿ.`,
        otherFieldsTitle: 'ಇತರ ಹೊಲಗಳು',
        allFieldsLink: (n: number) => `ಎಲ್ಲಾ ${n} ಹೊಲಗಳು →`,
        overviewHeading: 'ಹೊಲಗಳಲ್ಲಿ ಮಣ್ಣಿನ ತೇವಾಂಶ ಸ್ಥಿತಿ',
        overviewSub: 'ಅಳತೆ ಲಭ್ಯವಿರುವ ಹೊಲಗಳು ಮಾತ್ರ',
        measuredSeries: 'ಅಳೆದ ತೇವಾಂಶ',
        minSeries: 'ಕನಿಷ್ಠ ಸೂಕ್ತ ಮಿತಿ',
        maxSeries: 'ಗರಿಷ್ಠ ಸೂಕ್ತ ಮಿತಿ',
        unmeasuredPrefix: 'ಅಳತೆ ಇಲ್ಲದ ಹೊಲಗಳು:',
        staleNote: 'ಗಮನಿಸಿ: ಕೆಲವು ಹೊಲಗಳ ಕೊನೆಯ ಅಳತೆ ಹಳೆಯದು.',
        noFieldsTitle: 'ಇನ್ನೂ ಯಾವುದೇ ಹೊಲ ಸೇರಿಸಿಲ್ಲ',
        noFieldsBody: 'ಮಣ್ಣಿನ ತೇವಾಂಶ ಮತ್ತು ಹವಾಮಾನ ಮಾರ್ಗದರ್ಶನ ಪಡೆಯಲು ನಿಮ್ಮ ಮೊದಲ ಹೊಲವನ್ನು ಸೇರಿಸಿ.',
        addFirstField: 'ಮೊದಲ ಹೊಲ ಸೇರಿಸಿ',
        last7dLogged: 'ಕಳೆದ 7 ದಿನದ ನೀರು',
        scheduleEntries: 'ಇಂದಿನ ನೀರಾವರಿ ಪಟ್ಟಿ',
        fieldChart: 'ಹೊಲದ ನಕ್ಷೆ:',
        soilMoistureTitle: 'ಮಣ್ಣಿನ ತೇವಾಂಶ',
        todaysSchedule: 'ಇಂದಿನ ನೀರಾವರಿ ವೇಳಾಪಟ್ಟಿ',
        updating: 'ನವೀಕರಿಸಲಾಗುತ್ತಿದೆ...',
        updateSchedule: 'ವೇಳಾಪಟ್ಟಿ ನವೀಕರಿಸಿ'
      };
    }
    return {
      rainAheadTitle: 'Rain ahead',
      readSkyLink: 'Read the sky →',
      noCoordRain: 'Add GPS coordinates to any field to show local 7-day rainfall forecasts here.',
      addCoordCta: 'Add field location →',
      rainSummaryDry: 'Dry conditions over the next 48 hours. Base watering on current soil readings.',
      rainSummarySoon: (mm: number) => `Up to ${mm.toFixed(1)} mm rainfall ahead in the forecast window — check timing before watering.`,
      otherFieldsTitle: 'Other fields',
      allFieldsLink: (n: number) => `All ${n} fields →`,
      overviewHeading: 'Soil moisture across measured fields',
      overviewSub: 'Latest recorded reading compared against each field’s suitable range',
      measuredSeries: 'Latest reading',
      minSeries: 'Suitable minimum',
      maxSeries: 'Suitable maximum',
      unmeasuredPrefix: 'Not plotted (no soil reading yet):',
      staleNote: 'Note: Some plotted bars reflect older readings — check sensor age before watering.',
      noFieldsTitle: 'No fields added yet',
      noFieldsBody: 'Add your first field with its crop and location to start tracking soil moisture.',
      addFirstField: 'Add your first field',
      last7dLogged: 'Last 7 days logged',
      scheduleEntries: 'Schedule entries',
      fieldChart: 'Field chart:',
      soilMoistureTitle: 'Soil moisture',
      todaysSchedule: "Today's watering schedule",
      updating: 'Updating...',
      updateSchedule: 'Update schedule'
    };
  });

  async function loadDashboard(silent = false) {
    if (!silent) {
      loading = true;
      error = '';
    }
    try {
      const farmRes = await api.get<FarmDecisionOverview>('/api/v1/decision/farm');
      overview = farmRes;

      const list = farmRes?.decisions || [];
      if (list.length > 0 && !list.some((d) => d.field_id === selectedFieldId)) {
        const preferred = list.find((d) => d.recent_readings && d.recent_readings.length > 0) || list[0];
        selectedFieldId = preferred.field_id;
      }
      loading = false;

      const weatherField = list.find((d) => d.has_coordinates);
      void Promise.all([
        api.get<TodaySchedule>('/api/v1/irrigation/schedule/today').then((s) => (todaySchedule = s)).catch(() => null),
        api.get<FieldSummary[]>('/api/v1/dashboard/fields').then((f) => (fieldSummaries = Array.isArray(f) ? f : [])).catch(() => []),
        weatherField
          ? api.get<WeatherForecast>(`/api/v1/weather/forecast/${weatherField.field_id}`).then((wf) => (homeForecast = wf)).catch(() => null)
          : Promise.resolve(null)
      ]);
    } catch (err: any) {
      if (!silent) {
        error = err instanceof ApiError ? err.message : copy.errorNetworkRetry;
      }
      loading = false;
    }
  }

  async function refreshSchedules() {
    refreshingSchedule = true;
    try {
      todaySchedule = await api.get<TodaySchedule>('/api/v1/irrigation/schedule/today?refresh=true');
    } catch (err: any) {
      error = err instanceof ApiError ? err.message : copy.errorNetworkRetry;
    } finally {
      refreshingSchedule = false;
    }
  }

  onMount(() => {
    void loadDashboard();
    const timer = setInterval(() => {
      if (typeof document === 'undefined' || !document.hidden) {
        void loadDashboard(true);
      }
    }, 30000);
    return () => clearInterval(timer);
  });

  let decisions = $derived(overview?.decisions || []);
  const PRIORITY_RANK: Record<string, number> = {
    irrigation_recommended: 0,
    check_before_watering: 1,
    possible_excess_moisture: 2,
    sensor_needs_attention: 3,
    measurement_needed: 4,
    no_watering_needed: 5
  };
  let priorityDecision: FieldDecision | null = $derived.by(() => {
    if (decisions.length === 0) return null;
    return [...decisions].sort((a, b) => {
      const ra = PRIORITY_RANK[resolveStatusCode(a)] ?? 9;
      const rb = PRIORITY_RANK[resolveStatusCode(b)] ?? 9;
      if (ra !== rb) return ra - rb;
      const defA = (a.threshold_low ?? 35) - (a.current_moisture ?? 50);
      const defB = (b.threshold_low ?? 35) - (b.current_moisture ?? 50);
      return defB - defA;
    })[0];
  });
  let otherDecisions: FieldDecision[] = $derived(
    priorityDecision ? decisions.filter((d) => d.field_id !== priorityDecision!.field_id) : decisions.slice(1)
  );
  let weatherField: FieldDecision | null = $derived(decisions.find((d) => d.has_coordinates) || null);

  let sevenDayRain: WeatherForecastDay[] = $derived.by(() => {
    const days = homeForecast?.forecast || weatherField?.forecast_days || [];
    return days.slice(0, 7);
  });

  let rainScaleMax = $derived(
    sevenDayRain.length > 0 ? Math.max(2, ...sevenDayRain.map((d) => d.expected_rainfall_mm ?? 0)) : 8
  );

  let totalForecastRain = $derived(
    sevenDayRain.reduce((sum, d) => sum + (d.expected_rainfall_mm ?? 0), 0)
  );

  let fieldStatusBreakdown = $derived.by(() => {
    let healthy = 0;
    let monitor = 0;
    let attention = 0;
    for (const d of decisions) {
      const code = resolveStatusCode(d);
      if (code === 'no_watering_needed') healthy++;
      else if (code === 'irrigation_recommended' || code === 'sensor_needs_attention') attention++;
      else monitor++;
    }
    const total = Math.max(1, healthy + monitor + attention);
    const circumference = 2 * Math.PI * 38;
    const hLen = (healthy / total) * circumference;
    const mLen = (monitor / total) * circumference;
    const aLen = (attention / total) * circumference;
    return {
      healthy,
      monitor,
      attention,
      total: decisions.length,
      circumference,
      hLen,
      mLen,
      aLen
    };
  });

  function formatRainBarMm(mm: number): string {
    if (!mm || mm <= 0) return '0';
    if (mm < 1) return `${mm.toFixed(1)}`;
    return `${Math.round(mm)}`;
  }

  let selectedDecision: FieldDecision | null = $derived(
    decisions.find((d) => d.field_id === selectedFieldId) || decisions[0] || null
  );

  let chartPoints = $derived.by((): MoisturePoint[] => {
    const pts = selectedDecision?.recent_readings || [];
    return pts.map((p) => ({
      time: new Date(p.recorded_at).toLocaleDateString([], { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' }),
      moisture: p.moisture_percentage,
      source: p.source
    }));
  });

  let measuredDecisions = $derived(
    decisions.filter((d) => d.current_moisture !== null && d.current_moisture !== undefined)
  );
  let unmeasuredFields = $derived(
    decisions.filter((d) => d.current_moisture === null || d.current_moisture === undefined)
  );
  let hasStaleMeasured = $derived(measuredDecisions.some((d) => d.reliable_for_decision === false));

  let farmMoistureSpec = $derived.by((): ChartSpec | null => {
    if (measuredDecisions.length === 0) return null;
    const shortLabel = (name: string) =>
      name.length > 18 ? name.replace(/\s*\([^)]*\)\s*$/, '').trim() : name;
    return {
      id: 'home-farm-soil-overview',
      title: homeLabels.overviewHeading,
      kind: 'bar',
      x_axis_labels: measuredDecisions.map((d) => shortLabel(d.field_name)),
      y_axis_unit: '%',
      series: [
        {
          name: homeLabels.measuredSeries,
          type: 'bar',
          unit: '%',
          values: measuredDecisions.map((d) =>
            d.current_moisture !== null && d.current_moisture !== undefined
              ? Number(d.current_moisture.toFixed(1))
              : null
          )
        },
        {
          name: homeLabels.minSeries,
          type: 'line',
          unit: '%',
          dashed: true,
          values: measuredDecisions.map((d) => d.threshold_low ?? null)
        },
        {
          name: homeLabels.maxSeries,
          type: 'line',
          unit: '%',
          dashed: true,
          values: measuredDecisions.map((d) => d.threshold_high ?? null)
        }
      ]
    };
  });

  function formatShortDay(dateStr: string): string {
    const parsed = new Date(dateStr);
    if (Number.isNaN(parsed.getTime())) return dateStr.slice(5, 10);
    return parsed.toLocaleDateString($currentLanguage === 'hi' ? 'hi-IN' : $currentLanguage === 'kn' ? 'kn-IN' : 'en-US', {
      weekday: 'short'
    }).toUpperCase();
  }
</script>

<svelte:head>
  <title>{copy.navHome} - Verdant</title>
</svelte:head>

<div class="space-y-6 v-settle" data-loaded={String(!loading)}>
  <!-- 1. Centerpiece Hero Farm Brief + Priority Field Card -->
  <FarmBrief priorityField={priorityDecision} weatherField={weatherField} />

  {#if error}
    <div role="alert" class="rounded-xl border border-[color-mix(in_srgb,var(--status-danger-text)_30%,transparent)] bg-[var(--status-danger-bg)] px-4 py-3.5 flex flex-wrap items-center justify-between gap-3 text-[14px] text-[var(--status-danger-text)]">
      <div class="flex items-center gap-2">
        <Icon name="alert-triangle" size={17} />
        <span>{error}</span>
      </div>
      <button type="button" onclick={loadDashboard} class="v-btn-secondary min-h-[44px] px-4 text-[13.5px]">
        {copy.retryLabel}
      </button>
    </div>
  {/if}

  {#if loading}
    <div class="space-y-4">
      <div class="v-card h-36 bg-[var(--bg-raised)]"></div>
      <div class="v-card h-44 bg-[var(--bg-raised)]"></div>
    </div>
  {:else if overview}
    {#if decisions.length === 0}
      <div class="v-card p-8 text-center space-y-3">
        <p class="font-editorial text-[22px] text-[var(--text-primary)]">{homeLabels.noFieldsTitle}</p>
        <p class="text-[14.5px] text-[var(--text-secondary)] max-w-md mx-auto">
          {homeLabels.noFieldsBody}
        </p>
        <a href="/fields/new" class="v-btn-primary min-h-[48px] px-5 text-[15px]">{homeLabels.addFirstField}</a>
      </div>
    {:else}
      <!-- 2. 3-Column Bento Grid: Rain ahead (7d) | Irrigation prediction | Field status donut -->
      <div class="grid grid-cols-1 md:grid-cols-2 xl:grid-cols-3 gap-4">
        <!-- Bento 1: Rain Forecast (Next 7 Days) -->
        <section class="v-card p-5 flex flex-col justify-between space-y-4" aria-labelledby="rain-ahead-heading">
          <div class="space-y-1.5">
            <div class="flex items-center justify-between gap-2">
              <div class="flex items-center gap-2 min-w-0">
                <span class="flex h-8 w-8 items-center justify-center rounded-lg bg-[#EAF3FA] dark:bg-[#1A2D3B] text-[#3579A6] dark:text-[#7EB4D9] shrink-0">
                  <Icon name="cloud-rain" size={17} />
                </span>
                <h2 id="rain-ahead-heading" class="text-[16px] font-semibold tracking-[-0.01em] text-[var(--text-primary)] truncate">
                  {homeLabels.rainAheadTitle}
                </h2>
              </div>
              <a href="/weather" class="text-[13px] font-semibold text-[var(--accent)] hover:underline shrink-0">
                {homeLabels.readSkyLink}
              </a>
            </div>

            {#if weatherField && sevenDayRain.length > 0}
              <p class="text-[13.5px] text-[var(--text-secondary)] leading-snug">
                {totalForecastRain >= 5 ? homeLabels.rainSummarySoon(totalForecastRain) : totalForecastRain >= 0.3 ? `${totalForecastRain.toFixed(1)} mm total expected across 7 days` : homeLabels.rainSummaryDry}
                <span class="text-[var(--text-muted)]"> · {weatherField.location || weatherField.field_name}</span>
              </p>
            {:else}
              <p class="text-[13.5px] text-[var(--text-secondary)]">{homeLabels.noCoordRain}</p>
            {/if}
          </div>

          {#if weatherField && sevenDayRain.length > 0}
            <div class="grid grid-cols-7 gap-1.5 pt-2 border-t border-[var(--border-hairline)]">
              {#each sevenDayRain as day}
                {@const mm = day.expected_rainfall_mm ?? 0}
                {@const barH = mm > 0 ? Math.max(10, Math.round((mm / rainScaleMax) * 56)) : 4}
                <div class="flex flex-col items-center justify-end gap-1.5 min-w-0">
                  <span class="font-mono text-[10.5px] sm:text-[11px] font-semibold tabular-nums truncate {mm >= 0.8 ? 'text-[#3579A6] dark:text-[#7EB4D9]' : mm > 0 ? 'text-[var(--text-primary)]' : 'text-[var(--text-muted)]'}">
                    {formatRainBarMm(mm)}<span class="hidden sm:inline">{mm > 0 ? ' mm' : ''}</span>
                  </span>
                  <div class="h-[60px] flex items-end justify-center w-full">
                    <div
                      class="w-full max-w-[26px] rounded-t-md transition-[height] duration-300 ease-out {mm > 0 ? 'bg-[#7EB4D9] dark:bg-[#5E97BF]' : 'bg-[var(--border-hairline)]'}"
                      style="height: {barH}px;"
                    ></div>
                  </div>
                  <span class="text-[11px] font-medium text-[var(--text-secondary)] truncate">{formatShortDay(day.date)}</span>
                </div>
              {/each}
            </div>
          {:else}
            <a href="/fields" class="v-btn-secondary min-h-[44px] justify-center text-[13.5px] w-full">
              {homeLabels.addCoordCta}
            </a>
          {/if}
        </section>

        <!-- Bento 2: Irrigation Prediction (FAO-56 + Data Quality Honest Callout) -->
        <section class="v-card p-5 flex flex-col justify-between space-y-4" aria-labelledby="irrigation-pred-heading">
          <div class="flex items-start gap-2.5">
            <span class="flex h-8 w-8 items-center justify-center rounded-lg bg-[var(--accent-soft)] text-[var(--accent)] shrink-0">
              <Icon name="calendar" size={17} />
            </span>
            <div class="min-w-0">
              <h2 id="irrigation-pred-heading" class="text-[16px] font-semibold tracking-[-0.01em] text-[var(--text-primary)]">
                {$currentLanguage === 'hi' ? 'सिंचाई अनुमान' : $currentLanguage === 'kn' ? 'ನೀರಾವರಿ ಮುನ್ಸೂಚನೆ' : 'Irrigation prediction'}
              </h2>
              <p class="text-[12.5px] text-[var(--text-secondary)]">
                {$currentLanguage === 'hi' ? 'मिट्टी की नमी, मौसम और फसल चरण पर आधारित' : $currentLanguage === 'kn' ? 'ತೇವಾಂಶ, ಹವಾಮಾನ ಮತ್ತು ಬೆಳೆ ಹಂತದ ಆಧಾರ' : 'Based on soil moisture, weather and crop stage'}
              </p>
            </div>
          </div>

          {#if priorityDecision}
            {@const needCheck = priorityDecision.reliable_for_decision === false}
            {@const hasWaterVolume = !needCheck && (priorityDecision.fao56_gross_litres ?? 0) > 0}
            <a
              href={needCheck ? `/readings?field=${priorityDecision.field_id}` : '/guidance'}
              class="flex items-center justify-between gap-3 rounded-xl border border-[var(--border-hairline)] bg-[var(--accent-soft)]/65 px-4 py-3.5 hover:border-[var(--accent)] transition-colors group"
            >
              <div class="flex items-center gap-3 min-w-0">
                <span class="flex h-9 w-9 items-center justify-center rounded-full bg-[var(--bg-card)] text-[var(--accent)] border border-[var(--border-hairline)] shrink-0">
                  <Icon name={needCheck ? 'alert-triangle' : 'droplets'} size={17} />
                </span>
                <div class="min-w-0">
                  {#if needCheck}
                    <p class="font-editorial text-[20px] font-semibold text-[var(--text-primary)] leading-tight truncate">
                      {$currentLanguage === 'hi' ? 'पहले मिट्टी जाँचें' : $currentLanguage === 'kn' ? 'ಮೊದಲು ಮಣ್ಣು ಪರೀಕ್ಷಿಸಿ' : 'Check soil first'}
                    </p>
                    <p class="text-[12.5px] text-[var(--status-warn-text)] font-medium truncate">
                      {priorityDecision.data_quality_label || 'Verify stale sensor reading'}
                    </p>
                  {:else if hasWaterVolume}
                    <p class="font-editorial text-[22px] font-semibold text-[var(--text-primary)] leading-tight tabular-nums">
                      ~{formatLitresCompact(priorityDecision.fao56_gross_litres || 0)}
                    </p>
                    <p class="text-[12.5px] text-[var(--accent)] font-medium">
                      {priorityDecision.fao56_net_mm ? `Apply ~${priorityDecision.fao56_net_mm.toFixed(1)} mm today` : 'Recommended today'}
                    </p>
                  {:else}
                    <p class="font-editorial text-[20px] font-semibold text-[var(--text-primary)] leading-tight">
                      {$currentLanguage === 'hi' ? 'आज सिंचाई की जरूरत नहीं' : $currentLanguage === 'kn' ? 'ಇಂದು ನೀರು ಬೇಡ' : 'Hold irrigation'}
                    </p>
                    <p class="text-[12.5px] text-[var(--text-secondary)] truncate">{priorityDecision.decision_label}</p>
                  {/if}
                </div>
              </div>
              <Icon name="chevron-right" size={18} class="text-[var(--text-muted)] group-hover:text-[var(--accent)] shrink-0" />
            </a>

            <div class="space-y-1.5 text-[13px] text-[var(--text-secondary)] pt-1 border-t border-[var(--border-hairline)]">
              <div class="flex items-center justify-between gap-2">
                <span class="inline-flex items-center gap-1.5">
                  <Icon name="clock" size={14} class="text-[var(--text-muted)]" />
                  <span>{$currentLanguage === 'hi' ? 'सही समय:' : $currentLanguage === 'kn' ? 'ಉತ್ತಮ ಸಮಯ:' : 'Best window:'}</span>
                </span>
                <span class="font-semibold text-[var(--text-primary)]">
                  {needCheck ? 'Morning soil check' : '6:00 – 8:00 AM'}
                </span>
              </div>
              <div class="flex items-center justify-between gap-2">
                <span class="inline-flex items-center gap-1.5">
                  <Icon name="activity" size={14} class="text-[var(--text-muted)]" />
                  <span>{priorityDecision.recommended_duration_min ? 'Est. duration:' : '24h model est.:'}</span>
                </span>
                <span class="font-mono font-semibold text-[var(--text-primary)] tabular-nums">
                  {priorityDecision.recommended_duration_min
                    ? `~${Math.round(priorityDecision.recommended_duration_min)} min`
                    : priorityDecision.predicted_moisture_24h != null
                      ? `~${priorityDecision.predicted_moisture_24h.toFixed(1)}%`
                      : '—'}
                </span>
              </div>
              <div class="flex items-center justify-between gap-2 pt-1">
                <span class="text-[12px] text-[var(--text-muted)]">
                  {priorityDecision.awc?.available_water_pct != null ? `AWC: ${priorityDecision.awc.available_water_pct}%` : ''}
                  {priorityDecision.provenance?.label ? ` · ${priorityDecision.provenance.label}` : ''}
                </span>
                <a
                  href={`/fields/${priorityDecision.field_id}#irrigation-intelligence`}
                  class="text-[12.5px] font-semibold text-[var(--accent)] hover:underline shrink-0"
                >
                  Why this? →
                </a>
              </div>
            </div>
          {/if}
        </section>

        <!-- Bento 3: Field Status Donut Chart -->
        <section class="v-card p-5 flex flex-col justify-between space-y-4 md:col-span-2 xl:col-span-1" aria-labelledby="field-status-heading">
          <div class="flex items-center justify-between gap-2">
            <div class="flex items-center gap-2 min-w-0">
              <span class="flex h-8 w-8 items-center justify-center rounded-lg bg-[var(--bg-raised)] text-[var(--accent)] border border-[var(--border-hairline)] shrink-0">
                <Icon name="layers" size={17} />
              </span>
              <h2 id="field-status-heading" class="text-[16px] font-semibold tracking-[-0.01em] text-[var(--text-primary)]">
                {$currentLanguage === 'hi' ? 'खेतों की स्थिति' : $currentLanguage === 'kn' ? 'ಹೊಲಗಳ ಸ್ಥಿತಿ' : 'Field status'}
              </h2>
            </div>
            <a href="/fields" class="text-[13px] font-semibold text-[var(--accent)] hover:underline shrink-0">
              {homeLabels.allFieldsLink(decisions.length)}
            </a>
          </div>

          <div class="flex items-center justify-around gap-4 py-1">
            <!-- Crisp SVG Donut Ring with centered N Fields -->
            <div class="relative h-[116px] w-[116px] shrink-0">
              <svg viewBox="0 0 100 100" class="h-full w-full -rotate-90" role="img" aria-label={`${fieldStatusBreakdown.total} fields status breakdown`}>
                <circle
                  cx="50"
                  cy="50"
                  r="38"
                  fill="none"
                  stroke="var(--border-hairline)"
                  stroke-width="13"
                />
                {#if fieldStatusBreakdown.healthy > 0}
                  <circle
                    cx="50"
                    cy="50"
                    r="38"
                    fill="none"
                    stroke="#43866A"
                    stroke-width="13"
                    stroke-dasharray={`${fieldStatusBreakdown.hLen} ${fieldStatusBreakdown.circumference}`}
                    stroke-dashoffset="0"
                    class="transition-all duration-500"
                  />
                {/if}
                {#if fieldStatusBreakdown.monitor > 0}
                  <circle
                    cx="50"
                    cy="50"
                    r="38"
                    fill="none"
                    stroke="#D8B34C"
                    stroke-width="13"
                    stroke-dasharray={`${fieldStatusBreakdown.mLen} ${fieldStatusBreakdown.circumference}`}
                    stroke-dashoffset={-fieldStatusBreakdown.hLen}
                    class="transition-all duration-500"
                  />
                {/if}
                {#if fieldStatusBreakdown.attention > 0}
                  <circle
                    cx="50"
                    cy="50"
                    r="38"
                    fill="none"
                    stroke="#DF7838"
                    stroke-width="13"
                    stroke-dasharray={`${fieldStatusBreakdown.aLen} ${fieldStatusBreakdown.circumference}`}
                    stroke-dashoffset={-(fieldStatusBreakdown.hLen + fieldStatusBreakdown.mLen)}
                    class="transition-all duration-500"
                  />
                {/if}
              </svg>
              <div class="absolute inset-0 flex flex-col items-center justify-center text-center pointer-events-none">
                <span class="font-editorial text-[24px] font-semibold leading-none text-[var(--text-primary)] tabular-nums">
                  {fieldStatusBreakdown.total}
                </span>
                <span class="text-[11px] font-medium text-[var(--text-secondary)] mt-0.5">
                  {$currentLanguage === 'hi' ? 'खेत' : $currentLanguage === 'kn' ? 'ಹೊಲಗಳು' : 'Fields'}
                </span>
              </div>
            </div>

            <div class="space-y-2.5 flex-1 max-w-[165px] text-[13.5px]">
              <div class="flex items-center justify-between gap-2">
                <span class="inline-flex items-center gap-2 text-[var(--text-primary)]">
                  <span class="h-2.5 w-2.5 rounded-full shrink-0" style="background-color: #43866A;"></span>
                  <span>{$currentLanguage === 'hi' ? 'स्वस्थ' : $currentLanguage === 'kn' ? 'ಉತ್ತಮ' : 'Healthy'}</span>
                </span>
                <span class="font-mono font-semibold tabular-nums text-[var(--text-primary)]">{fieldStatusBreakdown.healthy}</span>
              </div>
              <div class="flex items-center justify-between gap-2">
                <span class="inline-flex items-center gap-2 text-[var(--text-primary)]">
                  <span class="h-2.5 w-2.5 rounded-full shrink-0" style="background-color: #D8B34C;"></span>
                  <span>{$currentLanguage === 'hi' ? 'निगरानी' : $currentLanguage === 'kn' ? 'ಗಮನಿಸಿ' : 'Monitor'}</span>
                </span>
                <span class="font-mono font-semibold tabular-nums text-[var(--text-primary)]">{fieldStatusBreakdown.monitor}</span>
              </div>
              <div class="flex items-center justify-between gap-2">
                <span class="inline-flex items-center gap-2 text-[var(--text-primary)]">
                  <span class="h-2.5 w-2.5 rounded-full shrink-0" style="background-color: #DF7838;"></span>
                  <span>{$currentLanguage === 'hi' ? 'ध्यान दें' : $currentLanguage === 'kn' ? 'ತುರ್ತು' : 'Attention'}</span>
                </span>
                <span class="font-mono font-semibold tabular-nums text-[var(--text-primary)]">{fieldStatusBreakdown.attention}</span>
              </div>
            </div>
          </div>
        </section>
      </div>

      <!-- 3. Scannable Other Fields List (Clear Measured vs Estimated vs Stale distinction) -->
      {#if otherDecisions.length > 0}
        <section class="v-card overflow-hidden" aria-labelledby="other-fields-heading">
          <div class="px-4 sm:px-5 py-3.5 border-b border-[var(--border-hairline)] flex items-center justify-between gap-2">
            <h2 id="other-fields-heading" class="text-[17px] font-semibold text-[var(--text-primary)]">
              {homeLabels.otherFieldsTitle}
            </h2>
            <a href="/fields" class="text-[13.5px] font-medium text-[var(--accent)] hover:underline shrink-0">
              {homeLabels.allFieldsLink(decisions.length)}
            </a>
          </div>

          <div class="divide-y divide-[var(--border-hairline)]">
            {#each otherDecisions as d (d.field_id)}
              {@const prov = resolveMoistureProvenance(d, $currentLanguage)}
              {@const emblem = getCropEmblem(d.crop_type)}
              <a
                href={`/fields/${d.field_id}`}
                class="flex items-center justify-between gap-3 px-4 sm:px-5 py-3.5 min-h-[64px] hover:bg-[var(--bg-raised)]/55 transition-colors v-press"
              >
                <div class="flex items-center gap-3 min-w-0">
                  <div class="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl border text-[12px] font-bold {emblem.bgClass} {emblem.textClass} {emblem.borderClass}">
                    {emblem.shortCode}
                  </div>
                  <div class="min-w-0">
                    <p class="text-[15px] font-semibold text-[var(--text-primary)] truncate">
                      {d.field_name} · <span class="font-normal text-[var(--text-secondary)]">{d.crop_type}</span>
                    </p>
                    <p class="text-[13px] truncate mt-0.5 {prov.toneClass}">
                      {prov.badgeLabel}
                    </p>
                  </div>
                </div>

                <div class="text-right shrink-0 flex items-center gap-2">
                  <span
                    class="font-mono text-[16px] font-semibold tabular-nums {prov.kind === 'estimated'
                      ? 'text-[var(--status-info)]'
                      : prov.kind === 'missing'
                        ? 'text-[var(--text-muted)]'
                        : 'text-[var(--text-primary)]'}"
                  >
                    {prov.displayValue}
                  </span>
                  <Icon name="chevron-right" size={16} class="text-[var(--text-muted)]" />
                </div>
              </a>
            {/each}
          </div>
        </section>
      {/if}

      <!-- 4. Below-the-fold Historical Comparison Charts & Today's Schedule (collapsed by default) -->
      <section class="v-card overflow-hidden">
        <button
          type="button"
          onclick={() => (showDetails = !showDetails)}
          class="w-full min-h-[56px] px-4 sm:px-5 py-3.5 flex flex-col sm:flex-row sm:items-center justify-between gap-2.5 sm:gap-4 text-left bg-[var(--bg-card)] hover:bg-[var(--bg-raised)]/60 transition-colors cursor-pointer"
          aria-expanded={showDetails}
        >
          <div class="min-w-0">
            <h2 class="text-[15.5px] font-semibold text-[var(--text-primary)] leading-snug">{copy.detailedSectionTitle}</h2>
            <p class="text-[13px] text-[var(--text-secondary)] mt-0.5">
              {homeLabels.last7dLogged}: {formatLitresCompact(overview.water_used_this_week_litres)} · {homeLabels.scheduleEntries}: {todaySchedule?.entries?.length || 0}
            </p>
          </div>
          <span class="inline-flex items-center gap-1.5 text-[13.5px] font-semibold text-[var(--accent)] shrink-0 self-start sm:self-auto">
            <span>{showDetails ? copy.detailedSectionToggleHide : copy.detailedSectionToggleShow}</span>
            <Icon name={showDetails ? 'chevron-up' : 'chevron-down'} size={16} />
          </span>
        </button>

        {#if showDetails}
          <div class="p-4 sm:p-5 border-t border-[var(--border-hairline)] space-y-6 bg-[var(--bg-page)]">
            {#if farmMoistureSpec}
              <div class="v-card p-4 sm:p-5 space-y-2.5" aria-labelledby="farm-moisture-chart-heading">
                <div class="flex flex-wrap items-baseline justify-between gap-2">
                  <div>
                    <h3 id="farm-moisture-chart-heading" class="text-[16px] font-semibold text-[var(--text-primary)]">
                      {homeLabels.overviewHeading}
                    </h3>
                    <p class="text-[13px] text-[var(--text-secondary)] mt-0.5">{homeLabels.overviewSub}</p>
                  </div>
                  <span class="font-mono text-[12.5px] tabular-nums text-[var(--text-muted)]">
                    {measuredDecisions.length}/{decisions.length}
                  </span>
                </div>

                <Chart spec={farmMoistureSpec} height={225} embedded={true} />

                {#if unmeasuredFields.length > 0 || hasStaleMeasured}
                  <div class="text-[13px] text-[var(--text-secondary)] space-y-1 pt-2 border-t border-[var(--border-hairline)]">
                    {#if unmeasuredFields.length > 0}
                      <p>
                        {homeLabels.unmeasuredPrefix}
                        <span class="text-[var(--text-primary)] font-medium">
                          {unmeasuredFields.map((f) => f.field_name).join(', ')}
                        </span>
                      </p>
                    {/if}
                    {#if hasStaleMeasured}
                      <p class="text-[var(--status-warn-text)]">{homeLabels.staleNote}</p>
                    {/if}
                  </div>
                {/if}
              </div>
            {/if}

            {#if selectedDecision}
              <div class="space-y-3">
                <div class="flex flex-wrap items-center justify-between gap-2">
                  <label for="dash-field-select" class="text-[14px] font-medium text-[var(--text-secondary)]">
                    {homeLabels.fieldChart}
                  </label>
                  <select
                    id="dash-field-select"
                    value={selectedDecision.field_id}
                    onchange={(e) => (selectedFieldId = Number((e.target as HTMLSelectElement).value))}
                    class="v-input w-full sm:w-auto min-w-[220px] min-h-[44px]"
                  >
                    {#each decisions as d}
                      <option value={d.field_id}>{d.field_name} ({d.crop_type})</option>
                    {/each}
                  </select>
                </div>

                <MoistureEChart
                  title={`${selectedDecision.field_name} · ${homeLabels.soilMoistureTitle}`}
                  subtitle={selectedDecision.plain_summary || selectedDecision.status_label || selectedDecision.decision_label}
                  readings={chartPoints}
                  predicted24h={selectedDecision.predicted_moisture_24h}
                  fc={selectedDecision.field_capacity ?? null}
                  madp={selectedDecision.threshold_low ?? null}
                  thresholdHigh={selectedDecision.threshold_high ?? null}
                  pwp={selectedDecision.wilting_point ?? null}
                  freshnessLabel={selectedDecision.data_quality_label || selectedDecision.data_freshness}
                />
              </div>
            {/if}

            <div class="space-y-3">
              <div class="flex flex-wrap items-center justify-between gap-2">
                <h3 class="text-[16px] font-semibold text-[var(--text-primary)]">{homeLabels.todaysSchedule}</h3>
                <button
                  type="button"
                  onclick={refreshSchedules}
                  disabled={refreshingSchedule}
                  class="v-btn-secondary min-h-[44px] px-4 text-[13.5px]"
                >
                  <Icon name="refresh-cw" size={15} />
                  <span>{refreshingSchedule ? homeLabels.updating : homeLabels.updateSchedule}</span>
                </button>
              </div>

              <IrrigationScheduleList
                entries={todaySchedule?.entries || []}
                fieldStatuses={fieldSummaries}
                onChanged={loadDashboard}
              />
            </div>
          </div>
        {/if}
      </section>
    {/if}
  {/if}
</div>
