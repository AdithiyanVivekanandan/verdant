<script lang="ts">
  import { onMount } from 'svelte';
  import Icon from '$lib/components/Icon.svelte';
  import FieldOverviewCard from '$lib/components/FieldOverviewCard.svelte';
  import Chart from '$lib/components/Chart.svelte';
  import IrrigationScheduleList from '$lib/components/IrrigationScheduleList.svelte';
  import IrrigationIntelligenceCard from '$lib/components/IrrigationIntelligenceCard.svelte';
  import { api, ApiError } from '$lib/api';
  import { currentLanguage } from '$lib/i18n';
  import { getCropEmblem, resolveMoistureProvenance } from '$lib/cropIdentity';
  import { pt, resolveStatusCode, formatLitresCompact } from '$lib/plainLanguage';
  import { openAssistant } from '$lib/stores/assistant';
  import type {
    ChartSpec,
    FarmerStatusCode,
    FarmDecisionOverview,
    FieldDecision,
    IrrigationEvent,
    IrrigationEventList,
    TodaySchedule
  } from '$lib/types';

  let loading = $state(true);
  let error = $state('');
  let overview: FarmDecisionOverview | null = $state(null);
  let todaySchedule: TodaySchedule | null = $state(null);
  let selectedFieldId = $state<number>(0);
  let lastWatering = $state<IrrigationEvent | null>(null);
  let loggingWater = $state(false);
  let logSuccess = $state('');
  let logError = $state('');
  let activeFilter: 'all' | FarmerStatusCode = $state('all');

  let copy = $derived(pt($currentLanguage));

  let labels = $derived.by(() => {
    if ($currentLanguage === 'hi') {
      return {
        back: 'वापस',
        badge: 'सिंचाई मार्गदर्शक',
        updateAdvice: 'अपडेट करें',
        allLabel: 'सभी',
        noDataTag: 'डेटा नहीं',
        soilMoistureRow: 'मिट्टी की नमी',
        rain48Row: 'अगले 24–72 घंटे की बारिश',
        lastWaterRow: 'आखिरी सिंचाई',
        noWateringYet: 'हाल में कोई सिंचाई दर्ज नहीं',
        daysAgo: (d: number) => (d === 0 ? 'आज' : d === 1 ? '1 दिन पहले' : `${d} दिन पहले`),
        afterWaterTitle: 'पानी देने के बाद',
        afterWaterBody: (name: string) => `${name} में सिंचाई दर्ज करें ताकि वर्दंट आपका फार्म ब्रीफ अपडेट करे और दोहराए गए रिमाइंडर न भेजे।`,
        recordWaterDone: 'सिंचाई हो गई — दर्ज करें',
        recordingWater: 'दर्ज हो रहा है...',
        waterLoggedMsg: 'सिंचाई दर्ज हो गई। आपका फार्म ब्रीफ और सलाह अपडेट हो गए हैं।',
        askAboutBtn: 'सिंचाई के बारे में पूछें',
        recordSoilFirst: 'पहले मिट्टी की नमी दर्ज करें',
        openFieldLink: 'खेत विवरण देखें',
        headlineDryWaitRain: (name: string) => `${name} को आज हल्की सिंचाई दें — आगे की बारिश कम है`,
        headlineWaitRain: (name: string) => `${name} में अभी रुकें — अच्छी बारिश होने वाली है`,
        headlineHealthy: (name: string) => `${name} को आज पानी नहीं चाहिए`,
        headlineCheckFirst: (name: string) => `${name} में पानी देने से पहले मिट्टी की जाँच करें`,
        chartTitle: 'पानी की जरूरत और संभावित बारिश (24 घंटे)',
        chartSub: 'केवल ताज़ा व भरोसेमंद जाँच वाले खेत दिखाए जा रहे हैं',
        waterNeedSeries: 'अनुमानित पानी जरूरत (mm)',
        rain24Series: 'संभावित बारिश (mm)',
        pausedTitle: 'सिंचाई मात्रा चार्ट अभी रुका है',
        pausedBody: 'ताज़ा मिट्टी जाँच होने के बाद ही सटीक पानी मात्रा दिखाई जाती है। पहले नीचे दिए गए सेंसर/खेत की जाँच करें।',
        actionGroupTitle: 'सिंचाई स्थिति (भरोसेमंद जाँच वाले खेत)',
        checkFirstTitle: 'पहले सेंसर या मिट्टी की जाँच करें',
        checkFirstSub: 'इन खेतों में पुरानी या अधूरी रीडिंग है — जाँच के बाद ही सिंचाई सलाह तय होगी।',
        scheduleTitle: 'आज के तय सिंचाई कार्य',
        scheduleNote: 'अच्छी बारिश का अनुमान होने पर सिंचाई रोकी या कम की जा सकती है।',
        askPrompt: (name: string) => `${name} में आज पानी कब और कितना देना चाहिए?`,
        chips: {
          irrigation_recommended: 'आज पानी दें',
          check_before_watering: 'पहले जाँच करें',
          sensor_needs_attention: 'सेंसर जाँचें',
          measurement_needed: 'रीडिंग जोड़ें',
          possible_excess_moisture: 'अधिक पानी संकेत',
          no_watering_needed: 'अभी ठीक है'
        } as Record<FarmerStatusCode, string>
      };
    }
    if ($currentLanguage === 'kn') {
      return {
        back: 'ಹಿಂದೆ',
        badge: 'ನೀರಾವರಿ ಮಾರ್ಗದರ್ಶಿ',
        updateAdvice: 'ನವೀಕರಿಸಿ',
        allLabel: 'ಎಲ್ಲಾ',
        noDataTag: 'ಅಳತೆ ಇಲ್ಲ',
        soilMoistureRow: 'ಮಣ್ಣಿನ ತೇವಾಂಶ',
        rain48Row: 'ಮುಂದಿನ 24–72 ಗಂಟೆ ಮಳೆ',
        lastWaterRow: 'ಕೊನೆಯ ನೀರಾವರಿ',
        noWateringYet: 'ಇತ್ತೀಚೆಗೆ ನೀರಾವರಿ ದಾಖಲಾಗಿಲ್ಲ',
        daysAgo: (d: number) => (d === 0 ? 'ಇಂದು' : d === 1 ? '1 ದಿನದ ಹಿಂದೆ' : `${d} ದಿನಗಳ ಹಿಂದೆ`),
        afterWaterTitle: 'ನೀರು ಕೊಟ್ಟ ನಂತರ',
        afterWaterBody: (name: string) => `${name} ಹೊಲಕ್ಕೆ ನೀರು ಕೊಟ್ಟಿದ್ದನ್ನು ದಾಖಲಿಸಿ — ಫಾರ್ಮ್ ಬ್ರೀಫ್ ನವೀಕರಿಸುತ್ತದೆ ಮತ್ತು ಪುನರಾವರ್ತಿತ ಎಚ್ಚರಿಕೆಗಳನ್ನು ನಿಲ್ಲಿಸುತ್ತದೆ.`,
        recordWaterDone: 'ನೀರು ಕೊಡಲಾಗಿದೆ ಎಂದು ದಾಖಲಿಸಿ',
        recordingWater: 'ದಾಖಲಿಸಲಾಗುತ್ತಿದೆ...',
        waterLoggedMsg: 'ನೀರಾವರಿ ದಾಖಲಾಗಿದೆ. ನಿಮ್ಮ ಫಾರ್ಮ್ ಬ್ರೀಫ್ ಮತ್ತು ಸಲಹೆ ನವೀಕರಿಸಲಾಗಿದೆ.',
        askAboutBtn: 'ನೀರಾವರಿ ಬಗ್ಗೆ ಕೇಳಿ',
        recordSoilFirst: 'ಮೊದಲು ಮಣ್ಣಿನ ತೇವಾಂಶ ದಾಖಲಿಸಿ',
        openFieldLink: 'ಹೊಲದ ವಿವರ ನೋಡಿ',
        headlineDryWaitRain: (name: string) => `${name} ಹೊಲಕ್ಕೆ ಇಂದು ಸ್ವಲ್ಪ ನೀರು ಕೊಡಿ — ಮುಂಬರುವ ಮಳೆ ಸಾಕಾಗುವುದಿಲ್ಲ`,
        headlineWaitRain: (name: string) => `${name} ಹೊಲಕ್ಕೆ ಕಾಯಿರಿ — ಉತ್ತಮ ಮಳೆ ನಿರೀಕ್ಷಿಸಲಾಗಿದೆ`,
        headlineHealthy: (name: string) => `${name} ಹೊಲಕ್ಕೆ ಇಂದು ನೀರು ಬೇಡ`,
        headlineCheckFirst: (name: string) => `${name} ಹೊಲಕ್ಕೆ ನೀರು ಕೊಡುವ ಮೊದಲು ಮಣ್ಣನ್ನು ಪರಿಶೀಲಿಸಿ`,
        chartTitle: 'ನೀರಿನ ಅಗತ್ಯ ಮತ್ತು ಮುಂದಿನ 24 ಗಂಟೆ ಮಳೆ',
        chartSub: 'ತಾಜಾ ಹಾಗೂ ವಿಶ್ವಾಸಾರ್ಹ ಅಳತೆ ಇರುವ ಹೊಲಗಳು ಮಾತ್ರ',
        waterNeedSeries: 'ಅಂದಾಜು ನೀರಿನ ಅಗತ್ಯ (mm)',
        rain24Series: 'ನಿರೀಕ್ಷಿತ ಮಳೆ (mm)',
        pausedTitle: 'ನೀರಿನ ಲೆಕ್ಕಾಚಾರ ನಕ್ಷೆ ಸದ್ಯಕ್ಕೆ ನಿಂತಿದೆ',
        pausedBody: 'ಹೊಸ ಮಣ್ಣಿನ ಅಳತೆ ದಾಖಲಾದ ನಂತರವೇ ನಿಖರ ನೀರಿನ ಪ್ರಮಾಣ ತೋರಿಸಲಾಗುತ್ತದೆ. ಮೊದಲು ಕೆಳಗಿನ ಹೊಲಗಳ ತಪಾಸಣೆ ಮಾಡಿ.',
        actionGroupTitle: 'ನೀರಾವರಿ ಸ್ಥಿತಿ (ತಾಜಾ ಅಳತೆ ಇರುವ ಹೊಲಗಳು)',
        checkFirstTitle: 'ಮೊದಲು ಸೆನ್ಸರ್ ಅಥವಾ ಮಣ್ಣನ್ನು ಪರಿಶೀಲಿಸಿ',
        checkFirstSub: 'ಈ ಹೊಲಗಳ ಅಳತೆ ಹಳೆಯದು ಅಥವಾ ಲಭ್ಯವಿಲ್ಲ — ಹೊಸ ಅಳತೆಯ ನಂತರ ನೀರಿನ ಸಲಹೆ ಸಿಗುತ್ತದೆ.',
        scheduleTitle: 'ಇಂದಿನ ನಿಗದಿತ ನೀರಾವರಿ ಪಟ್ಟಿ',
        scheduleNote: 'ಮಳೆಯ ನಿರೀಕ್ಷೆಯಿದ್ದರೆ ನೀರಾವರಿಯನ್ನು ಮುಂದೂಡಬಹುದು.',
        askPrompt: (name: string) => `${name} ಹೊಲಕ್ಕೆ ಇಂದು ಯಾವಾಗ ಮತ್ತು ಎಷ್ಟು ನೀರು ಕೊಡಬೇಕು?`,
        chips: {
          irrigation_recommended: 'ಇಂದು ನೀರು ಕೊಡಿ',
          check_before_watering: 'ಮೊದಲು ಪರಿಶೀಲಿಸಿ',
          sensor_needs_attention: 'ಸೆನ್ಸರ್ ಪರಿಶೀಲಿಸಿ',
          measurement_needed: 'ಅಳತೆ ಸೇರಿಸಿ',
          possible_excess_moisture: 'ಹೆಚ್ಚುವರಿ ನೀರು',
          no_watering_needed: 'ಈಗ ಸರಿಯಾಗಿದೆ'
        } as Record<FarmerStatusCode, string>
      };
    }
    return {
      back: 'Back',
      badge: 'WATERING GUIDE',
      updateAdvice: 'Refresh',
      allLabel: 'All',
      noDataTag: 'No data',
      soilMoistureRow: 'Soil moisture',
      rain48Row: 'Rain forecast',
      lastWaterRow: 'Last watering',
      noWateringYet: 'No recent watering recorded',
      daysAgo: (d: number) => (d === 0 ? 'TODAY' : d === 1 ? '1 DAY AGO' : `${d} DAYS AGO`),
      afterWaterTitle: 'After you water',
      afterWaterBody: (name: string) => `Record that you watered ${name} so Verdant updates your Farm Brief and skips repeat reminders.`,
      recordWaterDone: 'Record watering done',
      recordingWater: 'Saving...',
      waterLoggedMsg: 'Watering recorded. Your Farm Brief and field advice have been updated.',
      askAboutBtn: 'Ask Verdant about watering',
      recordSoilFirst: 'Record soil reading first',
      openFieldLink: 'Open field details',
      headlineDryWaitRain: (name: string) => `Water ${name} today — do not wait for light rain.`,
      headlineWaitRain: (name: string) => `Hold watering on ${name} — rain is expected soon.`,
      headlineHealthy: (name: string) => `No watering needed for ${name} today.`,
      headlineCheckFirst: (name: string) => `Check ${name}'s soil before deciding to water.`,
      chartTitle: 'Watering need vs 24h expected rain',
      chartSub: 'Shown only for fields with reliable recent moisture measurements',
      waterNeedSeries: 'Estimated net need (mm)',
      rain24Series: 'Expected rain (24h, mm)',
      pausedTitle: 'Watering volume chart paused until a fresh check',
      pausedBody: 'Fields with outdated or missing readings are excluded so estimates are never shown as zero. Verify the soil checks below first.',
      actionGroupTitle: 'All fields · Watering status',
      checkFirstTitle: 'Check sensor or soil first',
      checkFirstSub: 'Watering calculations are paused on these fields until a fresh soil reading confirms current moisture.',
      scheduleTitle: "Today's scheduled watering runs",
      scheduleNote: 'Upcoming rain reduces how much irrigation is needed.',
      askPrompt: (name: string) => `Should I water ${name} today or wait for rain?`,
      chips: {
        irrigation_recommended: 'Water needed',
        check_before_watering: 'Check first',
        sensor_needs_attention: 'Sensor check',
        measurement_needed: 'Needs reading',
        possible_excess_moisture: 'Possible excess',
        no_watering_needed: 'Fine now'
      } as Record<FarmerStatusCode, string>
    };
  });

  async function loadLastWateringFor(fieldId: number) {
    if (!fieldId) {
      lastWatering = null;
      return;
    }
    const res = await api.get<IrrigationEventList>(`/api/v1/irrigation/events?field_id=${fieldId}&limit=1`).catch(() => null);
    lastWatering = res?.items?.[0] || null;
  }

  async function loadGuidance(refresh = false) {
    loading = true;
    error = '';
    try {
      const [farmRes, schedRes] = await Promise.all([
        api.get<FarmDecisionOverview>('/api/v1/decision/farm'),
        api.get<TodaySchedule>(`/api/v1/irrigation/schedule/today${refresh ? '?refresh=true' : ''}`).catch(() => null)
      ]);
      overview = farmRes;
      todaySchedule = schedRes;

      const list = farmRes?.decisions || [];
      if (list.length > 0) {
        const paramField =
          typeof window !== 'undefined' ? Number(new URLSearchParams(window.location.search).get('field')) : 0;
        if (paramField && list.some((d) => d.field_id === paramField)) {
          selectedFieldId = paramField;
        } else if (!selectedFieldId || !list.some((d) => d.field_id === selectedFieldId)) {
          const priority =
            list.find((d) => resolveStatusCode(d) === 'irrigation_recommended') ||
            list.find((d) => d.requires_attention) ||
            list[0];
          selectedFieldId = priority.field_id;
        }
        await loadLastWateringFor(selectedFieldId);
      }
    } catch (err: any) {
      error = err instanceof ApiError ? err.message : copy.errorNetworkRetry;
    } finally {
      loading = false;
    }
  }

  onMount(() => loadGuidance(false));

  async function selectField(id: number) {
    selectedFieldId = id;
    logSuccess = '';
    logError = '';
    await loadLastWateringFor(id);
  }

  async function recordWateringDone() {
    if (!selectedField) return;
    loggingWater = true;
    logSuccess = '';
    logError = '';
    try {
      await api.post('/api/v1/irrigation/events', {
        field_id: selectedField.field_id,
        water_volume_litres: selectedField.fao56_gross_litres ?? null,
        method: 'drip',
        source: 'manual',
        notes: 'Logged via Watering Guide'
      });
      logSuccess = labels.waterLoggedMsg;
      await loadGuidance(false);
    } catch (err: any) {
      logError = err instanceof ApiError ? err.message : copy.errorNetworkRetry;
    } finally {
      loggingWater = false;
    }
  }

  let decisions = $derived(overview?.decisions || []);
  let selectedField = $derived(decisions.find((d) => d.field_id === selectedFieldId) || decisions[0] || null);
  let selectedCode = $derived(selectedField ? resolveStatusCode(selectedField) : null);
  let selectedProv = $derived(selectedField ? resolveMoistureProvenance(selectedField, $currentLanguage) : null);
  let selectedEmblem = $derived(selectedField ? getCropEmblem(selectedField.crop_type) : getCropEmblem(''));

  let verdictHeadline = $derived.by(() => {
    if (!selectedField) return copy.navWatering;
    if (selectedCode === 'irrigation_recommended') {
      const r24 = selectedField.forecast_24h_rain_mm ?? 0;
      if (r24 >= 8) return labels.headlineWaitRain(selectedField.field_name);
      return labels.headlineDryWaitRain(selectedField.field_name);
    }
    if (selectedCode === 'check_before_watering' || selectedCode === 'measurement_needed' || selectedCode === 'sensor_needs_attention') {
      return labels.headlineCheckFirst(selectedField.field_name);
    }
    return labels.headlineHealthy(selectedField.field_name);
  });

  let verdictReason = $derived.by(() => {
    if (!selectedField) return '';
    const r24 = selectedField.forecast_24h_rain_mm ?? 0;
    const r72 = selectedField.forecast_72h_rain_mm ?? 0;
    let rainPriorityNote = '';
    if (selectedCode === 'irrigation_recommended' && r24 < 8) {
      if ($currentLanguage === 'hi') {
        rainPriorityNote = r72 > 0
          ? ` आगामी हल्की या देर से आने वाली बारिश (${r72.toFixed(1)} mm) सूखी जड़ों को तुरंत सहारा देने के लिए पर्याप्त नहीं है, इसलिए आज हल्की सिंचाई जरूरी है।`
          : ' अगले 24 घंटों में पर्याप्त बारिश की संभावना नहीं है, इसलिए आज सिंचाई करना सुरक्षित है।';
      } else if ($currentLanguage === 'kn') {
        rainPriorityNote = r72 > 0
          ? ` ಮುಂದಿನ ಹಗುರ ಅಥವಾ ತಡವಾದ ಮಳೆ (${r72.toFixed(1)} mm) ಒಣಗಿದ ಬೇರುಗಳಿಗೆ ತಕ್ಷಣ ರಕ್ಷಣೆ ನೀಡಲು ಸಾಕಾಗುವುದಿಲ್ಲ, ಆದ್ದರಿಂದ ಇಂದು ಸ್ವಲ್ಪ ನೀರು ಕೊಡುವುದು ಉತ್ತಮ.`
          : ' ಮುಂದಿನ 24 ಗಂಟೆಗಳಲ್ಲಿ ಸಾಕಷ್ಟು ಮಳೆ ನಿರೀಕ್ಷಿತವಿಲ್ಲದ ಕಾರಣ ಇಂದು ನೀರು ಕೊಡುವುದು ಸುರಕ್ಷಿತ.';
      } else {
        rainPriorityNote = r72 > 0
          ? ` Light or later forecast rain (${r72.toFixed(1)} mm over 72h) is too small or too late to protect dry roots before midday heat.`
          : ' No meaningful rainfall is expected in the next 24h, so watering today prevents root stress.';
      }
    }
    if ($currentLanguage === 'en') {
      const base = selectedField.plain_summary || selectedField.action_prompt || selectedField.summary_line || '';
      return rainPriorityNote && !base.includes('rainfall') && !base.includes('rain')
        ? `${base}${rainPriorityNote}`
        : base || rainPriorityNote.trim();
    }
    return `${selectedField.summary_line || ''}${rainPriorityNote}`.trim();
  });

  let lastWateringDaysAgo = $derived.by(() => {
    if (!lastWatering?.start_time) return null;
    const diffMs = Date.now() - new Date(lastWatering.start_time).getTime();
    return Math.max(0, Math.floor(diffMs / 86_400_000));
  });

  let filteredDecisions = $derived(
    activeFilter === 'all' ? decisions : decisions.filter((d) => resolveStatusCode(d) === activeFilter)
  );

  const filterOrder: FarmerStatusCode[] = [
    'irrigation_recommended',
    'check_before_watering',
    'sensor_needs_attention',
    'measurement_needed',
    'possible_excess_moisture',
    'no_watering_needed'
  ];

  const CHECK_FIRST_CODES = new Set<FarmerStatusCode>([
    'check_before_watering',
    'sensor_needs_attention',
    'measurement_needed'
  ]);

  let readyDecisions = $derived(decisions.filter((d) => !CHECK_FIRST_CODES.has(resolveStatusCode(d))));
  let checkFirstDecisions = $derived(decisions.filter((d) => CHECK_FIRST_CODES.has(resolveStatusCode(d))));

  let priorityChartSpec = $derived.by((): ChartSpec | null => {
    const plotted = decisions.filter((d) => d.reliable_for_decision !== false && d.fao56_net_mm != null);
    if (plotted.length === 0) return null;
    const shortName = (n: string) => (n.length > 18 ? n.replace(/\s*\([^)]*\)\s*$/, '').trim() : n);
    return {
      id: 'watering-priority-rain-chart',
      title: labels.chartTitle,
      subtitle: labels.chartSub,
      kind: 'bar',
      x_axis_labels: plotted.map((d) => shortName(d.field_name)),
      y_axis_unit: ' mm',
      series: [
        {
          name: labels.waterNeedSeries,
          type: 'bar',
          unit: ' mm',
          values: plotted.map((d) => Number((d.fao56_net_mm ?? 0).toFixed(1)))
        },
        {
          name: labels.rain24Series,
          type: 'line',
          unit: ' mm',
          dashed: true,
          values: plotted.map((d) => (d.has_coordinates ? Number((d.forecast_24h_rain_mm ?? 0).toFixed(1)) : null))
        }
      ]
    };
  });
