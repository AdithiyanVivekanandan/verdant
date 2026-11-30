<script lang="ts">
  import { onMount } from 'svelte';
  import Icon from '$lib/components/Icon.svelte';
  import MoistureEChart, { type MoisturePoint } from '$lib/components/MoistureEChart.svelte';
  import { api, ApiError } from '$lib/api';
  import { queueOfflineMutation } from '$lib/offlineQueue';
  import { currentLanguage } from '$lib/i18n';
  import { pt, formatTimeAgoIso } from '$lib/plainLanguage';
  import type { FarmDecisionOverview, FieldDecision, Reading } from '$lib/types';

  type CheckMethod = 'hand_probe' | 'soil_feel' | 'sensor_check';

  let loading = $state(true);
  let readingsLoading = $state(false);
  let error = $state('');
  let decisions = $state<FieldDecision[]>([]);
  let readings = $state<Reading[]>([]);
  let selectedFieldId = $state<'all' | number>('all');

  // Tactile Record Moisture Form
  let newFieldId = $state<number>(0);
  let newMoisture = $state<string>('24');
  let checkMethod = $state<CheckMethod>('hand_probe');
  let newTemp = $state('');
  let newNote = $state('');
  let saving = $state(false);
  let saveError = $state('');
  let saveMessage = $state('');
  let showHistory = $state(true);

  let copy = $derived(pt($currentLanguage));

  let ui = $derived.by(() => {
    if ($currentLanguage === 'hi') {
      return {
        backLabel: 'वापस',
        savesBadge: 'खेत रिकॉर्ड सहेजें',
        heading: 'मिट्टी कितनी नम है?',
        sub: 'प्रोब, मिट्टी छूकर जांच या सेंसर से नमी दर्ज करें',
        fieldLabel: 'खेत',
        feelLabel: 'मिट्टी पहचान गाइड (टैप करके चुनें):',
        feelDry: 'भुरभुरी ~18%',
        feelHold: 'गोला बने ~30%',
        feelMuddy: 'गीली/कीचड़ ~44%',
        methodLabel: 'आपने जाँच कैसे की?',
        methodProbe: 'हैंड प्रोब',
        methodFeel: 'मिट्टी छूकर',
        methodSensor: 'सेंसर जाँच',
        tempLabel: 'मिट्टी तापमान (°C, वैकल्पिक)',
        noteLabel: 'संक्षिप्त टिप्पणी (वैकल्पिक)',
        notePlaceholder: 'जैसे: उत्तरी मेड़ के पास जाँच की',
        saveBtn: 'मिट्टी नमी सहेजें',
        savingBtn: 'सहेजा जा रहा है...',
        savedOk: 'मिट्टी नमी सहेजी गई और सलाह अपडेट हुई।',
        historyTitle: 'हाल के दर्ज माप',
        trendTitle: 'मिट्टी नमी रुझान',
        allFields: 'सभी खेत',
        noReadings: 'इस खेत के लिए अभी कोई रीडिंग दर्ज नहीं है। ऊपर से पहली रीडिंग सहेजें।',
        manualSource: 'हाथ/प्रोब जाँच'
      };
    }
    if ($currentLanguage === 'kn') {
      return {
        backLabel: 'ಹಿಂದೆ',
        savesBadge: 'ಹೊಲದ ದಾಖಲೆ ಉಳಿಸಿ',
        heading: 'ಮಣ್ಣು ಎಷ್ಟು ತೇವವಾಗಿದೆ?',
        sub: 'ಪ್ರೋಬ್, ಮಣ್ಣು ಮುಟ್ಟಿ ನೋಡುವುದು ಅಥವಾ ಸೆನ್ಸರ್ ಮೂಲಕ ದಾಖಲಿಸಿ',
        fieldLabel: 'ಹೊಲ',
        feelLabel: 'ಮಣ್ಣಿನ ಅನುಭವ ಮಾರ್ಗದರ್ಶಿ (ಟ್ಯಾಪ್ ಮಾಡಿ):',
        feelDry: 'ಪುಡಿಪುಡಿ ~18%',
        feelHold: 'ಉಂಡೆ ಕಟ್ಟುವ ~30%',
        feelMuddy: 'ಕೆಸರು ~44%',
        methodLabel: 'ನೀವು ಹೇಗೆ ಪರಿಶೀಲಿಸಿದಿರಿ?',
        methodProbe: 'ಹ್ಯಾಂಡ್ ಪ್ರೋಬ್',
        methodFeel: 'ಮಣ್ಣು ಮುಟ್ಟಿ',
        methodSensor: 'ಸೆನ್ಸರ್ ಪರಿಶೀಲನೆ',
        tempLabel: 'ಮಣ್ಣಿನ ಉಷ್ಣತೆ (°C, ಐಚ್ಛಿಕ)',
        noteLabel: 'ಸಣ್ಣ ಟಿಪ್ಪಣಿ (ಐಚ್ಛಿಕ)',
        notePlaceholder: 'ಉದಾ: ಉತ್ತರ ಬದು ಹತ್ತಿರ ಪರಿಶೀಲಿಸಲಾಗಿದೆ',
        saveBtn: 'ತೇವಾಂಶ ಅಳತೆ ಉಳಿಸಿ',
        savingBtn: 'ಉಳಿಸಲಾಗುತ್ತಿದೆ...',
        savedOk: 'ಮಣ್ಣಿನ ತೇವಾಂಶ ಉಳಿಸಲಾಗಿದೆ ಮತ್ತು ಸಲಹೆ ನವೀಕರಿಸಲಾಗಿದೆ.',
        historyTitle: 'ಇತ್ತೀಚಿನ ದಾಖಲಾದ ಅಳತೆಗಳು',
        trendTitle: 'ಮಣ್ಣಿನ ತೇವಾಂಶ ಪ್ರವೃತ್ತಿ',
        allFields: 'ಎಲ್ಲಾ ಹೊಲಗಳು',
        noReadings: 'ಈ ಹೊಲಕ್ಕೆ ಇನ್ನೂ ಯಾವುದೇ ಅಳತೆ ದಾಖಲಾಗಿಲ್ಲ. ಮೇಲೆ ಮೊದಲ ಅಳತೆಯನ್ನು ಸೇರಿಸಿ.',
        manualSource: 'ಕೈಯಾರೆ ತಪಾಸಣೆ'
      };
    }
    return {
      backLabel: 'Back',
      savesBadge: 'SOIL CHECKLOG',
      heading: 'How moist is the soil?',
      sub: 'Step using -5% / +5%, tap the feel guide, or type an exact reading',
      fieldLabel: 'Field',
      feelLabel: 'Soil feel guide:',
      feelDry: 'Crumbly ~18%',
      feelHold: 'Holds shape ~30%',
      feelMuddy: 'Muddy ~44%',
      methodLabel: 'How did you check?',
      methodProbe: 'Hand probe',
      methodFeel: 'Soil feel',
      methodSensor: 'Sensor check',
      tempLabel: 'Soil temp (°C, optional)',
      noteLabel: 'Optional note',
      notePlaceholder: 'e.g. Checked near north bund after breeze',
      saveBtn: 'Save moisture reading',
      savingBtn: 'Saving reading...',
      savedOk: 'Soil moisture reading saved and advice updated.',
      historyTitle: 'Saved checks',
      trendTitle: 'Soil moisture trend',
      allFields: 'All fields',
      noReadings: 'No soil moisture readings recorded for this field yet. Use the form above to add your first reading.',
      manualSource: 'Manual check'
    };
  });

  function stepMoisture(delta: number) {
    const current = Number(newMoisture);
    const base = Number.isNaN(current) ? 24 : current;
    const next = Math.max(0, Math.min(100, Math.round((base + delta) * 10) / 10));
    newMoisture = String(next);
  }

  function applyFeelPreset(val: number) {
    newMoisture = String(val);
    checkMethod = 'soil_feel';
  }

  async function loadReadings(fieldFilter: 'all' | number) {
    readingsLoading = true;
    error = '';
    try {
      const qs = fieldFilter === 'all' ? 'limit=100' : `field_id=${fieldFilter}&limit=100`;
      const res = await api.get<Reading[]>(`/api/v1/sensors/?${qs}`);
      readings = Array.isArray(res) ? res : [];
    } catch (err: any) {
      error = err instanceof ApiError ? err.message : copy.errorNetworkRetry;
    } finally {
      readingsLoading = false;
    }
  }

  onMount(async () => {
    loading = true;
    try {
      const paramField =
        typeof window !== 'undefined' ? Number(new URLSearchParams(window.location.search).get('field')) : 0;

      const overview = await api.get<FarmDecisionOverview>('/api/v1/decision/farm');
      decisions = overview?.decisions || [];
      if (decisions.length > 0) {
        const hasParam = paramField && decisions.some((d) => d.field_id === paramField);
        if (hasParam) {
          newFieldId = paramField;
          selectedFieldId = paramField;
        } else {
          newFieldId = decisions[0].field_id;
          const firstWithData = decisions.find((d) => (d.recent_readings?.length || 0) > 0) || decisions[0];
          selectedFieldId = firstWithData.field_id;
        }
        const chosen = decisions.find((d) => d.field_id === newFieldId);
        if (chosen?.current_moisture != null) {
          newMoisture = String(Math.round(chosen.current_moisture));
        }
        await loadReadings(selectedFieldId);
      } else {
        await loadReadings('all');
      }
    } catch (err: any) {
      error = err instanceof ApiError ? err.message : copy.errorNetworkRetry;
    } finally {
      loading = false;
    }
  });

  async function handleFilterChange(val: string) {
    selectedFieldId = val === 'all' ? 'all' : Number(val);
    if (selectedFieldId !== 'all') newFieldId = selectedFieldId;
    await loadReadings(selectedFieldId);
  }

  function handleFormFieldChange(val: number) {
    newFieldId = val;
    selectedFieldId = val;
    const chosen = decisions.find((d) => d.field_id === val);
    if (chosen?.current_moisture != null) {
      newMoisture = String(Math.round(chosen.current_moisture));
    }
    loadReadings(val);
  }

  async function submitReading(e: Event) {
    e.preventDefault();
    saveError = '';
    saveMessage = '';
    const m = Number(newMoisture);
    if (!newFieldId) {
      saveError = copy.validationFieldRequired;
      return;
    }
    if (Number.isNaN(m) || m < 0 || m > 100) {
      saveError = copy.validationMoistureRange;
      return;
    }
    saving = true;
    const payload = {
      field_id: newFieldId,
      moisture_percentage: m,
      soil_temperature: newTemp.trim() ? Number(newTemp) : null,
      source: 'manual',
      notes: newNote.trim() ? `[${checkMethod}] ${newNote.trim()}` : `[${checkMethod}]`
    };
    try {
      await api.post('/api/v1/sensors/', payload);
      newTemp = '';
      newNote = '';
      saveMessage = ui.savedOk;
      selectedFieldId = newFieldId;
      await loadReadings(selectedFieldId);
      const overview = await api.get<FarmDecisionOverview>('/api/v1/decision/farm').catch(() => null);
      if (overview?.decisions) decisions = overview.decisions;
    } catch (err: any) {
      const isNetworkOffline = typeof navigator !== 'undefined' && !navigator.onLine || (err instanceof ApiError && (err.status === 0 || err.status >= 502));
      if (isNetworkOffline) {
        await queueOfflineMutation({ kind: 'soil_reading', endpoint: '/api/v1/sensors/', method: 'POST', payload });
        saveMessage = copy.offlineBannerTitle;
      } else {
        saveError = err instanceof ApiError ? err.message : copy.errorNetworkRetry;
      }
    } finally {
      saving = false;
    }
  }

  let activeField = $derived(
    selectedFieldId === 'all' ? null : decisions.find((d) => d.field_id === selectedFieldId) || null
  );

  let chartPoints = $derived.by((): MoisturePoint[] => {
    const filtered =
      selectedFieldId === 'all' ? readings : readings.filter((r) => r.field_id === selectedFieldId);
    const sorted = [...filtered].sort(
      (a, b) => new Date(a.recorded_at).getTime() - new Date(b.recorded_at).getTime()
    );
    return sorted.map((r) => ({
      time: new Date(r.recorded_at).toLocaleDateString([], { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' }),
      moisture: r.moisture_percentage,
      source: r.source
    }));
  });
</script>

<svelte:head>
  <title>{copy.navRecord} - Verdant</title>
</svelte:head>

<div class="space-y-6 v-settle" data-loaded={String(!loading && !readingsLoading)}>
  <!-- Top nav bar -->
  <div class="flex items-center justify-between gap-3">
    <a href={newFieldId ? `/fields/${newFieldId}` : '/fields'} class="inline-flex items-center gap-1.5 min-h-[40px] text-[14px] font-medium text-[var(--text-secondary)] hover:text-[var(--accent)]">
      <Icon name="arrow-left" size={16} />
      <span>{ui.backLabel}</span>
    </a>
    <span class="font-mono text-[11.5px] font-semibold tracking-wider text-[var(--text-muted)]">
      {ui.savesBadge}
    </span>
  </div>

  <!-- Tactile Moisture Entry Card -->
  <form onsubmit={submitReading} class="v-card p-5 sm:p-6 space-y-5 max-w-2xl">
    <div>
      <h1 class="font-editorial text-[26px] sm:text-[32px] font-medium tracking-[-0.02em] text-[var(--text-primary)] leading-tight">
        {ui.heading}
      </h1>
      <p class="text-[14px] text-[var(--text-secondary)] mt-1">{ui.sub}</p>
    </div>

    <div>
      <label for="r-field" class="block text-[13px] font-medium text-[var(--text-secondary)] mb-1.5">{ui.fieldLabel}</label>
      <select
        id="r-field"
        value={newFieldId}
        onchange={(e) => handleFormFieldChange(Number((e.target as HTMLSelectElement).value))}
        class="v-input min-h-[48px] text-[15px]"
      >
        {#each decisions as d}
          <option value={d.field_id}>
            {d.field_name} · {d.crop_type} ({d.area_acres} ac)
          </option>
        {/each}
      </select>
    </div>

    <!-- Centered Big Readout + Steppers + Feel Guide -->
    <div class="rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-raised)] p-4 sm:p-5 space-y-4">
      <div class="flex items-baseline justify-center gap-1.5">
        <input
          id="r-moisture"
          type="number"
          step="0.1"
          min="0"
          max="100"
          required
          bind:value={newMoisture}
          aria-label="Soil moisture percentage"
          class="w-28 text-center bg-transparent border-b-2 border-[var(--border-strong)] focus:border-[var(--accent)] focus:outline-none font-editorial text-[46px] font-medium tabular-nums text-[var(--text-primary)] py-0.5"
        />
        <span class="text-[22px] font-medium text-[var(--text-secondary)]">%</span>
      </div>

      <div class="grid grid-cols-4 gap-2" role="group" aria-label="Quick moisture adjustments">
        <button type="button" onclick={() => stepMoisture(-5)} class="v-btn-secondary v-press min-h-[48px] font-mono text-[14.5px] font-semibold">-5%</button>
        <button type="button" onclick={() => stepMoisture(-1)} class="v-btn-secondary v-press min-h-[48px] font-mono text-[14.5px] font-semibold">-1%</button>
        <button type="button" onclick={() => stepMoisture(1)} class="v-btn-secondary v-press min-h-[48px] font-mono text-[14.5px] font-semibold">+1%</button>
        <button type="button" onclick={() => stepMoisture(5)} class="v-btn-secondary v-press min-h-[48px] font-mono text-[14.5px] font-semibold">+5%</button>
      </div>

      <div class="space-y-1.5 text-center">
        <p class="text-[12.5px] text-[var(--text-secondary)]">{ui.feelLabel}</p>
        <div class="flex flex-wrap justify-center gap-2">
          <button
            type="button"
            onclick={() => applyFeelPreset(18)}
            class="v-press min-h-[38px] px-3 rounded-full border text-[12.5px] font-medium cursor-pointer {Number(newMoisture) === 18
              ? 'bg-[var(--status-ok-bg)] border-[var(--accent)] text-[var(--accent)]'
              : 'bg-[var(--bg-card)] border-[var(--border-hairline)] text-[var(--text-secondary)] hover:border-[var(--border-strong)]'}"
          >
            {ui.feelDry}
          </button>
          <button
            type="button"
            onclick={() => applyFeelPreset(30)}
            class="v-press min-h-[38px] px-3 rounded-full border text-[12.5px] font-medium cursor-pointer {Number(newMoisture) === 30
              ? 'bg-[var(--status-ok-bg)] border-[var(--accent)] text-[var(--accent)]'
              : 'bg-[var(--bg-card)] border-[var(--border-hairline)] text-[var(--text-secondary)] hover:border-[var(--border-strong)]'}"
          >
            {ui.feelHold}
          </button>
          <button
            type="button"
            onclick={() => applyFeelPreset(44)}
            class="v-press min-h-[38px] px-3 rounded-full border text-[12.5px] font-medium cursor-pointer {Number(newMoisture) === 44
              ? 'bg-[var(--status-ok-bg)] border-[var(--accent)] text-[var(--accent)]'
              : 'bg-[var(--bg-card)] border-[var(--border-hairline)] text-[var(--text-secondary)] hover:border-[var(--border-strong)]'}"
          >
            {ui.feelMuddy}
          </button>
        </div>
      </div>
    </div>

    <!-- How did you check? -->
    <div class="space-y-2">
      <p class="text-[13.5px] font-medium text-[var(--text-secondary)]">{ui.methodLabel}</p>
      <div class="grid grid-cols-3 gap-2">
        <button
          type="button"
          onclick={() => (checkMethod = 'hand_probe')}
          class="v-press min-h-[46px] px-2.5 rounded-lg border text-[13.5px] font-medium cursor-pointer transition-colors {checkMethod === 'hand_probe'
            ? 'bg-[var(--status-ok-bg)] border-[var(--accent)] text-[var(--accent)] font-semibold'
            : 'bg-[var(--bg-card)] border-[var(--border-hairline)] text-[var(--text-secondary)]'}"
        >
          {ui.methodProbe}
        </button>
        <button
          type="button"
          onclick={() => (checkMethod = 'soil_feel')}
          class="v-press min-h-[46px] px-2.5 rounded-lg border text-[13.5px] font-medium cursor-pointer transition-colors {checkMethod === 'soil_feel'
            ? 'bg-[var(--status-ok-bg)] border-[var(--accent)] text-[var(--accent)] font-semibold'
            : 'bg-[var(--bg-card)] border-[var(--border-hairline)] text-[var(--text-secondary)]'}"
        >
          {ui.methodFeel}
        </button>
        <button
          type="button"
          onclick={() => (checkMethod = 'sensor_check')}
          class="v-press min-h-[46px] px-2.5 rounded-lg border text-[13.5px] font-medium cursor-pointer transition-colors {checkMethod === 'sensor_check'
            ? 'bg-[var(--status-ok-bg)] border-[var(--accent)] text-[var(--accent)] font-semibold'
            : 'bg-[var(--bg-card)] border-[var(--border-hairline)] text-[var(--text-secondary)]'}"
        >
          {ui.methodSensor}
        </button>
      </div>
    </div>

    <!-- Optional Temperature + Note -->
    <div class="grid grid-cols-1 sm:grid-cols-2 gap-3">
      <div>
        <label for="r-temp" class="block text-[13px] font-medium text-[var(--text-secondary)] mb-1">{ui.tempLabel}</label>
        <input id="r-temp" type="number" step="0.1" bind:value={newTemp} placeholder="26.0" class="v-input min-h-[46px]" />
      </div>
      <div>
        <label for="r-note" class="block text-[13px] font-medium text-[var(--text-secondary)] mb-1">{ui.noteLabel}</label>
        <input id="r-note" type="text" bind:value={newNote} placeholder={ui.notePlaceholder} class="v-input min-h-[46px]" />
      </div>
    </div>

    {#if saveError}
      <p class="text-[14px] text-[var(--status-danger-text)]">{saveError}</p>
    {/if}
    {#if saveMessage}
      <p class="text-[14px] text-[var(--status-ok-text)] font-medium">{saveMessage}</p>
    {/if}

    <button type="submit" disabled={saving || decisions.length === 0} class="v-btn-primary v-press w-full min-h-[50px] text-[15px]">
      <Icon name="check" size={17} />
      <span>{saving ? ui.savingBtn : ui.saveBtn}</span>
    </button>
  </form>

  {#if error}
    <div role="alert" class="rounded-lg border border-[color-mix(in_srgb,var(--status-danger-text)_30%,transparent)] bg-[var(--status-danger-bg)] p-4 text-[14px] text-[var(--status-danger-text)]">
      {error}
    </div>
  {/if}

  <!-- Collapsible Soil Moisture Trend & History -->
  <section class="space-y-4 pt-2 border-t border-[var(--border-hairline)]">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <button
        type="button"
        onclick={() => (showHistory = !showHistory)}
        class="inline-flex items-center gap-2 text-[15px] font-semibold text-[var(--text-primary)] cursor-pointer"
        aria-expanded={showHistory}
      >
        <span>{ui.historyTitle} ({readings.length})</span>
        <Icon name={showHistory ? 'chevron-up' : 'chevron-down'} size={16} />
      </button>

      <select
        value={String(selectedFieldId)}
        onchange={(e) => handleFilterChange((e.target as HTMLSelectElement).value)}
        class="v-input w-full sm:w-auto min-w-[190px] min-h-[42px] text-[13.5px]"
        aria-label="Filter readings by field"
      >
        <option value="all">{ui.allFields}</option>
        {#each decisions as d}
          <option value={String(d.field_id)}>{d.field_name}</option>
        {/each}
      </select>
    </div>

    {#if showHistory}
      {#if chartPoints.length > 0}
        <MoistureEChart
          title={activeField ? `${activeField.field_name} · ${ui.trendTitle}` : ui.trendTitle}
          subtitle={activeField && activeField.threshold_low != null && activeField.threshold_high != null
            ? `${activeField.crop_type} · ${Math.round(activeField.threshold_low)}–${Math.round(activeField.threshold_high)}%`
            : `${readings.length} saved checks`}
          readings={chartPoints}
          predicted24h={activeField?.predicted_moisture_24h ?? null}
          fc={activeField?.field_capacity ?? null}
          madp={activeField?.threshold_low ?? null}
          thresholdHigh={activeField?.threshold_high ?? null}
          pwp={activeField?.wilting_point ?? null}
          freshnessLabel={activeField?.data_quality_label || activeField?.data_freshness || ''}
        />
      {/if}

      <div class="v-card overflow-hidden">
        {#if readings.length === 0 && !loading && !readingsLoading}
          <div class="p-8 text-center text-[14px] text-[var(--text-secondary)]">
            {ui.noReadings}
          </div>
        {:else}
          <div class="md:hidden divide-y divide-[var(--border-hairline)]">
            {#each readings as r}
              <div class="p-4 flex items-center justify-between gap-3">
                <div class="min-w-0">
                  <a href={`/fields/${r.field_id}`} class="text-[14.5px] font-semibold text-[var(--text-primary)] hover:text-[var(--accent)] truncate block">
                    {r.field_name || `Field ${r.field_id}`}
                  </a>
                  <p class="text-[13px] text-[var(--text-secondary)] mt-0.5">
                    {formatTimeAgoIso(r.recorded_at, $currentLanguage)} · {r.sensor_identifier || ui.manualSource}
                  </p>
                </div>
                <div class="text-right shrink-0">
                  <span class="font-mono text-[17px] font-semibold tabular-nums text-[var(--text-primary)] block">
                    {r.moisture_percentage.toFixed(1)}%
                  </span>
                  {#if r.soil_temperature != null}
                    <span class="font-mono text-[12.5px] text-[var(--text-muted)]">{r.soil_temperature.toFixed(1)}°C</span>
                  {/if}
                </div>
              </div>
            {/each}
          </div>

          <div class="hidden md:block overflow-x-auto">
            <table class="w-full text-left border-collapse text-[13.5px]">
              <thead>
                <tr class="border-b border-[var(--border-hairline)] bg-[var(--bg-raised)] text-[12px] font-medium text-[var(--text-secondary)]">
                  <th class="py-2.5 px-4">Recorded</th>
                  <th class="py-2.5 px-4">Field</th>
                  <th class="py-2.5 px-4">Source</th>
                  <th class="py-2.5 px-4 text-right">Moisture</th>
                  <th class="py-2.5 px-4 text-right">Soil temp</th>
                  <th class="py-2.5 px-4">Status</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-[var(--border-hairline)]">
                {#each readings as r}
                  <tr class="hover:bg-[var(--bg-raised)]/40">
                    <td class="py-2.5 px-4 text-[13px] text-[var(--text-secondary)]">
                      {new Date(r.recorded_at).toLocaleString()}
                    </td>
                    <td class="py-2.5 px-4 font-medium">
                      <a href={`/fields/${r.field_id}`} class="text-[var(--text-primary)] hover:text-[var(--accent)] hover:underline">
                        {r.field_name || `Field ${r.field_id}`}
                      </a>
                    </td>
                    <td class="py-2.5 px-4 font-mono text-[12.5px] text-[var(--text-muted)]">
                      {r.sensor_identifier || ui.manualSource}
                    </td>
                    <td class="py-2.5 px-4 text-right font-mono tabular-nums font-medium text-[var(--text-primary)]">
                      {r.moisture_percentage.toFixed(1)}%
                    </td>
                    <td class="py-2.5 px-4 text-right font-mono tabular-nums text-[var(--text-secondary)]">
                      {r.soil_temperature != null ? `${r.soil_temperature.toFixed(1)}°C` : '—'}
                    </td>
                    <td class="py-2.5 px-4">
                      <span class="px-2 py-0.5 rounded text-[12px] font-medium {r.validation_status === 'valid'
                        ? 'bg-[var(--status-ok-bg)] text-[var(--status-ok-text)]'
                        : 'bg-[var(--status-warn-bg)] text-[var(--status-warn-text)]'}">
                        {r.validation_status}
                      </span>
                    </td>
                  </tr>
                {/each}
              </tbody>
            </table>
          </div>
        {/if}
      </div>
    {/if}
  </section>
</div>
