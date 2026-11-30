<script lang="ts">
  import { onMount } from 'svelte';
  import Icon from '$lib/components/Icon.svelte';
  import Chart from '$lib/components/Chart.svelte';
  import { api, ApiError, getCachedMeta } from '$lib/api';
  import { currentLanguage } from '$lib/i18n';
  import { pt, formatTimeAgoIso } from '$lib/plainLanguage';
  import type { ChartSpec, FarmDecisionOverview, FieldDecision, WeatherCurrent, WeatherForecast } from '$lib/types';

  let loading = $state(true);
  let refreshing = $state(false);
  let error = $state('');
  let decisions = $state<FieldDecision[]>([]);
  let selectedFieldId = $state<number>(0);
  let current = $state<WeatherCurrent | null>(null);
  let forecast = $state<WeatherForecast | null>(null);
  let cachedAt = $state<string | null>(null);
  let showTechnical = $state(false);

  let copy = $derived(pt($currentLanguage));

  let labels = $derived.by(() => {
    if ($currentLanguage === 'hi') {
      return {
        pageTitle: 'आसमान और बारिश पढ़ें',
        subtitle: 'चुने हुए खेत के स्थान पर आधारित मौसम और बारिश अनुमान',
        selectAria: 'मौसम के लिए खेत चुनें',
        noLocOpt: '(स्थान नहीं जुड़ा)',
        refreshing: 'ताज़ा हो रहा है...',
        updateWeather: 'मौसम ताज़ा करें',
        missingLocExtra: 'सही स्थान (निर्देशांक) जोड़ने तक वर्दंट किसी दूसरे शहर का मौसम अनुमान नहीं दिखाएगा।',
        forWord: 'के लिए',
        rain5dTitle: '7-दिन बारिश अनुमान',
        totalMm: (m: number) => `कुल ${m > 0 && m < 10 ? m.toFixed(1) : Math.round(m)} mm`,
        rainHeavy: (r24: number) => `जल्द अच्छी बारिश की संभावना है (24 घंटे में ${r24.toFixed(1)} mm)। यदि मिट्टी सूखी न हो तो सिंचाई रोकें।`,
        rainLight: (r24: number, r72: number) => `हल्की बारिश संभव है (24 घंटे में ${r24.toFixed(1)} mm), अगले 3 दिनों में कुल ${r72.toFixed(1)} mm।`,
        rainDry: (r24: number) => `आगे मौसम सूखा रहेगा (24 घंटे में ${r24.toFixed(1)} mm)। मिट्टी की जाँच के अनुसार सिंचाई तय करें।`,
        hourlyTitle: 'आने वाला तापमान और बारिश',
        dailyTitle: '7 दिन का तापमान और संभावित बारिश',
        forecastFor: (name: string) => `${name} के लिए पूर्वानुमान`,
        tempSeries: 'तापमान (°C)',
        rainSeries: 'बारिश (mm)',
        minAgo: (m: number) => `${m} मिनट पहले`,
        outsideNow: 'अभी का बाहरी मौसम',
        humidity: 'नमी',
        windSpeed: 'हवा की गति',
        rain24h: 'संभावित बारिश (24 घंटे)',
        rain3d: 'संभावित बारिश (3 दिन)',
        outlook5d: (name: string) => `${name} के लिए 7 दिन का मौसम`,
        tempLabel: 'तापमान',
        rainLabel: 'बारिश',
        humidityLabel: 'नमी',
        dateLabel: 'तारीख',
        conditionsLabel: 'मौसम',
        tempRangeLabel: 'तापमान (न्यूनतम / अधिकतम)',
        rainChanceLabel: 'बारिश संभावना',
        expectedRainLabel: 'संभावित बारिश',
        et0Label: 'वाष्पीकरण (Est. ET₀)',
        showTech: 'तकनीकी वाष्पीकरण (ET₀) देखें',
        hideTech: 'तकनीकी वाष्पीकरण (ET₀) छिपाएं'
      };
    }
    if ($currentLanguage === 'kn') {
      return {
        pageTitle: 'ಆಕಾಶ ಮತ್ತು ಮಳೆ ಓದಿ',
        subtitle: 'ಆಯ್ದ ಹೊಲದ ಸ್ಥಳಕ್ಕೆ ನೇರವಾಗಿ ಸಂಬಂಧಿಸಿದ ಹವಾಮಾನ ಮುನ್ಸೂಚನೆ',
        selectAria: 'ಹವಾಮಾನಕ್ಕಾಗಿ ಹೊಲ ಆಯ್ಕೆಮಾಡಿ',
        noLocOpt: '(ಸ್ಥಳ ಸೇರಿಸಿಲ್ಲ)',
        refreshing: 'ನವೀಕರಿಸಲಾಗುತ್ತಿದೆ...',
        updateWeather: 'ಹವಾಮಾನ ನವೀಕರಿಸಿ',
        missingLocExtra: 'ಹೊಲದ ನಿಖರ ಸ್ಥಳ ಉಳಿಸುವವರೆಗೆ ವರ್ಡಾಂಟ್ ಬೇರೆ ಊರಿನ ಅಂದಾಜು ತೋರಿಸುವುದಿಲ್ಲ.',
        forWord: 'ಹೊಲಕ್ಕೆ',
        rain5dTitle: '7 ದಿನಗಳ ಮಳೆ ಮುನ್ಸೂಚನೆ',
        totalMm: (m: number) => `ಒಟ್ಟು ${m > 0 && m < 10 ? m.toFixed(1) : Math.round(m)} mm`,
        rainHeavy: (r24: number) => `ಶೀಘ್ರದಲ್ಲೇ ಉತ್ತಮ ಮಳೆ ನಿರೀಕ್ಷಿಸಲಾಗಿದೆ (24 ಗಂಟೆಯಲ್ಲಿ ${r24.toFixed(1)} mm). ಮಣ್ಣು ಒಣಗಿಲ್ಲದಿದ್ದರೆ ನೀರು ತಡೆಹಿಡಿಯಿರಿ.`,
        rainLight: (r24: number, r72: number) => `ಸ್ವಲ್ಪ ಮಳೆ ಸಾಧ್ಯತೆ ಇದೆ (24 ಗಂಟೆಯಲ್ಲಿ ${r24.toFixed(1)} mm, 3 ದಿನಗಳಲ್ಲಿ ${r72.toFixed(1)} mm).`,
        rainDry: (r24: number) => `ಮುಂದೆ ಒಣ ಹವೆ ಇರುತ್ತದೆ (24 ಗಂಟೆಯಲ್ಲಿ ${r24.toFixed(1)} mm). ಮಣ್ಣಿನ ತಪಾಸಣೆ ಪ್ರಕಾರ ನೀರು ಕೊಡಿ.`,
        hourlyTitle: 'ಮುಂಬರುವ ಉಷ್ಣತೆ ಮತ್ತು ಮಳೆ',
        dailyTitle: '7 ದಿನಗಳ ಉಷ್ಣತೆ ಮತ್ತು ನಿರೀಕ್ಷಿತ ಮಳೆ',
        forecastFor: (name: string) => `${name} ಮುನ್ಸೂಚನೆ`,
        tempSeries: 'ಉಷ್ಣತೆ (°C)',
        rainSeries: 'ಮಳೆ (mm)',
        minAgo: (m: number) => `${m} ನಿಮಿಷ ಹಿಂದೆ`,
        outsideNow: 'ಪ್ರಸ್ತುತ ಹೊರಗಿನ ಹವಾಮಾನ',
        humidity: 'ಆರ್ದ್ರತೆ',
        windSpeed: 'ಗಾಳಿಯ ವೇಗ',
        rain24h: 'ನಿರೀಕ್ಷಿತ ಮಳೆ (24 ಗಂಟೆ)',
        rain3d: 'ನಿರೀಕ್ಷಿತ ಮಳೆ (3 ದಿನ)',
        outlook5d: (name: string) => `${name} · 7 ದಿನಗಳ ಮುನ್ಸೂಚನೆ`,
        tempLabel: 'ಉಷ್ಣತೆ',
        rainLabel: 'ಮಳೆ',
        humidityLabel: 'ಆರ್ದ್ರತೆ',
        dateLabel: 'ದಿನಾಂಕ',
        conditionsLabel: 'ಸ್ಥಿತಿ',
        tempRangeLabel: 'ಉಷ್ಣತೆ (ಕನಿಷ್ಠ / ಗರಿಷ್ಠ)',
        rainChanceLabel: 'ಮಳೆ ಸಾಧ್ಯತೆ',
        expectedRainLabel: 'ನಿರೀಕ್ಷಿತ ಮಳೆ',
        et0Label: 'ಆವಿಯಾಗುವಿಕೆ (Est. ET₀)',
        showTech: 'ತಾಂತ್ರಿಕ ಆವಿಯಾಗುವಿಕೆ (ET₀) ತೋರಿಸಿ',
        hideTech: 'ತಾಂತ್ರಿಕ ಆವಿಯಾಗುವಿಕೆ (ET₀) ಮರೆಮಾಡಿ'
      };
    }
    return {
      pageTitle: 'Read the sky',
      subtitle: 'Forecast tied directly to your selected field coordinates',
      selectAria: 'Select field for weather',
      noLocOpt: '(No location added)',
      refreshing: 'Refreshing...',
      updateWeather: 'Update weather',
      missingLocExtra: 'Until coordinates are saved, Verdant will not show guesses from another town.',
      forWord: 'for',
      rain5dTitle: 'Rain Forecast (Next 7 Days)',
      totalMm: (m: number) => `${m > 0 && m < 10 ? m.toFixed(1) : Math.round(m)} MM TOTAL`,
      rainHeavy: (r24: number) => `Meaningful rain expected soon (${r24.toFixed(1)} mm in 24h). Hold watering if soil is not dry.`,
      rainLight: (r24: number, r72: number) => `Light rain near term (${r24.toFixed(1)} mm in 24h), with ${r72.toFixed(1)} mm expected over 3 days.`,
      rainDry: (r24: number) => `Dry 48h ahead (${r24.toFixed(1)} mm in 24h) — do not wait on rain if soil is already low.`,
      hourlyTitle: 'Upcoming temperature and rain',
      dailyTitle: '7-day temperature and expected rain',
      forecastFor: (name: string) => `Forecast for ${name}`,
      tempSeries: 'Temp (°C)',
      rainSeries: 'Rain (mm)',
      minAgo: (m: number) => `${m} min ago`,
      outsideNow: 'Outside conditions now',
      humidity: 'Humidity',
      windSpeed: 'Wind speed',
      rain24h: 'Expected rain (24h)',
      rain3d: 'Expected rain (3 days)',
      outlook5d: (name: string) => `7-day outlook for ${name}`,
      tempLabel: 'Temp',
      rainLabel: 'Rain',
      humidityLabel: 'Humidity',
      dateLabel: 'Date',
      conditionsLabel: 'Conditions',
      tempRangeLabel: 'Temp (min / max)',
      rainChanceLabel: 'Rain chance',
      expectedRainLabel: 'Expected rain',
      et0Label: 'Est. ET₀',
      showTech: 'Show evaporation rate (ET₀)',
      hideTech: 'Hide evaporation rate (ET₀)'
    };
  });

  async function loadWeather(fieldId: number, forceRefresh = false) {
    if (!fieldId) return;
    refreshing = forceRefresh;
    error = '';
    const qs = forceRefresh ? '?refresh=1' : '';
    try {
      const [cRes, fRes] = await Promise.all([
        api.get<WeatherCurrent>(`/api/v1/weather/current/${fieldId}${qs}`),
        api.get<WeatherForecast>(`/api/v1/weather/forecast/${fieldId}${qs}`)
      ]);
      current = cRes;
      forecast = fRes;
      cachedAt = getCachedMeta(cRes)?.cachedAt || getCachedMeta(fRes)?.cachedAt || null;
    } catch (err: any) {
      error = err instanceof ApiError ? err.message : copy.errorNetworkRetry;
    } finally {
      refreshing = false;
    }
  }

  onMount(async () => {
    loading = true;
    try {
      const overview = await api.get<FarmDecisionOverview>('/api/v1/decision/farm');
      decisions = overview?.decisions || [];
      if (decisions.length > 0) {
        const preferred = decisions.find((d) => d.has_coordinates) || decisions[0];
        selectedFieldId = preferred.field_id;
        await loadWeather(selectedFieldId);
      }
    } catch (err: any) {
      error = err instanceof ApiError ? err.message : copy.errorNetworkRetry;
    } finally {
      loading = false;
    }
  });

  async function selectField(id: number) {
    selectedFieldId = id;
    await loadWeather(id);
  }

  let selectedField = $derived(decisions.find((d) => d.field_id === selectedFieldId) || null);

  let observationLabel = $derived.by(() => {
    if (!current) return copy.weatherUnavailable;
    if (current.observation_type === 'observation' || current.observation_type === 'live') return copy.liveWeather;
    if (current.observation_type === 'cached_observation' || current.observation_type === 'cached') return copy.cachedWeather;
    if (current.observation_type === 'historical_db') return copy.savedWeather;
    return current.cached ? copy.cachedWeather : copy.liveWeather;
  });

  let rainAdvice = $derived.by(() => {
    const r24 = forecast?.next_24h_rain_mm ?? selectedField?.forecast_24h_rain_mm ?? 0;
    const r72 = forecast?.next_72h_rain_mm ?? selectedField?.forecast_72h_rain_mm ?? 0;
    if (r24 >= 8) return labels.rainHeavy(r24);
    if (r72 >= 10) return labels.rainLight(r24, r72);
    return labels.rainDry(r24);
  });

  let hourlySpec = $derived.by((): ChartSpec | null => {
    const slots = forecast?.hourly || [];
    const fieldLabel = selectedField?.field_name || '';
    if (slots.length > 0) {
      return {
        id: 'weather-hourly',
        title: labels.hourlyTitle,
        subtitle: selectedField?.location ? `${labels.forecastFor(fieldLabel)} (${selectedField.location})` : labels.forecastFor(fieldLabel),
        kind: 'line',
        x_axis_labels: slots.slice(0, 12).map((s) =>
          new Date(s.timestamp).toLocaleString([], { weekday: 'short', hour: '2-digit' })
        ),
        y_axis_unit: '',
        series: [
          { name: labels.tempSeries, type: 'line', unit: '°C', values: slots.slice(0, 12).map((s) => s.temperature) },
          { name: labels.rainSeries, type: 'bar', unit: ' mm', values: slots.slice(0, 12).map((s: any) => s.rainfall_mm_3h ?? s.expected_rainfall_mm ?? 0) }
        ]
      };
    }
    const days = forecast?.forecast || [];
    if (days.length > 0) {
      return {
        id: 'weather-daily',
        title: labels.dailyTitle,
        subtitle: labels.forecastFor(fieldLabel),
        kind: 'line',
        x_axis_labels: days.map((d) => d.date),
        y_axis_unit: '',
        series: [
          { name: labels.tempSeries, type: 'line', unit: '°C', values: days.map((d) => d.temperature) },
          { name: labels.rainSeries, type: 'bar', unit: ' mm', values: days.map((d) => d.expected_rainfall_mm ?? 0) }
        ]
      };
    }
    return null;
  });

  let rainDays = $derived((forecast?.forecast || []).slice(0, 7));
  let rain5dTotal = $derived(rainDays.reduce((acc, d) => acc + (d.expected_rainfall_mm ?? 0), 0));
  let rain5dMax = $derived(Math.max(2, ...rainDays.map((d) => d.expected_rainfall_mm ?? 0)));

  function formatMmTick(mm: number): string {
    if (!mm || mm <= 0) return '0';
    if (mm < 1) return mm.toFixed(1);
    return `${Math.round(mm)}`;
  }