</script>

<svelte:head>
  <title>{copy.navWatering} - Verdant</title>
</svelte:head>

<div class="space-y-6 v-settle" data-loaded={String(!loading)}>
  <!-- Top Bar -->
  <div class="flex items-center justify-between gap-3">
    <a href="/" class="inline-flex items-center gap-1.5 min-h-[40px] text-[14px] font-medium text-[var(--text-secondary)] hover:text-[var(--accent)]">
      <Icon name="arrow-left" size={16} />
      <span>{labels.back}</span>
    </a>

    <div class="flex items-center gap-2">
      <span class="font-mono text-[11.5px] font-semibold tracking-wider text-[var(--text-muted)]">
        {labels.badge}
      </span>
      <button type="button" onclick={() => loadGuidance(true)} disabled={loading} class="v-btn-secondary v-press min-h-[38px] px-3 text-[13px]">
        <Icon name="refresh-cw" size={14} />
        <span class="hidden sm:inline">{labels.updateAdvice}</span>
      </button>
    </div>
  </div>

  {#if error}
    <div role="alert" class="rounded-lg border border-[color-mix(in_srgb,var(--status-danger-text)_30%,transparent)] bg-[var(--status-danger-bg)] p-4 text-[14px] text-[var(--status-danger-text)] flex items-center justify-between gap-2">
      <span>{error}</span>
      <button type="button" onclick={() => loadGuidance(false)} class="v-btn-secondary min-h-[40px] px-3.5 text-[13px]">{copy.retryLabel}</button>
    </div>
  {/if}

  {#if decisions.length > 0 && selectedField}
    <!-- Scrollable Field Selector Pills -->
    <div class="flex items-center gap-2 overflow-x-auto pb-1 no-scrollbar" role="tablist" aria-label="Select field">
      {#each decisions as d}
        {@const missing = d.current_moisture == null || d.data_freshness === 'missing'}
        <button
          type="button"
          role="tab"
          aria-selected={d.field_id === selectedField.field_id}
          onclick={() => selectField(d.field_id)}
          class="v-press shrink-0 min-h-[42px] px-4 rounded-lg border text-[13.5px] font-medium cursor-pointer transition-colors {d.field_id === selectedField.field_id
            ? 'bg-[var(--accent)] text-[var(--accent-fg)] border-[var(--accent)]'
            : 'bg-[var(--bg-card)] text-[var(--text-secondary)] border-[var(--border-hairline)] hover:border-[var(--border-strong)]'}"
        >
          {d.field_name}{#if missing} ({labels.noDataTag}){/if}
        </button>
      {/each}
    </div>

    <!-- Focused Verdict Card (Mockup 05 Centerpiece) -->
    <section class="v-card p-5 sm:p-6 space-y-5">
      <div class="flex items-center justify-between gap-3">
        <div class="flex items-center gap-2.5 min-w-0">
          <div class="w-9 h-9 rounded-lg border {selectedEmblem.bgClass} {selectedEmblem.borderClass} {selectedEmblem.textClass} flex items-center justify-center shrink-0">
            <span class="font-editorial text-[16px] font-semibold leading-none">{selectedEmblem.shortCode}</span>
          </div>
          <span class="text-[13px] font-medium text-[var(--text-secondary)] truncate">
            {selectedField.field_name} · {selectedField.crop_type}
          </span>
        </div>

        <a href={`/fields/${selectedField.field_id}`} class="text-[13px] font-medium text-[var(--accent)] hover:underline shrink-0">
          {labels.openFieldLink} →
        </a>
      </div>

      <h1 class="font-editorial text-[26px] sm:text-[32px] font-medium tracking-[-0.02em] text-[var(--text-primary)] leading-[1.15]">
        {verdictHeadline}
      </h1>

      {#if verdictReason}
        <p class="text-[15px] text-[var(--text-secondary)] leading-relaxed">
          {verdictReason}
        </p>
      {/if}

      <!-- Evidence 3-Row Table -->
      <div class="rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-raised)] divide-y divide-[var(--border-hairline)]">
        <div class="p-4 flex items-center justify-between gap-3">
          <div>
            <p class="text-[14.5px] font-medium text-[var(--text-primary)]">{labels.soilMoistureRow}</p>
            <p class="text-[12.5px] text-[var(--text-secondary)] mt-0.5">
              {selectedProv?.badgeLabel}{#if selectedProv?.ageLabel && selectedProv.kind !== 'stale'} · {selectedProv.ageLabel}{/if}
            </p>
          </div>
          <span class="font-mono text-[18px] font-semibold tabular-nums {selectedProv?.toneClass || 'text-[var(--text-primary)]'}">
            {selectedProv?.displayValue || '—'}
          </span>
        </div>

        <div class="p-4 flex items-center justify-between gap-3">
          <div>
            <p class="text-[14.5px] font-medium text-[var(--text-primary)]">{labels.rain48Row}</p>
            <p class="text-[12.5px] text-[var(--text-secondary)] mt-0.5">
              {selectedField.has_coordinates
                ? `${(selectedField.forecast_24h_rain_mm ?? 0).toFixed(1)} mm (24h) · ${(selectedField.forecast_72h_rain_mm ?? 0).toFixed(1)} mm (72h)`
                : copy.noWeatherLocation}
            </p>
          </div>
          <span class="font-mono text-[18px] font-semibold tabular-nums text-[var(--text-primary)]">
            {selectedField.has_coordinates ? `${(selectedField.forecast_24h_rain_mm ?? 0).toFixed(1)} mm` : '—'}
          </span>
        </div>

        <div class="p-4 flex items-center justify-between gap-3">
          <div>
            <p class="text-[14.5px] font-medium text-[var(--text-primary)]">{labels.lastWaterRow}</p>
            <p class="text-[12.5px] text-[var(--text-secondary)] mt-0.5">
              {#if lastWatering}
                {new Date(lastWatering.start_time).toLocaleDateString([], { day: 'numeric', month: 'short' })}
                {#if lastWatering.application_method} · {lastWatering.application_method}{/if}
                {#if lastWatering.water_volume_litres} · {formatLitresCompact(lastWatering.water_volume_litres)}{/if}
              {:else}
                {labels.noWateringYet}
              {/if}
            </p>
          </div>
          <span class="font-mono text-[12px] font-semibold text-[var(--text-secondary)] tabular-nums shrink-0">
            {lastWateringDaysAgo != null ? labels.daysAgo(lastWateringDaysAgo) : '—'}
          </span>
        </div>
      </div>

      <div class="flex flex-wrap gap-2.5">
        {#if selectedCode === 'measurement_needed' || selectedCode === 'sensor_needs_attention'}
          <a href={`/readings?field=${selectedField.field_id}`} class="v-btn-primary v-press min-h-[46px] px-4 text-[14px]">
            <Icon name="plus" size={16} />
            <span>{labels.recordSoilFirst}</span>
          </a>
        {/if}
        <button
          type="button"
          onclick={() => openAssistant(labels.askPrompt(selectedField?.field_name || ''))}
          class="v-btn-secondary v-press min-h-[46px] px-4 text-[14px]"
        >
          <Icon name="message-square" size={16} />
          <span>{labels.askAboutBtn}</span>
        </button>
      </div>
    </section>

    <!-- Tactile "After you water" Action Card -->
    <section class="rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-raised)] p-5 space-y-3.5">
      <h2 class="text-[16px] font-semibold text-[var(--text-primary)]">{labels.afterWaterTitle}</h2>
      <p class="text-[14px] text-[var(--text-secondary)] leading-relaxed">
        {labels.afterWaterBody(selectedField.field_name)}
      </p>

      {#if logError}
        <p class="text-[13.5px] text-[var(--status-danger-text)]">{logError}</p>
      {/if}
      {#if logSuccess}
        <p class="text-[13.5px] text-[var(--status-ok-text)] font-medium">{logSuccess}</p>
      {/if}

      <button
        type="button"
        disabled={loggingWater}
        onclick={recordWateringDone}
        class="v-btn-primary v-press w-full min-h-[50px] text-[15px]"
      >
        <Icon name="check" size={17} />
        <span>{loggingWater ? labels.recordingWater : labels.recordWaterDone}</span>
      </button>
    </section>
  {/if}

  {#if overview}
    <!-- Chart + Status Filters across Farm -->
    {#if priorityChartSpec}
      <section class="v-card p-4 sm:p-5 space-y-2">
        <div class="flex flex-wrap items-baseline justify-between gap-2">
          <div>
            <h2 class="text-[16px] font-semibold tracking-[-0.015em] text-[var(--text-primary)]">{labels.chartTitle}</h2>
            <p class="text-[13px] text-[var(--text-secondary)] mt-0.5">{labels.chartSub}</p>
          </div>
          <span class="font-mono text-[12px] tabular-nums text-[var(--text-muted)]">
            {readyDecisions.length}/{decisions.length}
          </span>
        </div>
        <Chart spec={priorityChartSpec} height={220} embedded={true} />
      </section>
    {:else if decisions.length > 0}
      <section class="v-card p-4 sm:p-5 flex flex-wrap items-center justify-between gap-3 bg-[var(--bg-raised)]">
        <div class="space-y-1 max-w-2xl">
          <h2 class="text-[15px] font-semibold text-[var(--text-primary)]">{labels.pausedTitle}</h2>
          <p class="text-[13.5px] text-[var(--text-secondary)] leading-relaxed">{labels.pausedBody}</p>
        </div>
        <a href="/readings" class="v-btn-primary v-press min-h-[46px] px-4 text-[14px] shrink-0">
          {copy.recordReadingCta}
        </a>
      </section>
    {/if}

    <div class="flex flex-wrap items-center gap-2">
      <button
        type="button"
        onclick={() => (activeFilter = 'all')}
        class="v-press min-h-[40px] px-3.5 py-1.5 rounded-full border text-[13px] font-medium cursor-pointer {activeFilter === 'all'
          ? 'bg-[var(--accent)] text-[var(--accent-fg)] border-[var(--accent)]'
          : 'bg-[var(--bg-card)] text-[var(--text-secondary)] border-[var(--border-hairline)]'}"
      >
        {labels.allLabel} ({decisions.length})
      </button>
      {#each filterOrder as code}
        {@const count = decisions.filter((d) => resolveStatusCode(d) === code).length}
        {#if count > 0}
          <button
            type="button"
            onclick={() => (activeFilter = code)}
            class="v-press min-h-[40px] px-3.5 py-1.5 rounded-full border text-[13px] font-medium cursor-pointer {activeFilter === code
              ? 'bg-[var(--accent)] text-[var(--accent-fg)] border-[var(--accent)]'
              : 'bg-[var(--bg-card)] text-[var(--text-secondary)] border-[var(--border-hairline)]'}"
          >
            {labels.chips[code]} ({count})
          </button>
        {/if}
      {/each}
    </div>
  {/if}

  {#if loading}
    <div class="space-y-4">
      {#each [1, 2, 3] as _}
        <div class="v-card h-44 bg-[var(--bg-raised)]"></div>
      {/each}
    </div>
  {:else}
    {#if activeFilter === 'all'}
      {#if readyDecisions.length > 0}
        <section class="space-y-3">
          <h2 class="text-[16px] font-semibold text-[var(--text-primary)]">{labels.actionGroupTitle} ({readyDecisions.length})</h2>
          <div class="grid grid-cols-1 md:grid-cols-2 gap-4">
            {#each readyDecisions as decision (decision.field_id)}
              <FieldOverviewCard {decision} />
            {/each}
          </div>
        </section>
      {/if}

      {#if checkFirstDecisions.length > 0}
        <section class="space-y-3">
          <div>
            <h2 class="text-[16px] font-semibold text-[var(--text-primary)]">{labels.checkFirstTitle} ({checkFirstDecisions.length})</h2>
            <p class="text-[13px] text-[var(--text-secondary)] mt-0.5">{labels.checkFirstSub}</p>
          </div>
          <div class="grid grid-cols-1 md:grid-cols-2 gap-4">
            {#each checkFirstDecisions as decision (decision.field_id)}
              <FieldOverviewCard {decision} />
            {/each}
          </div>
        </section>
      {/if}
    {:else}
      <div class="grid grid-cols-1 md:grid-cols-2 gap-4">
        {#each filteredDecisions as decision (decision.field_id)}
          <FieldOverviewCard {decision} />
        {/each}
      </div>
    {/if}

    {#if selectedDecision}
      <IrrigationIntelligenceCard decision={selectedDecision} />
    {/if}

    <div class="space-y-3 pt-2">
      <div>
        <h2 class="text-[16px] font-semibold text-[var(--text-primary)]">{labels.scheduleTitle}</h2>
        <p class="text-[13px] text-[var(--text-secondary)] mt-0.5">{labels.scheduleNote}</p>
      </div>
      <IrrigationScheduleList
        entries={todaySchedule?.entries || []}
        onChanged={() => loadGuidance(false)}
      />
    </div>
  {/if}
</div>
