<script lang="ts">
  import { page } from '$app/stores';
  import { goto } from '$app/navigation';
  import Icon from '$lib/components/Icon.svelte';
  import MoistureRangeBar from '$lib/components/MoistureRangeBar.svelte';
  import MoistureEChart, { type MoisturePoint } from '$lib/components/MoistureEChart.svelte';
  import FieldTerrain3D from '$lib/components/FieldTerrain3D.svelte';
  import CropPhotoDiagnosisCard from '$lib/components/CropPhotoDiagnosisCard.svelte';
  import IrrigationIntelligenceCard from '$lib/components/IrrigationIntelligenceCard.svelte';
  import { api, ApiError } from '$lib/api';
  import { currentLanguage } from '$lib/i18n';
  import { getCropEmblem, resolveMoistureProvenance } from '$lib/cropIdentity';
  import {
    pt,
    formatLitresCompact,
    getStatusMeta
  } from '$lib/plainLanguage';
  import { openAssistant } from '$lib/stores/assistant';
  import type {
    DecisionHistoryItem,
    Field,
    FieldDecision,
    IrrigationEvent,
    IrrigationEventList,
    Reading,
    Sensor,
    WeatherCurrent,
    WeatherForecast
  } from '$lib/types';

  const SENSOR_TYPES = ['Soil Moisture (Capacitive)', 'Soil Moisture + Temperature', 'Multi-parameter TDR Array'];

  const id = $derived(Number($page.params.id));

  let field = $state<Field | null>(null);
  let decision = $state<FieldDecision | null>(null);
  let decisionHistory = $state<DecisionHistoryItem[]>([]);
  let sensors = $state<Sensor[]>([]);
  let readings = $state<Reading[]>([]);
  let lastWatering = $state<IrrigationEvent | null>(null);
  let weather = $state<WeatherCurrent | null>(null);
  let forecast = $state<WeatherForecast | null>(null);
  let range = $state<'24h' | '7d' | '30d'>('7d');

  let showTechnical = $state(false);
  let loading = $state(true);
  let error = $state('');
  let deleteOpen = $state(false);
  let deleting = $state(false);
  let createdBanner = $state(false);

  // Add sensor form
  let sensorForm = $state({ sensor_identifier: '', sensor_type: SENSOR_TYPES[0], installation_date: '' });
  let sensorSaving = $state(false);
  let sensorMessage = $state('');
  let sensorError = $state('');

  // Quick manual reading form
  let readingMoisture = $state('');
  let readingTemp = $state('');
  let readingSaving = $state(false);
  let readingMessage = $state('');
  let readingError = $state('');

  // Phase 4 Soil Lab, Fertilizer Stoichiometry, Crop Lifecycle & Rotation Planner
  let showAgronomyPlanner = $state(false);
  let showPhotoDiagnosis = $state(false);
  let agronomyTab = $state<'soil' | 'fertilizer' | 'crops'>('soil');
  let soilAnalyses = $state<any[]>([]);
  let cropCycles = $state<any[]>([]);
  let fertPlan = $state<any | null>(null);
  let cropRecs = $state<any[]>([]);
  let agronomyLoading = $state(false);
  let agronomyErr = $state('');

  let soilForm = $state({ ph: '6.5', ec_ds_m: '0.8', n_kg_ha: '260', p_kg_ha: '18', k_kg_ha: '190', lab_source: '' });
  let compostTHa = $state('0');
  let cycleForm = $state({ crop_name: '', variety: '', season: 'Kharif', sowing_date: new Date().toISOString().slice(0, 10) });
  let recWater = $state<'low' | 'medium' | 'high'>('medium');
  let recSeason = $state('Kharif');

  let lastLoadedKey = '';
  let copy = $derived(pt($currentLanguage));

  let fieldLabels = $derived.by(() => {
    if ($currentLanguage === 'hi') {
      return {
        pageFallback: 'खेत का विवरण',
        createdBanner: 'खेत सहेजा गया। सिंचाई सलाह पाने के लिए नीचे पहली मिट्टी जाँच दर्ज करें।',
        backToFields: 'खेतों पर वापस जाएं',
        acresUnit: 'एकड़',
        editField: 'खेत बदलें',
        remove: 'हटाएं',
        whatHappened: 'मौजूदा स्थिति',
        rain24h: 'अगले 24 घंटे की बारिश',
        outlook24h: '24 घंटे नमी अनुमान',
        paused: 'रोका गया',
        faoNet: 'फसल पानी आवश्यकता (FAO-56)',
        grossVol: 'अनुमानित पानी मात्रा',
        cropEtc: 'दैनिक फसल उपयोग (ETc)',
        logged7d: '7 दिन में दिया पानी',
        confidence: 'भरोसा',
        historyHeading: 'दर्ज की गई नमी का इतिहास',
        savedPoints: 'सहेजे गए माप',
        humLabel: 'नमी',
        windLabel: 'हवा',
        rainLabel: 'बारिश',
        moistureInputLabel: 'मिट्टी की नमी (%)',
        tempInputLabel: 'मिट्टी तापमान (°C, वैकल्पिक)',
        tempPlaceholder: 'वैकल्पिक',
        saving: 'सहेजा जा रहा है...',
        saveCheck: 'जाँच सहेजें',
        savedReadingMsg: 'मिट्टी की जाँच सहेजी गई और सलाह अपडेट हो गई।',
        fieldSensorsTitle: 'खेत के सेंसर',
        noSensorsBody: 'अभी कोई सेंसर जुड़ा नहीं है। आप बाईं ओर से हाथ से जाँच लिख सकते हैं।',
        sensorIdLabel: 'सेंसर आईडी',
        sensorTypeLabel: 'सेंसर प्रकार',
        addingSensor: 'जोड़ा जा रहा है...',
        connectSensor: 'सेंसर जोड़ें',
        sensorConnectedMsg: 'सेंसर इस खेत से जुड़ गया।',
        removeModalTitle: 'क्या यह खेत हटा दें?',
        removeModalBodyPrefix: 'इससे यह खेत हमेशा के लिए हट जाएगा:',
        cancel: 'रद्द करें',
        removing: 'हटाया जा रहा है...',
        removeFieldBtn: 'खेत हटाएं',
        askFieldPrompt: (name: string) => `${name} के लिए आज मुझे क्या करना चाहिए?`
      };
    }
    if ($currentLanguage === 'kn') {
      return {
        pageFallback: 'ಹೊಲದ ವಿವರಗಳು',
        createdBanner: 'ಹೊಲವನ್ನು ಉಳಿಸಲಾಗಿದೆ. ನೀರಾವರಿ ಸಲಹೆ ಪಡೆಯಲು ಕೆಳಗೆ ಮೊದಲ ಮಣ್ಣಿನ ತೇವಾಂಶ ದಾಖಲಿಸಿ.',
        backToFields: 'ಹೊಲಗಳಿಗೆ ಹಿಂತಿರುಗಿ',
        acresUnit: 'ಎಕರೆ',
        editField: 'ಹೊಲ ಬದಲಿಸಿ',
        remove: 'ತೆಗೆದುಹಾಕಿ',
        whatHappened: 'ಪ್ರಸ್ತುತ ಸ್ಥಿತಿ',
        rain24h: 'ಮುಂದಿನ 24 ಗಂಟೆ ಮಳೆ',
        outlook24h: '24 ಗಂಟೆ ತೇವಾಂಶ ಅಂದಾಜು',
        paused: 'ತಡೆಹಿಡಿಯಲಾಗಿದೆ',
        faoNet: 'ನೀರಿನ ಲೆಕ್ಕಾಚಾರ (FAO-56)',
        grossVol: 'ಅಂದಾಜು ನೀರಿನ ಪ್ರಮಾಣ',
        cropEtc: 'ದೈನಂದಿನ ಬೆಳೆ ಬಳಕೆ (ETc)',
        logged7d: '7 ದಿನದ ದಾಖಲಾದ ನೀರು',
        confidence: 'ವಿಶ್ವಾಸಾರ್ಹತೆ',
        historyHeading: 'ದಾಖಲಾದ ತೇವಾಂಶ ಇತಿಹಾಸ',
        savedPoints: 'ದಾಖಲಾದ ಅಳತೆಗಳು',
        humLabel: 'ತೇವಾಂಶ',
        windLabel: 'ಗಾಳಿ',
        rainLabel: 'ಮಳೆ',
        moistureInputLabel: 'ಮಣ್ಣಿನ ತೇವಾಂಶ (%)',
        tempInputLabel: 'ಮಣ್ಣಿನ ಉಷ್ಣತೆ (°C, ಐಚ್ಛಿಕ)',
        tempPlaceholder: 'ಐಚ್ಛಿಕ',
        saving: 'ಉಳಿಸಲಾಗುತ್ತಿದೆ...',
        saveCheck: 'ಅಳತೆ ಉಳಿಸಿ',
        savedReadingMsg: 'ಮಣ್ಣಿನ ತಪಾಸಣೆ ಉಳಿಸಲಾಗಿದೆ ಮತ್ತು ಸಲಹೆ ನವೀಕರಿಸಲಾಗಿದೆ.',
        fieldSensorsTitle: 'ಹೊಲದ ಸೆನ್ಸರ್‌ಗಳು',
        noSensorsBody: 'ಇನ್ನೂ ಯಾವುದೇ ಸೆನ್ಸರ್ ಜೋಡಿಸಿಲ್ಲ. ಎಡಭಾಗದಿಂದ ನೀವೇ ಅಳತೆ ದಾಖಲಿಸಬಹುದು.',
        sensorIdLabel: 'ಸೆನ್ಸರ್ ಐಡಿ',
        sensorTypeLabel: 'ಸೆನ್ಸರ್ ಪ್ರಕಾರ',
        addingSensor: 'ಸೇರಿಸಲಾಗುತ್ತಿದೆ...',
        connectSensor: 'ಸೆನ್ಸರ್ ಜೋಡಿಸಿ',
        sensorConnectedMsg: 'ಈ ಹೊಲಕ್ಕೆ ಸೆನ್ಸರ್ ಜೋಡಿಸಲಾಗಿದೆ.',
        removeModalTitle: 'ಈ ಹೊಲವನ್ನು ತೆಗೆದುಹಾಕುವುದೇ?',
        removeModalBodyPrefix: 'ಇದು ಶಾಶ್ವತವಾಗಿ ತೆಗೆದುಹಾಕುತ್ತದೆ:',
        cancel: 'ರದ್ದುಮಾಡಿ',
        removing: 'ತೆಗೆಯಲಾಗುತ್ತಿದೆ...',
        removeFieldBtn: 'ಹೊಲ ತೆಗೆದುಹಾಕಿ',
        askFieldPrompt: (name: string) => `${name} ಹೊಲಕ್ಕೆ ಇಂದು ನಾನು ಏನು ಮಾಡಬೇಕು?`
      };
    }
    return {
      pageFallback: 'Field details',
      createdBanner: 'Field saved. Add your first soil moisture reading below to get watering advice.',
      backToFields: 'Back to fields',
      acresUnit: 'acres',
      editField: 'Edit field',
      remove: 'Remove',
      whatHappened: 'Current situation',
      rain24h: 'Rain next 24h',
      outlook24h: '24h estimate',
      paused: 'Paused',
      faoNet: 'FAO-56 net need',
      grossVol: 'Estimated water',
      cropEtc: 'Crop daily use (ETc)',
      logged7d: '7-day logged',
      confidence: 'Confidence',
      historyHeading: 'Recorded moisture history',
      savedPoints: 'saved measurements',
      humLabel: 'Hum',
      windLabel: 'Wind',
      rainLabel: 'Rain',
      moistureInputLabel: 'Soil moisture (%)',
      tempInputLabel: 'Soil temp (°C, optional)',
      tempPlaceholder: 'Optional',
      saving: 'Saving...',
      saveCheck: 'Save check',
      savedReadingMsg: 'Soil check saved and field advice updated.',
      fieldSensorsTitle: 'Field sensors',
      noSensorsBody: 'No soil sensor connected yet. You can record manual checks on the left.',
      sensorIdLabel: 'Sensor ID',
      sensorTypeLabel: 'Sensor type',
      addingSensor: 'Adding...',
      connectSensor: 'Connect sensor',
      sensorConnectedMsg: 'Sensor connected to this field.',
      removeModalTitle: 'Remove this field?',
      removeModalBodyPrefix: 'This permanently removes',
      cancel: 'Cancel',
      removing: 'Removing...',
      removeFieldBtn: 'Remove field',
      askFieldPrompt: (name: string) => `Tell me what to do today for ${name}.`
    };
  });

  async function loadAll(targetId: number, targetRange: '24h' | '7d' | '30d') {
    loading = true;
    error = '';
    try {
      const now = new Date();
      const start = new Date(now);
      if (targetRange === '24h') start.setDate(start.getDate() - 1);
      else if (targetRange === '7d') start.setDate(start.getDate() - 7);
      else start.setDate(start.getDate() - 30);

      const [f, dRes, dHist, s, r, w, wf, irr] = await Promise.all([
        api.get<Field>(`/api/v1/fields/${targetId}`),
        api.get<FieldDecision>(`/api/v1/decision/field/${targetId}`).catch(() => null),
        api.get<{ items: DecisionHistoryItem[] }>(`/api/v1/decision/field/${targetId}/history`).catch(() => ({ items: [] })),
        api.get<Sensor[]>(`/api/v1/fields/${targetId}/sensors`).catch(() => []),
        api.get<Reading[]>(`/api/v1/sensors/?field_id=${targetId}&start_date=${start.toISOString()}&end_date=${now.toISOString()}&limit=200`).catch(() => []),
        api.get<WeatherCurrent>(`/api/v1/weather/current/${targetId}`).catch(() => null),
        api.get<WeatherForecast>(`/api/v1/weather/forecast/${targetId}`).catch(() => null),
        api.get<IrrigationEventList>(`/api/v1/irrigation/events?field_id=${targetId}&limit=3`).catch(() => null)
      ]);

      field = f;
      decision = dRes;
      decisionHistory = Array.isArray(dHist?.items) ? dHist.items : [];
      sensors = Array.isArray(s) ? s : [];
      readings = Array.isArray(r) ? r : [];
      lastWatering = irr?.items?.[0] || null;
      weather = w;
      forecast = wf;
    } catch (err: any) {
      error = err instanceof ApiError ? err.message : copy.errorNetworkRetry;
    } finally {
      loading = false;
    }
  }

  $effect(() => {
    if (typeof window !== 'undefined') {
      createdBanner = new URLSearchParams(window.location.search).get('created') === '1';
    }
    if (id && !Number.isNaN(id)) {
      const key = `${id}:${range}`;
      if (key !== lastLoadedKey) {
        lastLoadedKey = key;
        loadAll(id, range);
      }
    }
  });

  async function handleDelete() {
    deleting = true;
    try {
      await api.del(`/api/v1/fields/${id}`);
      goto('/fields?deleted=1');
    } catch (err: any) {
      error = err instanceof ApiError ? err.message : copy.errorNetworkRetry;
      deleting = false;
    }
  }

  async function addSensor(e: Event) {
    e.preventDefault();
    if (!sensorForm.sensor_identifier.trim()) return;
    sensorSaving = true;
    sensorError = '';
    sensorMessage = '';
    try {
      await api.post(`/api/v1/fields/${id}/sensors`, {
        sensor_identifier: sensorForm.sensor_identifier.trim(),
        sensor_type: sensorForm.sensor_type,
        installation_date: sensorForm.installation_date || null
      });
      sensorForm.sensor_identifier = '';
      sensorMessage = fieldLabels.sensorConnectedMsg;
      await loadAll(id, range);
    } catch (err: any) {
      sensorError = err instanceof ApiError ? err.message : copy.errorNetworkRetry;
    } finally {
      sensorSaving = false;
    }
  }

  async function addReading(e: Event) {
    e.preventDefault();
    const val = Number(readingMoisture);
    if (Number.isNaN(val) || val < 0 || val > 100) {
      readingError = copy.validationMoistureRange;
      return;
    }
    readingSaving = true;
    readingError = '';
    readingMessage = '';
    try {
      await api.post('/api/v1/sensors/readings', {
        field_id: id,
        moisture_percentage: val,
        soil_temperature: readingTemp.trim() ? Number(readingTemp) : null,
        source: 'manual'
      });
      readingMoisture = '';
      readingTemp = '';
      readingMessage = fieldLabels.savedReadingMsg;
      await loadAll(id, range);
    } catch (err: any) {
      readingError = err instanceof ApiError ? err.message : copy.errorNetworkRetry;
    } finally {
      readingSaving = false;
    }
  }

  async function toggleAgronomyPlanner() {
    showAgronomyPlanner = !showAgronomyPlanner;
    if (showAgronomyPlanner && soilAnalyses.length === 0 && cropCycles.length === 0) {
      await loadAgronomyPlannerData();
    }
  }

  async function loadAgronomyPlannerData() {
    agronomyLoading = true;
    agronomyErr = '';
    try {
      const [saRes, ccRes] = await Promise.all([
        api.get<{ analyses: any[] }>(`/api/v1/fields/${id}/soil-analyses`),
        api.get<{ crop_cycles: any[] }>(`/api/v1/fields/${id}/crop-cycles`)
      ]);
      soilAnalyses = saRes?.analyses || [];
      cropCycles = ccRes?.crop_cycles || [];
      if (field && !cycleForm.crop_name) {
        cycleForm.crop_name = field.crop_type;
      }
    } catch (err: any) {
      agronomyErr = err instanceof ApiError ? err.message : copy.errorNetworkRetry;
    } finally {
      agronomyLoading = false;
    }
  }

  async function saveSoilLab(e: Event) {
    e.preventDefault();
    agronomyLoading = true;
    agronomyErr = '';
    try {
      await api.post(`/api/v1/fields/${id}/soil-analyses`, {
        ph: soilForm.ph ? Number(soilForm.ph) : null,
        ec_ds_m: soilForm.ec_ds_m ? Number(soilForm.ec_ds_m) : null,
        n_kg_ha: soilForm.n_kg_ha ? Number(soilForm.n_kg_ha) : null,
        p_kg_ha: soilForm.p_kg_ha ? Number(soilForm.p_kg_ha) : null,
        k_kg_ha: soilForm.k_kg_ha ? Number(soilForm.k_kg_ha) : null,
        lab_source: soilForm.lab_source.trim()
      });
      await loadAgronomyPlannerData();
    } catch (err: any) {
      agronomyErr = err instanceof ApiError ? err.message : copy.errorNetworkRetry;
      agronomyLoading = false;
    }
  }

  async function computeFertilizer() {
    if (!field) return;
    agronomyLoading = true;
    agronomyErr = '';
    try {
      const res = await api.post<{ plan: any }>('/api/v1/agronomy/fertilizer-plan', {
        field_id: id,
        crop_type: field.crop_type,
        area_acres: field.area_acres,
        organic_compost_t_ha: Number(compostTHa || 0)
      });
      fertPlan = res?.plan || null;
    } catch (err: any) {
      agronomyErr = err instanceof ApiError ? err.message : copy.errorNetworkRetry;
    } finally {
      agronomyLoading = false;
    }
  }

  async function saveCropCycle(e: Event) {
    e.preventDefault();
    if (!cycleForm.crop_name.trim()) return;
    agronomyLoading = true;
    agronomyErr = '';
    try {
      await api.post(`/api/v1/fields/${id}/crop-cycles`, cycleForm);
      await loadAgronomyPlannerData();
    } catch (err: any) {
      agronomyErr = err instanceof ApiError ? err.message : copy.errorNetworkRetry;
      agronomyLoading = false;
    }
  }

  async function runCropRecommender() {
    if (!field) return;
    agronomyLoading = true;
    agronomyErr = '';
    try {
      const latestSa = soilAnalyses[0];
      const res = await api.post<{ candidates: any[] }>('/api/v1/agronomy/crop-recommend', {
        season: recSeason,
        soil_type: field.soil_type,
        ph: latestSa?.ph ?? null,
        ec_ds_m: latestSa?.ec_ds_m ?? null,
        water_availability: recWater,
        previous_crop: field.crop_type
      });
      cropRecs = res?.candidates || [];
    } catch (err: any) {
      agronomyErr = err instanceof ApiError ? err.message : copy.errorNetworkRetry;
    } finally {
      agronomyLoading = false;
    }
  }

  let chartPoints = $derived.by((): MoisturePoint[] => {
    const sorted = [...readings].sort(
      (a, b) => new Date(a.recorded_at).getTime() - new Date(b.recorded_at).getTime()
    );
    return sorted.map((r) => ({
      time: new Date(r.recorded_at).toLocaleDateString([], { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' }),
      moisture: r.moisture_percentage,
      source: r.source
    }));
  });

  let showManageTools = $state(false);
  let statusMeta = $derived(decision ? getStatusMeta(decision, $currentLanguage) : null);
  let emblem = $derived(field ? getCropEmblem(field.crop_type) : getCropEmblem(''));
  let provenance = $derived(decision ? resolveMoistureProvenance(decision, $currentLanguage) : null);

  let uiCopy = $derived.by(() => {
    if ($currentLanguage === 'hi') {
      return {
        sensorOnline: 'सेंसर ऑनलाइन',
        sensorCheck: 'सेंसर जाँचें',
        manualChecks: 'मैनुअल जाँच',
        currentSoil: 'वर्तमान मिट्टी की नमी',
        checkWatering: 'सिंचाई जाँचें',
        recordReading: 'नमी दर्ज करें',
        trendTitle: '7-दिन का रुझान और अनुमान',
        recentTitle: 'हाल की सिंचाई और मौसम',
        lastWatering: 'आखिरी सिंचाई दर्ज',
        noWateringYet: 'हाल में कोई सिंचाई दर्ज नहीं',
        daysAgo: (d: number) => (d === 0 ? 'आज' : d === 1 ? '1 दिन पहले' : `${d} दिन पहले`),
        expectedRain: 'अनुमानित बारिश',
        manageToolsToggle: 'तुरंत जाँच दर्ज करें और सेंसर जोड़ें',
        askFieldBtn: 'इस खेत के बारे में पूछें'
      };
    }
    if ($currentLanguage === 'kn') {
      return {
        sensorOnline: 'ಸೆನ್ಸರ್ ಆನ್‌ಲೈನ್',
        sensorCheck: 'ಸೆನ್ಸರ್ ಪರಿಶೀಲಿಸಿ',
        manualChecks: 'ಕೈಯಾರೆ ತಪಾಸಣೆ',
        currentSoil: 'ಪ್ರಸ್ತುತ ಮಣ್ಣಿನ ತೇವಾಂಶ',
        checkWatering: 'ನೀರಾವರಿ ಪರಿಶೀಲಿಸಿ',
        recordReading: 'ತೇವಾಂಶ ದಾಖಲಿಸಿ',
        trendTitle: '7-ದಿನದ ಪ್ರವೃತ್ತಿ ಮತ್ತು ಅಂದಾಜು',
        recentTitle: 'ಇತ್ತೀಚಿನ ನೀರಾವರಿ ಮತ್ತು ಹವಾಮಾನ',
        lastWatering: 'ಕೊನೆಯ ನೀರಾವರಿ ದಾಖಲೆ',
        noWateringYet: 'ಇತ್ತೀಚೆಗೆ ನೀರಾವರಿ ದಾಖಲಾಗಿಲ್ಲ',
        daysAgo: (d: number) => (d === 0 ? 'ಇಂದು' : d === 1 ? '1 ದಿನದ ಹಿಂದೆ' : `${d} ದಿನಗಳ ಹಿಂದೆ`),
        expectedRain: 'ನಿರೀಕ್ಷಿತ ಮಳೆ',
        manageToolsToggle: 'ತ್ವರಿತ ಅಳತೆ ಮತ್ತು ಸೆನ್ಸರ್ ಸೆಟಪ್',
        askFieldBtn: 'ಈ ಹೊಲದ ಬಗ್ಗೆ ಕೇಳಿ'
      };
    }
    return {
      sensorOnline: 'SENSOR ONLINE',
      sensorCheck: 'SENSOR CHECK NEEDED',
      manualChecks: 'MANUAL CHECKS',
      currentSoil: 'Current soil moisture',
      checkWatering: 'Check watering',
      recordReading: 'Record reading',
      trendTitle: '7-day trend & outlook',
      recentTitle: 'Recent watering & weather',
      lastWatering: 'Last watering recorded',
      noWateringYet: 'No watering logged recently',
      daysAgo: (d: number) => (d === 0 ? 'TODAY' : d === 1 ? '1 DAY AGO' : `${d} DAYS AGO`),
      expectedRain: 'Expected rainfall',
      manageToolsToggle: 'Quick reading & sensor setup',
      askFieldBtn: 'Ask about this field'
    };
  });

  let sensorStatusLabel = $derived.by(() => {
    if (sensors.length === 0) return uiCopy.manualChecks;
    if (provenance?.kind === 'stale' || decision?.data_freshness === 'stale' || decision?.data_freshness === 'missing') {
      return uiCopy.sensorCheck;
    }
    return uiCopy.sensorOnline;
  });

  let sensorStatusTone = $derived.by(() => {
    if (sensors.length === 0) return 'border-[var(--border-hairline)] bg-[var(--bg-raised)] text-[var(--text-secondary)]';
    if (provenance?.kind === 'stale' || decision?.data_freshness === 'stale' || decision?.data_freshness === 'missing') {
      return 'border-[color-mix(in_srgb,var(--status-warn-text)_25%,transparent)] bg-[var(--status-warn-bg)] text-[var(--status-warn-text)]';
    }
    return 'border-[color-mix(in_srgb,var(--accent)_25%,transparent)] bg-[var(--status-ok-bg)] text-[var(--status-ok-text)]';
  });

  let lastWateringDaysAgo = $derived.by(() => {
    if (!lastWatering?.start_time) return null;
    const diffMs = Date.now() - new Date(lastWatering.start_time).getTime();
    return Math.max(0, Math.floor(diffMs / 86_400_000));
  });

  let forecast72hRain = $derived.by(() => {
    if (forecast?.next_72h_rain_mm != null) return forecast.next_72h_rain_mm;
    if (forecast?.forecast?.length) {
      return forecast.forecast.slice(0, 3).reduce((acc, d) => acc + (d.expected_rainfall_mm ?? 0), 0);
    }
    return decision?.forecast_24h_rain_mm ?? 0;
  });
</script>

<svelte:head>
  <title>{field ? `${field.field_name} - Verdant` : `${fieldLabels.pageFallback} - Verdant`}</title>
</svelte:head>

<div class="space-y-5 v-settle" data-loaded={String(!loading)}>
  {#if createdBanner}
    <div class="rounded-lg border border-[color-mix(in_srgb,var(--status-ok-text)_30%,transparent)] bg-[var(--status-ok-bg)] px-4 py-3 text-[14px] text-[var(--status-ok-text)]">
      {fieldLabels.createdBanner}
    </div>
  {/if}

  {#if error}
    <div role="alert" class="rounded-lg border border-[color-mix(in_srgb,var(--status-danger-text)_30%,transparent)] bg-[var(--status-danger-bg)] p-4 text-[14px] text-[var(--status-danger-text)] flex flex-wrap items-center justify-between gap-2">
      <span>{error}</span>
      <a href="/fields" class="v-btn-secondary v-press min-h-[42px] px-3.5 text-[13.5px]">{fieldLabels.backToFields}</a>
    </div>
  {:else if loading && !field}
    <div class="v-card h-64 bg-[var(--bg-raised)]"></div>
  {:else if field}
    <!-- Top Back + Sensor Status Bar -->
    <div class="flex flex-wrap items-center justify-between gap-3">
      <a href="/fields" class="inline-flex items-center gap-1.5 min-h-[40px] text-[14px] font-medium text-[var(--text-secondary)] hover:text-[var(--accent)]">
        <Icon name="arrow-left" size={16} />
        <span>{fieldLabels.backToFields}</span>
      </a>

      <div class="flex flex-wrap items-center gap-2">
        <span class="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-full border text-[11.5px] font-semibold tracking-wide {sensorStatusTone}">
          {sensorStatusLabel}
        </span>
        <a href={`/fields/${id}/edit`} class="v-btn-secondary v-press min-h-[38px] px-3 text-[13px]">{fieldLabels.editField}</a>
        <button type="button" onclick={() => (deleteOpen = true)} class="v-btn-ghost min-h-[38px] px-2.5 text-[13px] text-[var(--status-danger-text)] cursor-pointer">
          {fieldLabels.remove}
        </button>
      </div>
    </div>

    <!-- Field Identity Card -->
    <div class="v-card p-4 sm:p-5 flex items-center justify-between gap-4">
      <div class="flex items-center gap-3.5 min-w-0">
        <div class="w-16 h-16 rounded-xl overflow-hidden border border-[var(--border-hairline)] shrink-0">
          <FieldTerrain3D
            variant="card"
            moisturePct={decision?.current_moisture}
            rainMm={forecast?.next_24h_rain_mm ?? decision?.forecast_24h_rain_mm ?? 0}
            badgeCode={emblem.shortCode}
            class="h-full w-full"
          />
        </div>
        <div class="min-w-0">
          <h1 class="font-editorial text-[24px] sm:text-[30px] font-medium tracking-[-0.02em] text-[var(--text-primary)] leading-tight truncate">
            {field.field_name}
          </h1>
          <p class="text-[13.5px] text-[var(--text-secondary)] mt-0.5">
            {field.crop_type}{#if field.growth_stage} · {field.growth_stage}{/if} · {field.area_acres} {fieldLabels.acresUnit}{#if field.soil_type} · {field.soil_type}{/if}
          </p>
        </div>
      </div>

      <button
        type="button"
        onclick={() => openAssistant(fieldLabels.askFieldPrompt(field?.field_name || ''))}
        class="v-btn-secondary v-press hidden sm:inline-flex min-h-[42px] px-3.5 text-[13.5px] shrink-0"
      >
        <Icon name="message-square" size={15} />
        <span>{uiCopy.askFieldBtn}</span>
      </button>
    </div>

    <!-- Zone 1: Current Soil Moisture + Decisive Next Action -->
    {#if decision}
      <section class="v-card p-5 space-y-4">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <h2 class="text-[15px] font-semibold text-[var(--text-primary)]">{uiCopy.currentSoil}</h2>
          {#if statusMeta}
            <span class="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-full border text-[12px] font-medium {statusMeta.badgeBg} {statusMeta.badgeText}">
              <Icon name={statusMeta.icon} size={13} />
              <span>{$currentLanguage === 'en' ? (decision.status_label || statusMeta.label) : statusMeta.label}</span>
            </span>
          {/if}
        </div>

        <MoistureRangeBar
          currentMoisture={decision.current_moisture}
          predicted24h={decision.predicted_moisture_24h}
          modelOutOfDistribution={decision.model_out_of_distribution}
          thresholdLow={decision.threshold_low}
          thresholdHigh={decision.threshold_high}
          thresholdCropBand={decision.threshold_crop_band}
          thresholdSoilAdjusted={decision.threshold_soil_adjusted}
          cropType={field.crop_type}
          soilType={field.soil_type}
          growthStage={field.growth_stage}
          reliable={decision.reliable_for_decision !== false}
          readingAgeHours={decision.reading_age_hours}
          lastReadingAt={decision.last_reading_at}
          readingSource={decision.reading_source}
          dataFreshness={decision.data_freshness}
        />

        <p class="text-[14.5px] text-[var(--text-primary)] leading-relaxed">
          {#if $currentLanguage === 'en'}
            {decision.action_prompt || decision.plain_summary || decision.summary_line || statusMeta?.shortAction}
          {:else}
            {statusMeta?.shortAction}
          {/if}
        </p>

        {#if decision.missing_or_stale_warnings?.length}
          <div class="rounded-lg bg-[var(--status-warn-bg)] border border-[color-mix(in_srgb,var(--status-warn-text)_25%,transparent)] px-3.5 py-2.5 text-[13.5px] text-[var(--status-warn-text)] space-y-1">
            {#if $currentLanguage === 'en'}
              <p>{decision.missing_or_stale_warnings[0]}</p>
            {:else if !decision.has_coordinates}
              <p>{copy.missingLocationHint}</p>
            {:else if decision.reliable_for_decision === false}
              <p>{copy.predictionNoteOutdated}</p>
            {/if}
          </div>
        {/if}

        <!-- 3 Quick Decision Tiles matching Soil Moisture UI -->
        <div class="grid grid-cols-1 sm:grid-cols-3 gap-2.5 pt-1">
          <div class="rounded-xl bg-[#EAF3FA] dark:bg-[#192834] border border-black/5 dark:border-white/10 p-3.5 space-y-0.5">
            <div class="flex items-center gap-1.5 text-[12px] font-medium text-[#3579A6] dark:text-[#7EB4D9]">
              <Icon name="cloud-rain" size={14} />
              <span>Rain (next 24h)</span>
            </div>
            <p class="font-editorial text-[20px] font-semibold text-[var(--text-primary)] tabular-nums">
              {decision.has_coordinates ? `~${Math.round(forecast?.next_24h_max_rain_prob ?? decision.forecast_24h_rain_prob ?? 0)}%` : 'No location'}
            </p>
            <p class="text-[12px] text-[var(--text-secondary)]">
              {decision.has_coordinates ? `~${(forecast?.next_24h_rain_mm ?? decision.forecast_24h_rain_mm ?? 0).toFixed(1)} mm expected` : 'Add GPS in Edit field'}
            </p>
          </div>

          <div class="rounded-xl bg-[var(--accent-soft)]/70 border border-black/5 dark:border-white/10 p-3.5 space-y-0.5">
            <div class="flex items-center gap-1.5 text-[12px] font-medium text-[var(--accent)]">
              <Icon name="droplets" size={14} />
              <span>Irrigation</span>
            </div>
            <p class="font-editorial text-[20px] font-semibold text-[var(--text-primary)]">
              {decision.reliable_for_decision === false
                ? 'Check soil'
                : (decision.fao56_net_mm ?? 0) > 0
                  ? 'Required'
                  : 'Hold'}
            </p>
            <p class="text-[12px] text-[var(--text-secondary)] truncate">
              {decision.reliable_for_decision === false
                ? (decision.data_quality_label || 'Verify stale reading')
                : (decision.fao56_net_mm ?? 0) > 0
                  ? `Apply ~${decision.fao56_net_mm!.toFixed(1)} mm`
                  : 'Within suitable range'}
            </p>
          </div>

          <div class="rounded-xl bg-[var(--bg-raised)] border border-[var(--border-hairline)] p-3.5 space-y-0.5">
            <div class="flex items-center gap-1.5 text-[12px] font-medium text-[var(--text-secondary)]">
              <Icon name="calendar" size={14} />
              <span>Next action</span>
            </div>
            <p class="font-editorial text-[20px] font-semibold text-[var(--text-primary)]">
              {decision.reliable_for_decision === false
                ? 'Check sensor'
                : (decision.fao56_net_mm ?? 0) > 0
                  ? 'Today'
                  : 'Monitor'}
            </p>
            <p class="text-[12px] text-[var(--text-secondary)] truncate">
              {decision.recommended_duration_min
                ? `~${Math.round(decision.recommended_duration_min)} min window`
                : '6:00 – 8:00 AM window'}
            </p>
          </div>
        </div>

        <IrrigationIntelligenceCard {decision} history={decisionHistory} />

        <div class="grid grid-cols-1 sm:grid-cols-2 gap-2.5 pt-1">
          <a href={`/guidance?field=${field.id}`} class="v-btn-primary v-press min-h-[48px] text-[14.5px] justify-center">
            <Icon name="droplets" size={16} />
            <span>{uiCopy.checkWatering}</span>
          </a>
          <a href={`/readings?field=${field.id}`} class="v-btn-secondary v-press min-h-[48px] text-[14.5px] justify-center">
            <Icon name="plus" size={16} />
            <span>{uiCopy.recordReading}</span>
          </a>
        </div>
      </section>
    {/if}

    <!-- Zone 2: 7-day Trend & Outlook -->
    <section class="v-card p-5 space-y-4">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 class="text-[16px] font-semibold text-[var(--text-primary)]">{uiCopy.trendTitle}</h2>
          <p class="text-[13px] text-[var(--text-secondary)] mt-0.5">
            {readings.length} {fieldLabels.savedPoints}
          </p>
        </div>

        <div class="inline-flex rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-raised)] p-0.5">
          {#each ['24h', '7d', '30d'] as r}
            <button
              type="button"
              onclick={() => (range = r as any)}
              class="min-h-[36px] px-3 rounded-md text-[13px] font-medium cursor-pointer transition-colors {range === r
                ? 'bg-[var(--bg-card)] text-[var(--text-primary)] shadow-xs border border-[var(--border-hairline)]'
                : 'text-[var(--text-secondary)] hover:text-[var(--text-primary)]'}"
            >
              {r}
            </button>
          {/each}
        </div>
      </div>

      <MoistureEChart
        title=""
        subtitle=""
        readings={chartPoints}
        predicted24h={decision?.predicted_moisture_24h ?? null}
        fc={decision?.field_capacity ?? null}
        madp={decision?.threshold_low ?? null}
        thresholdHigh={decision?.threshold_high ?? null}
        pwp={decision?.wilting_point ?? null}
        freshnessLabel={decision?.data_quality_label || decision?.data_freshness || ''}
      />
    </section>

    <!-- Zone 3: Recent Watering & Weather -->
    <section class="v-card p-5 space-y-3.5">
      <h2 class="text-[16px] font-semibold text-[var(--text-primary)]">{uiCopy.recentTitle}</h2>

      <div class="divide-y divide-[var(--border-hairline)]">
        <div class="py-3 first:pt-0 flex items-start justify-between gap-4">
          <div class="min-w-0">
            <p class="text-[14.5px] font-medium text-[var(--text-primary)]">{uiCopy.lastWatering}</p>
            <p class="text-[13px] text-[var(--text-secondary)] mt-0.5">
              {#if lastWatering}
                {new Date(lastWatering.start_time).toLocaleDateString([], { day: 'numeric', month: 'short' })}
                {#if lastWatering.application_method} · {lastWatering.application_method}{/if}
                {#if lastWatering.water_volume_litres} · {formatLitresCompact(lastWatering.water_volume_litres)}{/if}
              {:else}
                {uiCopy.noWateringYet}
              {/if}
            </p>
          </div>
          <span class="shrink-0 font-mono text-[12px] font-semibold tracking-wide text-[var(--text-secondary)] tabular-nums">
            {#if lastWateringDaysAgo != null}
              {uiCopy.daysAgo(lastWateringDaysAgo)}
            {:else if decision?.water_used_7d_litres}
              {formatLitresCompact(decision.water_used_7d_litres)}
            {:else}
              —
            {/if}
          </span>
        </div>

        <div class="py-3 last:pb-0 flex items-start justify-between gap-4">
          <div class="min-w-0">
            <p class="text-[14.5px] font-medium text-[var(--text-primary)]">{uiCopy.expectedRain}</p>
            <p class="text-[13px] text-[var(--text-secondary)] mt-0.5">
              {#if weather?.available}
                {weather.temperature != null ? `${Math.round(weather.temperature)}°C` : ''}
                {#if weather.conditions} · {weather.conditions}{/if}
                {#if forecast?.forecast?.length}
                  · {forecast.forecast
                    .slice(0, 3)
                    .map((d) => `${(d.expected_rainfall_mm ?? 0).toFixed(1)} mm`)
                    .join(' / ')}
                {/if}
              {:else}
                {weather?.message || copy.noWeatherLocation}
              {/if}
            </p>
          </div>
          <a href="/weather" class="shrink-0 font-mono text-[13px] font-semibold text-[var(--accent)] hover:underline tabular-nums">
            {decision?.has_coordinates ? `${forecast72hRain.toFixed(1)} mm` : copy.addLocationCta}
          </a>
        </div>
      </div>

      {#if forecast?.forecast?.length}
        {@const fDays = forecast.forecast.slice(0, 7)}
        {@const fMax = Math.max(8, ...fDays.map((d) => d.expected_rainfall_mm ?? 0))}
        <div class="pt-3 border-t border-[var(--border-hairline)] space-y-2.5">
          <div class="flex items-center justify-between text-[13px]">
            <span class="font-semibold text-[var(--text-primary)]">Rain Forecast (Next 7 Days)</span>
            <a href="/weather" class="font-medium text-[var(--accent)] hover:underline">Full forecast →</a>
          </div>
          <div class="grid grid-cols-7 gap-1.5">
            {#each fDays as day}
              {@const mm = day.expected_rainfall_mm ?? 0}
              {@const h = mm > 0 ? Math.max(8, Math.round((mm / fMax) * 44)) : 4}
              <div class="flex flex-col items-center gap-1 min-w-0">
                <span class="font-mono text-[10.5px] font-medium tabular-nums truncate {mm >= 1 ? 'text-[#3579A6] dark:text-[#7EB4D9]' : 'text-[var(--text-muted)]'}">
                  {mm > 0 && mm < 1 ? mm.toFixed(1) : Math.round(mm)}mm
                </span>
                <div class="h-12 w-full max-w-[28px] flex items-end justify-center">
                  <div class="w-full rounded-t-md {mm > 0 ? 'bg-[#7EB4D9] dark:bg-[#5E97BF]' : 'bg-[var(--border-hairline)]'}" style="height: {h}px;"></div>
                </div>
                <span class="text-[10.5px] text-[var(--text-secondary)] truncate">{new Date(day.date).toLocaleDateString([], { weekday: 'short' })}</span>
              </div>
            {/each}
          </div>
        </div>
      {/if}
    </section>

    <!-- Collapsible Technical Soil & Model Details (FAO-56) + Field Sensor Tools -->
    {#if decision}
      <div class="v-card overflow-hidden">
        <button
          type="button"
          onclick={() => (showTechnical = !showTechnical)}
          class="w-full min-h-[48px] px-5 py-3.5 flex items-center justify-between gap-2 text-left text-[14px] font-medium text-[var(--text-secondary)] hover:text-[var(--text-primary)] cursor-pointer"
          aria-expanded={showTechnical}
        >
          <span>{showTechnical ? copy.hideTechnicalDetails : copy.showTechnicalDetails}</span>
          <Icon name={showTechnical ? 'chevron-up' : 'chevron-down'} size={16} />
        </button>

        {#if showTechnical}
          <div class="px-5 pb-5 pt-3 border-t border-[var(--border-hairline)] bg-[var(--bg-page)] space-y-3 text-[13.5px]">
            {#if decision.expanded_explanation}
              <p class="text-[var(--text-secondary)] leading-relaxed">{decision.expanded_explanation}</p>
            {/if}

            <dl class="grid grid-cols-2 sm:grid-cols-3 lg:grid-cols-6 gap-3 pt-2 border-t border-[var(--border-hairline)]">
              <div>
                <dt class="text-[12px] text-[var(--text-muted)]">{fieldLabels.outlook24h}</dt>
                <dd class="font-mono tabular-nums font-semibold text-[var(--text-primary)] mt-0.5">
                  {decision.predicted_moisture_24h != null ? `${decision.predicted_moisture_24h.toFixed(1)}%` : fieldLabels.paused}
                </dd>
              </div>
              <div>
                <dt class="text-[12px] text-[var(--text-muted)]">{fieldLabels.faoNet}</dt>
                <dd class="font-mono tabular-nums font-semibold text-[var(--text-primary)] mt-0.5">
                  {decision.reliable_for_decision === false ? fieldLabels.paused : decision.fao56_net_mm != null ? `${decision.fao56_net_mm.toFixed(1)} mm` : '—'}
                </dd>
              </div>
              <div>
                <dt class="text-[12px] text-[var(--text-muted)]">{fieldLabels.grossVol}</dt>
                <dd class="font-mono tabular-nums font-semibold text-[var(--text-primary)] mt-0.5">
                  {decision.reliable_for_decision === false ? '—' : formatLitresCompact(decision.fao56_gross_litres)}
                </dd>
              </div>
              <div>
                <dt class="text-[12px] text-[var(--text-muted)]">{fieldLabels.cropEtc}</dt>
                <dd class="font-mono tabular-nums font-semibold text-[var(--text-primary)] mt-0.5">
                  {decision.etc_mm_per_day != null ? `${decision.etc_mm_per_day.toFixed(1)} mm/d` : '—'}
                </dd>
              </div>
              <div>
                <dt class="text-[12px] text-[var(--text-muted)]">{fieldLabels.logged7d}</dt>
                <dd class="font-mono tabular-nums font-semibold text-[var(--text-primary)] mt-0.5">
                  {formatLitresCompact(decision.water_used_7d_litres)}
                </dd>
              </div>
              <div>
                <dt class="text-[12px] text-[var(--text-muted)]">{fieldLabels.confidence}</dt>
                <dd class="font-medium text-[var(--text-primary)] mt-0.5">
                  {decision.confidence} ({Math.round(decision.confidence_score * 100)}%)
                </dd>
              </div>
            </dl>
          </div>
        {/if}
      </div>
    {/if}

    <!-- Collapsible Quick Check & Sensor Management -->
    <div class="v-card overflow-hidden">
      <button
        type="button"
        onclick={() => (showManageTools = !showManageTools)}
        class="w-full min-h-[48px] px-5 py-3.5 flex items-center justify-between gap-2 text-left text-[14px] font-medium text-[var(--text-secondary)] hover:text-[var(--text-primary)] cursor-pointer"
        aria-expanded={showManageTools}
      >
        <span>{uiCopy.manageToolsToggle} ({sensors.length})</span>
        <Icon name={showManageTools ? 'chevron-up' : 'chevron-down'} size={16} />
      </button>

      {#if showManageTools}
        <div class="px-5 pb-5 pt-4 border-t border-[var(--border-hairline)] grid grid-cols-1 lg:grid-cols-12 gap-5">
          <div class="lg:col-span-6 space-y-3">
            <h3 class="text-[14.5px] font-semibold text-[var(--text-primary)]">{copy.recordReadingCta}</h3>
            <form onsubmit={addReading} class="grid grid-cols-1 sm:grid-cols-3 gap-2.5 items-end">
              <div>
                <label for="m-val" class="block text-[12.5px] text-[var(--text-secondary)] mb-1">{fieldLabels.moistureInputLabel}</label>
                <input id="m-val" type="number" step="0.1" min="0" max="100" required bind:value={readingMoisture} placeholder="e.g. 32" class="v-input min-h-[44px]" />
              </div>
              <div>
                <label for="t-val" class="block text-[12.5px] text-[var(--text-secondary)] mb-1">{fieldLabels.tempInputLabel}</label>
                <input id="t-val" type="number" step="0.1" bind:value={readingTemp} placeholder={fieldLabels.tempPlaceholder} class="v-input min-h-[44px]" />
              </div>
              <button type="submit" disabled={readingSaving} class="v-btn-primary v-press min-h-[44px]">
                {readingSaving ? fieldLabels.saving : fieldLabels.saveCheck}
              </button>
            </form>
            {#if readingMessage}
              <p class="text-[13.5px] text-[var(--status-ok-text)]">{readingMessage}</p>
            {/if}
            {#if readingError}
              <p class="text-[13.5px] text-[var(--status-danger-text)]">{readingError}</p>
            {/if}
          </div>

          <div class="lg:col-span-6 space-y-3">
            <h3 class="text-[14.5px] font-semibold text-[var(--text-primary)]">{fieldLabels.fieldSensorsTitle} ({sensors.length})</h3>
            {#if sensors.length > 0}
              <div class="space-y-2">
                {#each sensors as s}
                  <div class="flex flex-wrap items-center justify-between gap-2 px-3.5 py-2.5 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-page)] text-[13px]">
                    <span class="font-mono font-medium text-[var(--text-primary)]">{s.sensor_identifier}</span>
                    <span class="text-[var(--text-secondary)]">{s.sensor_type}</span>
                  </div>
                {/each}
              </div>
            {:else}
              <p class="text-[13px] text-[var(--text-muted)]">{fieldLabels.noSensorsBody}</p>
            {/if}

            <form onsubmit={addSensor} class="grid grid-cols-1 sm:grid-cols-3 gap-2.5 items-end pt-2 border-t border-[var(--border-hairline)]">
              <div>
                <label for="s-id" class="block text-[12.5px] text-[var(--text-secondary)] mb-1">{fieldLabels.sensorIdLabel}</label>
                <input id="s-id" type="text" required bind:value={sensorForm.sensor_identifier} placeholder="SENSOR-01" class="v-input min-h-[44px]" />
              </div>
              <div>
                <label for="s-type" class="block text-[12.5px] text-[var(--text-secondary)] mb-1">{fieldLabels.sensorTypeLabel}</label>
                <select id="s-type" bind:value={sensorForm.sensor_type} class="v-input min-h-[44px]">
                  {#each SENSOR_TYPES as st}
                    <option value={st}>{st}</option>
                  {/each}
                </select>
              </div>
              <button type="submit" disabled={sensorSaving} class="v-btn-secondary v-press min-h-[44px]">
                {sensorSaving ? fieldLabels.addingSensor : fieldLabels.connectSensor}
              </button>
            </form>
            {#if sensorMessage}
              <p class="text-[13px] text-[var(--status-ok-text)]">{sensorMessage}</p>
            {/if}
            {#if sensorError}
              <p class="text-[13px] text-[var(--status-danger-text)]">{sensorError}</p>
            {/if}
          </div>
        </div>
      {/if}
    </div>

    <!-- Collapsible Phase 4 Soil Lab, Fertilizer Stoichiometry & Crop Rotation Planner -->
    <div class="v-card overflow-hidden">
      <button
        type="button"
        onclick={toggleAgronomyPlanner}
        class="w-full min-h-[48px] px-5 py-3.5 flex items-center justify-between gap-2 text-left text-[14px] font-medium text-[var(--text-secondary)] hover:text-[var(--text-primary)] cursor-pointer"
        aria-expanded={showAgronomyPlanner}
      >
        <span>Soil Lab, Fertilizer & Crop Rotation Planner</span>
        <Icon name={showAgronomyPlanner ? 'chevron-up' : 'chevron-down'} size={16} />
      </button>

      {#if showAgronomyPlanner}
        <div class="px-4 sm:px-5 pb-5 pt-4 border-t border-[var(--border-hairline)] space-y-4">
          <div class="flex flex-wrap gap-1.5 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-raised)] p-1 w-full sm:w-fit">
            <button type="button" onclick={() => (agronomyTab = 'soil')} class="min-h-[36px] px-3 rounded-lg text-[13px] font-medium cursor-pointer {agronomyTab === 'soil' ? 'bg-[var(--bg-card)] text-[var(--text-primary)] shadow-sm' : 'text-[var(--text-secondary)]'}">Soil Lab</button>
            <button type="button" onclick={() => (agronomyTab = 'fertilizer')} class="min-h-[36px] px-3 rounded-lg text-[13px] font-medium cursor-pointer {agronomyTab === 'fertilizer' ? 'bg-[var(--bg-card)] text-[var(--text-primary)] shadow-sm' : 'text-[var(--text-secondary)]'}">Fertilizer Plan</button>
            <button type="button" onclick={() => (agronomyTab = 'crops')} class="min-h-[36px] px-3 rounded-lg text-[13px] font-medium cursor-pointer {agronomyTab === 'crops' ? 'bg-[var(--bg-card)] text-[var(--text-primary)] shadow-sm' : 'text-[var(--text-secondary)]'}">Crop Lifecycle & Rotation</button>
          </div>

          {#if agronomyErr}
            <p class="text-[13px] text-[var(--status-danger-text)]">{agronomyErr}</p>
          {/if}

          {#if agronomyTab === 'soil'}
            <form onsubmit={saveSoilLab} class="grid grid-cols-2 sm:grid-cols-6 gap-2.5 items-end">
              <div>
                <label for="sa-ph" class="block text-[12px] text-[var(--text-secondary)] mb-1">pH</label>
                <input id="sa-ph" type="number" step="0.1" bind:value={soilForm.ph} class="v-input min-h-[40px]" />
              </div>
              <div>
                <label for="sa-ec" class="block text-[12px] text-[var(--text-secondary)] mb-1">EC (dS/m)</label>
                <input id="sa-ec" type="number" step="0.1" bind:value={soilForm.ec_ds_m} class="v-input min-h-[40px]" />
              </div>
              <div>
                <label for="sa-n" class="block text-[12px] text-[var(--text-secondary)] mb-1">N (kg/ha)</label>
                <input id="sa-n" type="number" step="1" bind:value={soilForm.n_kg_ha} class="v-input min-h-[40px]" />
              </div>
              <div>
                <label for="sa-p" class="block text-[12px] text-[var(--text-secondary)] mb-1">P (kg/ha)</label>
                <input id="sa-p" type="number" step="1" bind:value={soilForm.p_kg_ha} class="v-input min-h-[40px]" />
              </div>
              <div>
                <label for="sa-k" class="block text-[12px] text-[var(--text-secondary)] mb-1">K (kg/ha)</label>
                <input id="sa-k" type="number" step="1" bind:value={soilForm.k_kg_ha} class="v-input min-h-[40px]" />
              </div>
              <button type="submit" disabled={agronomyLoading} class="v-btn-primary min-h-[40px] col-span-2 sm:col-span-1">Save Lab</button>
            </form>
            {#if soilAnalyses.length > 0}
              <div class="space-y-2 pt-2">
                {#each soilAnalyses as sa (sa.id)}
                  <div class="rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-page)] px-3.5 py-2.5 flex flex-wrap justify-between gap-2 text-[13px]">
                    <span class="font-medium text-[var(--text-primary)]">{new Date(sa.sampled_at).toLocaleDateString()} {sa.lab_source ? `· ${sa.lab_source}` : ''}</span>
                    <span class="font-mono text-[var(--text-secondary)]">pH {sa.ph ?? '—'} · EC {sa.ec_ds_m ?? '—'} · N/P/K {sa.n_kg_ha ?? '—'}/{sa.p_kg_ha ?? '—'}/{sa.k_kg_ha ?? '—'}</span>
                  </div>
                {/each}
              </div>
            {/if}
          {:else if agronomyTab === 'fertilizer'}
            <div class="flex flex-wrap items-end gap-3">
              <div>
                <label for="f-compost" class="block text-[12px] text-[var(--text-secondary)] mb-1">Organic Compost / FYM (t/ha)</label>
                <input id="f-compost" type="number" step="0.5" min="0" bind:value={compostTHa} class="v-input min-h-[42px] w-40" />
              </div>
              <button type="button" onclick={computeFertilizer} disabled={agronomyLoading} class="v-btn-primary min-h-[42px] px-4">
                Compute Urea / DAP / MOP Plan
              </button>
            </div>
            {#if fertPlan}
              <div class="space-y-3 pt-2">
                <div class="grid grid-cols-3 gap-2.5">
                  <div class="rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-page)] p-3">
                    <div class="text-[11.5px] text-[var(--text-muted)]">Urea (46-0-0)</div>
                    <div class="font-mono text-[17px] font-semibold text-[var(--text-primary)]">{fertPlan.total_commercial_kg?.urea ?? 0} kg</div>
                    <div class="text-[11.5px] text-[var(--text-secondary)]">{fertPlan.total_bags_50kg?.urea_bags ?? 0} bags (50kg)</div>
                  </div>
                  <div class="rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-page)] p-3">
                    <div class="text-[11.5px] text-[var(--text-muted)]">DAP (18-46-0)</div>
                    <div class="font-mono text-[17px] font-semibold text-[var(--text-primary)]">{fertPlan.total_commercial_kg?.dap ?? 0} kg</div>
                    <div class="text-[11.5px] text-[var(--text-secondary)]">{fertPlan.total_bags_50kg?.dap_bags ?? 0} bags (50kg)</div>
                  </div>
                  <div class="rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-page)] p-3">
                    <div class="text-[11.5px] text-[var(--text-muted)]">MOP (0-0-60)</div>
                    <div class="font-mono text-[17px] font-semibold text-[var(--text-primary)]">{fertPlan.total_commercial_kg?.mop ?? 0} kg</div>
                    <div class="text-[11.5px] text-[var(--text-secondary)]">{fertPlan.total_bags_50kg?.mop_bags ?? 0} bags (50kg)</div>
                  </div>
                </div>
                <div class="space-y-2">
                  {#each fertPlan.split_schedule || [] as dose}
                    <div class="rounded-lg border border-[var(--border-hairline)] p-3 text-[13px] space-y-1">
                      <div class="flex flex-wrap justify-between gap-2 font-semibold text-[var(--text-primary)]">
                        <span>{dose.stage_label}</span>
                        <span class="font-mono text-[var(--accent)]">{dose.timing_das}</span>
                      </div>
                      <p class="font-mono text-[12.5px] text-[var(--text-secondary)]">Urea {dose.urea_kg} kg · DAP {dose.dap_kg} kg · MOP {dose.mop_kg} kg</p>
                      <p class="text-[12px] text-[var(--text-muted)]">{dose.notes}</p>
                    </div>
                  {/each}
                </div>
                <p class="text-[11.5px] text-[var(--text-muted)]">{fertPlan.reference_source} · Requires local KVK / agronomist validation.</p>
              </div>
            {/if}
          {:else}
            <form onsubmit={saveCropCycle} class="grid grid-cols-1 sm:grid-cols-4 gap-2.5 items-end">
              <div>
                <label for="cc-crop" class="block text-[12px] text-[var(--text-secondary)] mb-1">Crop</label>
                <input id="cc-crop" type="text" required bind:value={cycleForm.crop_name} class="v-input min-h-[40px]" />
              </div>
              <div>
                <label for="cc-season" class="block text-[12px] text-[var(--text-secondary)] mb-1">Season</label>
                <select id="cc-season" bind:value={cycleForm.season} class="v-input min-h-[40px]">
                  <option value="Kharif">Kharif</option>
                  <option value="Rabi">Rabi</option>
                  <option value="Zaid">Zaid</option>
                </select>
              </div>
              <div>
                <label for="cc-sow" class="block text-[12px] text-[var(--text-secondary)] mb-1">Sowing Date</label>
                <input id="cc-sow" type="date" required bind:value={cycleForm.sowing_date} class="v-input min-h-[40px]" />
              </div>
              <button type="submit" disabled={agronomyLoading} class="v-btn-primary min-h-[40px]">Start Crop Cycle</button>
            </form>

            {#if cropCycles.length > 0}
              <div class="space-y-2.5 pt-1">
                {#each cropCycles as cc (cc.id)}
                  <div class="rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-page)] p-3.5 space-y-2">
                    <div class="flex flex-wrap justify-between gap-2 text-[13.5px]">
                      <span class="font-semibold text-[var(--text-primary)]">{cc.crop_name} ({cc.season || cc.rotation_family}) · Day {cc.days_since_sowing}</span>
                      <span class="font-mono text-[12px] text-[var(--accent)]">{cc.current_stage}</span>
                    </div>
                    <div class="grid grid-cols-1 sm:grid-cols-2 gap-2">
                      {#each cc.lifecycle_calendar || [] as st}
                        <div class="rounded-lg border px-2.5 py-2 text-[12px] {st.is_current ? 'border-[var(--accent)] bg-[var(--accent-soft)]/50' : 'border-[var(--border-hairline)]'}">
                          <div class="font-semibold text-[var(--text-primary)]">{st.stage_name} (D{st.start_day}–{st.end_day})</div>
                          <div class="text-[var(--text-secondary)] mt-0.5">{st.key_focus}</div>
                        </div>
                      {/each}
                    </div>
                  </div>
                {/each}
              </div>
            {/if}

            <div class="pt-3 border-t border-[var(--border-hairline)] space-y-2.5">
              <div class="flex flex-wrap items-end gap-2.5">
                <div>
                  <label for="rec-season" class="block text-[12px] text-[var(--text-secondary)] mb-1">Next Season</label>
                  <select id="rec-season" bind:value={recSeason} class="v-input min-h-[40px]">
                    <option value="Kharif">Kharif</option>
                    <option value="Rabi">Rabi</option>
                    <option value="Zaid">Zaid</option>
                  </select>
                </div>
                <div>
                  <label for="rec-water" class="block text-[12px] text-[var(--text-secondary)] mb-1">Water Availability</label>
                  <select id="rec-water" bind:value={recWater} class="v-input min-h-[40px]">
                    <option value="high">High</option>
                    <option value="medium">Medium</option>
                    <option value="low">Low</option>
                  </select>
                </div>
                <button type="button" onclick={runCropRecommender} disabled={agronomyLoading} class="v-btn-secondary min-h-[40px] px-4">
                  Suggest Rotation Crops
                </button>
              </div>
              {#if cropRecs.length > 0}
                <div class="space-y-2">
                  {#each cropRecs.slice(0, 4) as rec}
                    <div class="rounded-lg border border-[var(--border-hairline)] p-3 text-[13px] space-y-1">
                      <div class="flex flex-wrap justify-between gap-2">
                        <span class="font-semibold text-[var(--text-primary)]">{rec.crop_name} · {rec.suitability_label}</span>
                        <span class="font-mono text-[12px] text-[var(--accent)]">Score {rec.score}/100 · {rec.water_demand} water</span>
                      </div>
                      {#if rec.pros?.length}
                        <p class="text-[12px] text-[var(--status-ok-text)]">{rec.pros.join(' ')}</p>
                      {/if}
                      {#if rec.risks?.length}
                        <p class="text-[12px] text-[var(--status-warn-text)]">{rec.risks.join(' ')}</p>
                      {/if}
                    </div>
                  {/each}
                </div>
              {/if}
            </div>
          {/if}
        </div>
      {/if}
    </div>

    <!-- Collapsible Phase 5 Crop Leaf Photo Check -->
    <div class="v-card overflow-hidden">
      <button
        type="button"
        onclick={() => (showPhotoDiagnosis = !showPhotoDiagnosis)}
        class="w-full min-h-[48px] px-5 py-3.5 flex items-center justify-between gap-2 text-left text-[14px] font-medium text-[var(--text-secondary)] hover:text-[var(--text-primary)] cursor-pointer"
        aria-expanded={showPhotoDiagnosis}
      >
        <span class="flex items-center gap-2">
          <Icon name="camera" size={16} class="text-[var(--accent)]" />
          <span>{$currentLanguage === 'ta' ? 'பயிர் இலை புகைப்பட சோதனை' : $currentLanguage === 'hi' ? 'फसल पत्ती फोटो जाँच' : $currentLanguage === 'kn' ? 'ಬೆಳೆ ಎಲೆ ಫೋಟೋ ಪರೀಕ್ಷೆ' : 'Crop Leaf Photo Diagnosis'}</span>
        </span>
        <Icon name={showPhotoDiagnosis ? 'chevron-up' : 'chevron-down'} size={16} />
      </button>

      {#if showPhotoDiagnosis}
        <div class="px-5 pb-5 pt-4 border-t border-[var(--border-hairline)]">
          <CropPhotoDiagnosisCard fieldId={field?.id ?? null} cropHint={field?.crop_type || ''} />
        </div>
      {/if}
    </div>
  {/if}
</div>

{#if deleteOpen}
  <div class="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4" role="dialog" aria-modal="true">
    <div class="v-card max-w-md w-full p-5 space-y-4">
      <h3 class="text-[16px] font-semibold text-[var(--text-primary)]">{fieldLabels.removeModalTitle}</h3>
      <p class="text-[13.5px] text-[var(--text-secondary)] leading-relaxed">
        {fieldLabels.removeModalBodyPrefix} <strong>{field?.field_name}</strong>.
      </p>
      <div class="flex justify-end gap-2">
        <button type="button" onclick={() => (deleteOpen = false)} class="v-btn-secondary min-h-[44px]">{fieldLabels.cancel}</button>
        <button type="button" disabled={deleting} onclick={handleDelete} class="v-btn-primary min-h-[44px] bg-[var(--status-danger-text)]">
          {deleting ? fieldLabels.removing : fieldLabels.removeFieldBtn}
        </button>
      </div>
    </div>
  </div>
{/if}