</script>

<svelte:head>
  <title>{copy.navWeather} - Verdant</title>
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
        value={selectedFieldId}
        onchange={(e) => selectField(Number((e.target as HTMLSelectElement).value))}
        class="v-input w-full sm:w-auto min-w-[220px] min-h-[46px] text-[14px]"
        aria-label={labels.selectAria}
      >
        {#each decisions as d}
          <option value={d.field_id}>
            {d.field_name}{d.location ? ` (${d.location})` : d.has_coordinates ? '' : ` ${labels.noLocOpt}`}
          </option>
        {/each}
      </select>

      <button
        type="button"
        disabled={refreshing || !selectedFieldId}
        onclick={() => loadWeather(selectedFieldId, true)}
        class="v-btn-secondary v-press min-h-[46px] px-4 text-[14px]"
      >
        <Icon name="refresh-cw" size={15} />
        <span>{refreshing ? labels.refreshing : labels.updateWeather}</span>
      </button>
    </div>
  </div>

  {#if error}
    <div role="alert" class="rounded-lg border border-[color-mix(in_srgb,var(--status-danger-text)_30%,transparent)] bg-[var(--status-danger-bg)] p-4 text-[14px] text-[var(--status-danger-text)]">
      {error}
    </div>
  {/if}

  {#if loading}
    <div class="v-card h-48 bg-[var(--bg-raised)]"></div>
  {:else if selectedField && !selectedField.has_coordinates}
    <div class="v-card p-6 space-y-3.5">
      <div class="flex items-center gap-2.5 text-[var(--status-warn-text)]">
        <Icon name="map-pin" size={20} />
        <h2 class="text-[16px] font-semibold text-[var(--text-primary)]">{copy.noWeatherLocation} · {selectedField.field_name}</h2>
      </div>
      <p class="text-[14px] text-[var(--text-secondary)] max-w-xl leading-relaxed">
        {copy.missingLocationHint} {labels.missingLocExtra}
      </p>
      <a href={`/fields/${selectedField.field_id}/edit`} class="v-btn-primary v-press min-h-[46px] px-4 text-[14px]">
        {copy.addLocationCta}
      </a>
    </div>
  {:else if current}
    <!-- Prominent Hero Conditions + Field-Specific Rain Decision Banner -->
    <section class="v-card p-5 space-y-4">
      <div class="flex flex-wrap items-center justify-between gap-2 text-[12.5px]">
        <span class="text-[var(--text-secondary)] font-medium">
          {selectedField?.field_name}{#if selectedField?.location} · {selectedField.location}{/if}
        </span>
        <div class="flex items-center gap-2">
          <span class="inline-flex items-center px-2.5 py-0.5 rounded-full border border-[var(--border-hairline)] bg-[var(--bg-raised)] font-mono text-[11.5px] font-medium text-[var(--text-primary)]">
            {observationLabel}
          </span>
          {#if current.recorded_at}
            <span class="font-mono text-[12px] text-[var(--text-muted)] tabular-nums">
              {current.age_minutes != null ? labels.minAgo(Math.max(1, Math.round(current.age_minutes))) : formatTimeAgoIso(current.recorded_at, $currentLanguage)}
            </span>
          {/if}
        </div>
      </div>

      <div class="flex flex-wrap items-end justify-between gap-4">
        <div class="font-editorial text-[46px] sm:text-[54px] font-medium leading-none tracking-[-0.03em] tabular-nums text-[var(--text-primary)]">
          {current.temperature != null ? `${Math.round(current.temperature)}°C` : '—'}
        </div>
        <div class="text-left sm:text-right">
          <div class="text-[16px] font-semibold text-[var(--text-primary)] capitalize">
            {current.conditions || copy.weatherUnavailable}
          </div>
          <div class="text-[13.5px] text-[var(--text-secondary)] mt-0.5 font-mono tabular-nums">
            {labels.humidity} {current.humidity != null ? `${Math.round(current.humidity)}%` : '—'} ·
            {labels.windSpeed} {current.wind_speed != null ? `${current.wind_speed.toFixed(1)} m/s` : '—'}
          </div>
        </div>
      </div>

      <div class="rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-raised)] p-3.5 text-[14px] text-[var(--text-primary)] leading-relaxed">
        <span class="font-semibold">{selectedField?.field_name}:</span> {rainAdvice}
      </div>
    </section>

    <!-- Primary 7-day Rainfall Forecast Strip (matching Rain Forecast reference) -->
    {#if rainDays.length > 0}
      <section class="v-card p-5 space-y-4">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <div class="flex items-center gap-2">
            <span class="flex h-8 w-8 items-center justify-center rounded-lg bg-[#EAF3FA] dark:bg-[#1A2D3B] text-[#3579A6] dark:text-[#7EB4D9]">
              <Icon name="cloud-rain" size={17} />
            </span>
            <h2 class="text-[16.5px] font-semibold text-[var(--text-primary)]">{labels.rain5dTitle}</h2>
          </div>
          <span class="font-mono text-[12px] font-semibold tracking-wide text-[#3579A6] dark:text-[#7EB4D9] tabular-nums">
            {labels.totalMm(rain5dTotal)}
          </span>
        </div>

        <div class="grid grid-cols-7 gap-1.5 sm:gap-3 pt-1">
          {#each rainDays as day}
            {@const mm = day.expected_rainfall_mm ?? 0}
            {@const pct = mm > 0 ? Math.max(12, Math.round((mm / rain5dMax) * 100)) : 5}
            <div class="flex flex-col items-center gap-1.5 min-w-0">
              <span class="font-mono text-[11px] sm:text-[12px] font-semibold tabular-nums truncate {mm >= 0.8 ? 'text-[#3579A6] dark:text-[#7EB4D9]' : mm > 0 ? 'text-[var(--text-primary)]' : 'text-[var(--text-muted)]'}">
                {formatMmTick(mm)}<span class="hidden sm:inline">{mm > 0 ? ' mm' : ''}</span>
              </span>
              <div class="w-full max-w-[38px] h-20 rounded-lg bg-[var(--bg-raised)] flex items-end justify-center p-1 border border-[var(--border-hairline)]">
                <div
                  class="w-full rounded-t-md transition-all duration-300 {mm > 0 ? 'bg-[#7EB4D9] dark:bg-[#5E97BF]' : 'bg-[var(--border-strong)] opacity-35'}"
                  style={`height: ${pct}%;`}
                ></div>
              </div>
              <span class="text-[11px] sm:text-[12px] font-medium text-[var(--text-secondary)] truncate">
                {new Date(day.date).toLocaleDateString([], { weekday: 'short' })}
              </span>
            </div>
          {/each}
        </div>
      </section>
    {/if}

    <!-- Hourly / 5-Day Temperature & Rain ECharts -->
    {#if hourlySpec}
      <Chart spec={hourlySpec} height={265} />
    {:else}
      <div class="v-card p-8 text-center text-[14px] text-[var(--text-secondary)]">
        {forecast?.message || copy.weatherUnavailable}
      </div>
    {/if}

    {#if forecast?.forecast?.length}
      <div class="v-card overflow-hidden">
        <div class="px-5 py-3.5 border-b border-[var(--border-hairline)] flex flex-wrap items-center justify-between gap-2">
          <h2 class="text-[15.5px] font-semibold text-[var(--text-primary)]">{labels.outlook5d(selectedField?.field_name || '')}</h2>
          <button
            type="button"
            onclick={() => (showTechnical = !showTechnical)}
            class="v-btn-ghost min-h-[38px] px-2.5 text-[13px] text-[var(--text-secondary)] cursor-pointer"
            aria-expanded={showTechnical}
          >
            <span>{showTechnical ? labels.hideTech : labels.showTech}</span>
            <Icon name={showTechnical ? 'chevron-up' : 'chevron-down'} size={14} />
          </button>
        </div>

        <!-- Mobile Forecast Cards (< md) -->
        <div class="md:hidden divide-y divide-[var(--border-hairline)]">
          {#each forecast.forecast as day}
            <div class="p-4 space-y-1.5">
              <div class="flex items-center justify-between gap-2">
                <span class="font-mono text-[14px] font-semibold text-[var(--text-primary)]">{day.date}</span>
                <span class="text-[13.5px] capitalize text-[var(--text-secondary)]">{day.conditions}</span>
              </div>
              <div class="grid grid-cols-3 gap-2 text-[13px] pt-1 font-mono tabular-nums">
                <div>
                  <span class="text-[var(--text-muted)] font-sans block text-[12px]">{labels.tempLabel}</span>
                  <span>
                    {day.min_temperature != null && day.max_temperature != null
                      ? `${Math.round(day.min_temperature)}°/${Math.round(day.max_temperature)}°`
                      : `${Math.round(day.temperature)}°C`}
                  </span>
                </div>
                <div>
                  <span class="text-[var(--text-muted)] font-sans block text-[12px]">{labels.rainLabel}</span>
                  <span>{(day.expected_rainfall_mm ?? 0).toFixed(1)} mm ({Math.round(day.rainfall_probability)}%)</span>
                </div>
                <div>
                  <span class="text-[var(--text-muted)] font-sans block text-[12px]">{labels.humidityLabel}</span>
                  <span>{Math.round(day.humidity)}%</span>
                </div>
              </div>
              {#if showTechnical && day.et0_mm != null}
                <p class="text-[12.5px] font-mono tabular-nums text-[var(--text-muted)] pt-1">
                  {labels.et0Label}: {day.et0_mm.toFixed(1)} mm
                </p>
              {/if}
            </div>
          {/each}
        </div>

        <!-- Desktop Forecast Table (md+) -->
        <div class="hidden md:block overflow-x-auto">
          <table class="w-full text-left border-collapse text-[13.5px]">
            <thead>
              <tr class="border-b border-[var(--border-hairline)] bg-[var(--bg-raised)] text-[12px] font-medium text-[var(--text-secondary)]">
                <th class="py-2.5 px-4">{labels.dateLabel}</th>
                <th class="py-2.5 px-4">{labels.conditionsLabel}</th>
                <th class="py-2.5 px-4 text-right">{labels.tempRangeLabel}</th>
                <th class="py-2.5 px-4 text-right">{labels.humidityLabel}</th>
                <th class="py-2.5 px-4 text-right">{labels.rainChanceLabel}</th>
                <th class="py-2.5 px-4 text-right">{labels.expectedRainLabel}</th>
                {#if showTechnical}
                  <th class="py-2.5 px-4 text-right">{labels.et0Label}</th>
                {/if}
              </tr>
            </thead>
            <tbody class="divide-y divide-[var(--border-hairline)]">
              {#each forecast.forecast as day}
                <tr>
                  <td class="py-2.5 px-4 font-mono text-[13px] text-[var(--text-primary)]">{day.date}</td>
                  <td class="py-2.5 px-4 capitalize text-[var(--text-secondary)]">{day.conditions}</td>
                  <td class="py-2.5 px-4 text-right font-mono tabular-nums text-[var(--text-primary)]">
                    {day.min_temperature != null && day.max_temperature != null
                      ? `${Math.round(day.min_temperature)}° / ${Math.round(day.max_temperature)}°C`
                      : `${Math.round(day.temperature)}°C`}
                  </td>
                  <td class="py-2.5 px-4 text-right font-mono tabular-nums text-[var(--text-secondary)]">{Math.round(day.humidity)}%</td>
                  <td class="py-2.5 px-4 text-right font-mono tabular-nums text-[var(--text-secondary)]">{Math.round(day.rainfall_probability)}%</td>
                  <td class="py-2.5 px-4 text-right font-mono tabular-nums text-[var(--text-primary)]">{(day.expected_rainfall_mm ?? 0).toFixed(1)} mm</td>
                  {#if showTechnical}
                    <td class="py-2.5 px-4 text-right font-mono tabular-nums text-[var(--text-secondary)]">{day.et0_mm != null ? `${day.et0_mm.toFixed(1)} mm` : '—'}</td>
                  {/if}
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
      </div>
    {/if}
  {/if}
</div>
