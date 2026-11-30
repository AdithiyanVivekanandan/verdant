<script lang="ts">
  import { onMount } from 'svelte';
  import Icon from '$lib/components/Icon.svelte';
  import { api, ApiError, clearAuthSession } from '$lib/api';
  import { currentLanguage, setLanguage } from '$lib/i18n';
  import type { BriefPreferences, Field, Profile } from '$lib/types';

  let fullName = $state('');
  let email = $state('');
  let preferredLanguage = $state<'en' | 'hi' | 'kn' | 'ta'>('en');
  let themeAppearance = $state<'Light' | 'Dark' | 'System'>('Light');
  let preferredWindow = $state('early_morning');
  let irrigationReminders = $state(true);

  // Farm Brief preferences
  let briefTimezone = $state('Asia/Kolkata');
  let morningBriefTime = $state('06:30');
  let eveningBriefEnabled = $state(true);
  let eveningBriefTime = $state('18:30');
  let eventUpdatesEnabled = $state(true);
  let voiceReadoutEnabled = $state(false);
  let detailLevel = $state<'concise' | 'detailed'>('concise');
  let preferredFieldIDs = $state<number[]>([]);
  let fields = $state<Field[]>([]);
  let feedbackConsent = $state(false);

  let loading = $state(true);
  let saving = $state(false);
  let savedMessage = $state('');
  let error = $state('');

  const TIMEZONES = [
    'Asia/Kolkata',
    'Asia/Colombo',
    'UTC',
    'Europe/Rome',
    'America/New_York'
  ];

  onMount(async () => {
    if (typeof document !== 'undefined') {
      themeAppearance = document.documentElement.classList.contains('dark') ? 'Dark' : 'Light';
    }
    try {
      const [profile, prefs, briefPrefs, fieldList, opsConsent] = await Promise.all([
        api.get<Profile>('/api/v1/auth/me'),
        api.get<any>('/api/v1/irrigation/preferences').catch(() => null),
        api.get<BriefPreferences>('/api/v1/brief/preferences').catch(() => null),
        api.get<Field[]>('/api/v1/fields/').catch(() => []),
        api.get<{ telemetry_feedback_consent: boolean }>('/api/v1/ops/consent').catch(() => null)
      ]);
      if (opsConsent) feedbackConsent = !!opsConsent.telemetry_feedback_consent;
      if (profile) {
        fullName = profile.full_name || '';
        email = profile.email || '';
        preferredLanguage = (profile.preferred_language as any) || 'en';
        if (profile.theme_preference) {
          const pref = profile.theme_preference.toLowerCase();
          themeAppearance = pref === 'dark' ? 'Dark' : 'Light';
          document.documentElement.classList.toggle('dark', pref === 'dark');
        }
      }
      if (prefs) {
        if (prefs.preferred_time_window) preferredWindow = prefs.preferred_time_window;
        if (typeof prefs.alert_on_irrigation_due === 'boolean') irrigationReminders = prefs.alert_on_irrigation_due;
      }
      if (briefPrefs) {
        briefTimezone = briefPrefs.timezone || 'Asia/Kolkata';
        morningBriefTime = briefPrefs.morning_brief_time || '06:30';
        eveningBriefEnabled = briefPrefs.evening_brief_enabled ?? true;
        eveningBriefTime = briefPrefs.evening_brief_time || '18:30';
        eventUpdatesEnabled = briefPrefs.event_updates_enabled ?? true;
        voiceReadoutEnabled = briefPrefs.voice_readout_enabled ?? false;
        detailLevel = briefPrefs.detail_level === 'detailed' ? 'detailed' : 'concise';
        preferredFieldIDs = Array.isArray(briefPrefs.preferred_field_ids) ? briefPrefs.preferred_field_ids : [];
      }
      fields = Array.isArray(fieldList) ? fieldList : [];
    } catch (err: any) {
      error = err instanceof ApiError ? err.message : 'Unable to load settings.';
    } finally {
      loading = false;
    }
  });

  function applyTheme(val: 'Light' | 'Dark' | 'System') {
    themeAppearance = val;
    const isDark =
      val === 'Dark' || (val === 'System' && window.matchMedia('(prefers-color-scheme: dark)').matches);
    document.documentElement.classList.toggle('dark', isDark);
    try {
      localStorage.setItem('theme', isDark ? 'dark' : 'light');
    } catch {}
  }

  function toggleFieldFocus(fieldId: number) {
    if (preferredFieldIDs.includes(fieldId)) {
      preferredFieldIDs = preferredFieldIDs.filter((id) => id !== fieldId);
    } else {
      preferredFieldIDs = [...preferredFieldIDs, fieldId];
    }
  }

  async function handleSave(e: Event) {
    e.preventDefault();
    saving = true;
    error = '';
    savedMessage = '';
    try {
      const updated = await api.patch<Profile>('/api/v1/auth/me', {
        full_name: fullName.trim(),
        preferred_language: preferredLanguage,
        theme_preference: themeAppearance.toLowerCase()
      });
      await Promise.all([
        api.put('/api/v1/irrigation/preferences', {
          preferred_time_window: preferredWindow,
          alert_on_irrigation_due: irrigationReminders
        }),
        api.put('/api/v1/brief/preferences', {
          timezone: briefTimezone,
          morning_brief_time: morningBriefTime,
          evening_brief_enabled: eveningBriefEnabled,
          evening_brief_time: eveningBriefTime,
          preferred_field_ids: preferredFieldIDs,
          event_updates_enabled: eventUpdatesEnabled,
          voice_readout_enabled: voiceReadoutEnabled,
          detail_level: detailLevel
        }),
        api.put('/api/v1/ops/consent', {
          telemetry_feedback_consent: feedbackConsent
        })
      ]);
      if (updated?.preferred_language) {
        setLanguage(updated.preferred_language as any);
      }
      savedMessage =
        preferredLanguage === 'hi'
          ? 'सेटिंग्स और फार्म ब्रीफ प्राथमिकताएं सहेजी गईं।'
          : preferredLanguage === 'kn'
            ? 'ಸೆಟ್ಟಿಂಗ್‌ಗಳು ಮತ್ತು ಹೊಲದ ಸಂಕ್ಷಿಪ್ತ ಆದ್ಯತೆಗಳನ್ನು ಉಳಿಸಲಾಗಿದೆ.'
            : preferredLanguage === 'ta'
              ? 'அமைப்புகள் மற்றும் பண்ணை சுருக்க விருப்பங்கள் சேமிக்கப்பட்டன.'
              : 'Settings and Farm Brief preferences saved.';
    } catch (err: any) {
      error = err instanceof ApiError ? err.message : 'Failed to save preferences.';
    } finally {
      saving = false;
    }
  }

  function handleSignOut() {
    clearAuthSession();
    window.location.href = '/login';
  }
</script>

<svelte:head>
  <title>Settings - Verdant</title>
</svelte:head>

<div class="mx-auto max-w-3xl space-y-6 v-settle" data-loaded={String(!loading)}>
  <div class="flex flex-wrap items-end justify-between gap-4 pb-4 border-b border-[var(--border-hairline)]">
    <div>
      <h1 class="font-editorial text-[28px] sm:text-[32px] font-medium tracking-[-0.02em] text-[var(--text-primary)] leading-tight">
        {$currentLanguage === 'hi' ? 'सेटिंग्स' : $currentLanguage === 'kn' ? 'ಸೆಟ್ಟಿಂಗ್‌ಗಳು' : 'Settings'}
      </h1>
      <p class="text-[14px] text-[var(--text-secondary)] mt-1">
        {$currentLanguage === 'hi'
          ? 'किसान प्रोफ़ाइल, फार्म ब्रीफ समय, भाषा और थीम'
          : $currentLanguage === 'kn'
            ? 'ರೈತರ ವಿವರ, ಫಾರ್ಮ್ ಬ್ರೀಫ್ ಸಮಯ, ಭಾಷೆ ಮತ್ತು ಥೀಮ್'
            : 'Farmer profile, Farm Brief schedule, language, and theme'}
      </p>
    </div>

    <a href="/settings/diagnostics" class="v-btn-secondary v-press min-h-[42px] px-3.5 text-[13.5px]">
      <Icon name="cpu" size={14} />
      <span>{$currentLanguage === 'hi' ? 'सिस्टम स्थिति' : $currentLanguage === 'kn' ? 'ಸಿಸ್ಟಮ್ ಸ್ಥಿತಿ' : 'System status'}</span>
    </a>
  </div>

  {#if error}
    <div role="alert" class="rounded-lg border border-[color-mix(in_srgb,var(--status-danger-text)_30%,transparent)] bg-[var(--status-danger-bg)] p-3.5 text-[14px] text-[var(--status-danger-text)]">
      {error}
    </div>
  {/if}

  {#if savedMessage}
    <div class="rounded-lg border border-[color-mix(in_srgb,var(--status-ok-text)_30%,transparent)] bg-[var(--status-ok-bg)] p-3.5 text-[14px] text-[var(--status-ok-text)]">
      {savedMessage}
    </div>
  {/if}

  {#if loading}
    <div class="v-card h-64 bg-[var(--bg-raised)]"></div>
  {:else}
    <!-- Farmer Profile Header Card (Mockup 10) -->
    <div class="v-card p-4 sm:p-5 flex items-center gap-4">
      <div class="w-12 h-12 rounded-full bg-[var(--accent)] text-[var(--accent-fg)] flex items-center justify-center shrink-0">
        <span class="font-editorial text-[22px] font-medium leading-none uppercase">
          {(fullName || email || 'F').trim().charAt(0)}
        </span>
      </div>
      <div class="min-w-0">
        <p class="text-[16px] font-semibold text-[var(--text-primary)] truncate">{fullName || email}</p>
        <p class="text-[13.5px] text-[var(--text-secondary)] truncate">
          {email} · {fields.length} {$currentLanguage === 'hi' ? 'खेत' : $currentLanguage === 'kn' ? 'ಹೊಲಗಳು' : fields.length === 1 ? 'field' : 'fields'}
        </p>
      </div>
    </div>

    <form onsubmit={handleSave} class="space-y-5">
      <!-- LANGUAGE & VOICE -->
      <section class="v-card p-5 space-y-4">
        <span class="font-mono text-[11.5px] font-semibold tracking-wider text-[var(--text-muted)] block">
          {$currentLanguage === 'hi' ? 'भाषा और आवाज़' : $currentLanguage === 'kn' ? 'ಭಾಷೆ ಮತ್ತು ಧ್ವನಿ' : 'LANGUAGE & VOICE'}
        </span>

        <div class="grid grid-cols-1 sm:grid-cols-2 gap-4 items-center">
          <div>
            <label for="st-lang" class="block text-[13.5px] font-medium text-[var(--text-primary)] mb-1">
              {$currentLanguage === 'hi' ? 'ऐप की भाषा' : $currentLanguage === 'kn' ? 'ಅಪ್ಲಿಕೇಶನ್ ಭಾಷೆ' : 'App language'}
            </label>
            <select id="st-lang" bind:value={preferredLanguage} class="v-input min-h-[46px]">
              <option value="en">English</option>
              <option value="hi">हिंदी (Hindi)</option>
              <option value="kn">ಕನ್ನಡ (Kannada)</option>
              <option value="ta">தமிழ் (Tamil)</option>
            </select>
          </div>

          <label class="flex items-start gap-3 p-3 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-raised)] cursor-pointer min-h-[56px]">
            <input type="checkbox" bind:checked={voiceReadoutEnabled} class="h-5 w-5 accent-[var(--accent)] mt-0.5 shrink-0" />
            <div>
              <span class="text-[14px] font-medium text-[var(--text-primary)] block">
                {$currentLanguage === 'hi' ? 'बोलकर उत्तर और ब्रीफ' : $currentLanguage === 'kn' ? 'ಧ್ವನಿ ಉತ್ತರಗಳು' : 'Voice replies & spoken brief'}
              </span>
              <span class="text-[12.5px] text-[var(--text-secondary)] block">
                {$currentLanguage === 'hi' ? 'वर्दंट के जवाब सुनने का विकल्प चालू रखें' : $currentLanguage === 'kn' ? 'ವರ್ಡಾಂಟ್ ಉತ್ತರಗಳನ್ನು ಜೋರಾಗಿ ಓದಿ' : 'Enable audio playback for Ask Verdant & Farm Brief'}
              </span>
            </div>
          </label>
        </div>
      </section>

      <!-- DISPLAY & ACCOUNT -->
      <section class="v-card p-5 space-y-4">
        <span class="font-mono text-[11.5px] font-semibold tracking-wider text-[var(--text-muted)] block">
          {$currentLanguage === 'hi' ? 'डिस्प्ले और प्रोफ़ाइल' : $currentLanguage === 'kn' ? 'ಪ್ರದರ್ಶನ ಮತ್ತು ವಿವರ' : 'DISPLAY & PROFILE'}
        </span>

        <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
          <div>
            <label for="st-name" class="block text-[13.5px] font-medium text-[var(--text-primary)] mb-1">
              {$currentLanguage === 'hi' ? 'पूरा नाम' : $currentLanguage === 'kn' ? 'ಪೂರ್ಣ ಹೆಸರು' : 'Full name'}
            </label>
            <input id="st-name" type="text" required bind:value={fullName} class="v-input min-h-[46px]" />
          </div>

          <div>
            <label for="st-theme" class="block text-[13.5px] font-medium text-[var(--text-primary)] mb-1">
              {$currentLanguage === 'hi' ? 'थीम (रंग मोड)' : $currentLanguage === 'kn' ? 'ಥೀಮ್' : 'Theme'}
            </label>
            <select
              id="st-theme"
              value={themeAppearance}
              onchange={(e) => applyTheme((e.target as HTMLSelectElement).value as any)}
              class="v-input min-h-[46px]"
            >
              <option value="Light">Warm Light (Outdoor)</option>
              <option value="Dark">Dark</option>
              <option value="System">System</option>
            </select>
          </div>

          <div>
            <label for="st-win" class="block text-[13.5px] font-medium text-[var(--text-primary)] mb-1">
              {$currentLanguage === 'hi' ? 'पसंदीदा सिंचाई समय' : $currentLanguage === 'kn' ? 'ನೀರಾವರಿ ಆದ್ಯತೆಯ ಸಮಯ' : 'Preferred watering time'}
            </label>
            <select id="st-win" bind:value={preferredWindow} class="v-input min-h-[46px]">
              <option value="early_morning">Early morning (05:30–08:30)</option>
              <option value="evening">Evening (17:00–20:00)</option>
              <option value="night">Night / Off-peak</option>
            </select>
          </div>

          <div>
            <label for="st-email" class="block text-[13.5px] font-medium text-[var(--text-primary)] mb-1">
              {$currentLanguage === 'hi' ? 'ईमेल' : $currentLanguage === 'kn' ? 'ಇಮೇಲ್' : 'Email'}
            </label>
            <input id="st-email" type="email" disabled value={email} class="v-input min-h-[46px] opacity-70" />
          </div>
        </div>
      </section>

      <!-- FARM BRIEF & ALERTS -->
      <section class="v-card p-5 space-y-4">
        <span class="font-mono text-[11.5px] font-semibold tracking-wider text-[var(--text-muted)] block">
          {$currentLanguage === 'hi' ? 'फार्म ब्रीफ और अलर्ट' : $currentLanguage === 'kn' ? 'ಫಾರ್ಮ್ ಬ್ರೀಫ್ ಮತ್ತು ಎಚ್ಚರಿಕೆಗಳು' : 'FARM BRIEF & ALERTS'}
        </span>

        <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
          <div>
            <label for="st-tz" class="block text-[13.5px] font-medium text-[var(--text-primary)] mb-1">Timezone</label>
            <select id="st-tz" bind:value={briefTimezone} class="v-input min-h-[46px]">
              {#each TIMEZONES as tz}
                <option value={tz}>{tz}</option>
              {/each}
            </select>
          </div>

          <div>
            <label for="st-detail" class="block text-[13.5px] font-medium text-[var(--text-primary)] mb-1">Explanation detail</label>
            <select id="st-detail" bind:value={detailLevel} class="v-input min-h-[46px]">
              <option value="concise">Concise (quick summary first)</option>
              <option value="detailed">Detailed (include moisture chart open)</option>
            </select>
          </div>

          <div>
            <label for="st-morning" class="block text-[13.5px] font-medium text-[var(--text-primary)] mb-1">Morning brief time</label>
            <input id="st-morning" type="time" bind:value={morningBriefTime} class="v-input min-h-[46px]" />
          </div>

          <div>
            <label for="st-evening" class="block text-[13.5px] font-medium text-[var(--text-primary)] mb-1">Evening wrap-up time</label>
            <input id="st-evening" type="time" disabled={!eveningBriefEnabled} bind:value={eveningBriefTime} class="v-input min-h-[46px] disabled:opacity-50" />
          </div>
        </div>

        <div class="grid grid-cols-1 sm:grid-cols-3 gap-3 pt-1">
          <label class="flex items-center gap-2.5 text-[14px] text-[var(--text-primary)] cursor-pointer min-h-[44px]">
            <input id="st-alert" type="checkbox" bind:checked={irrigationReminders} class="h-5 w-5 accent-[var(--accent)]" />
            <span>Watering reminders</span>
          </label>
          <label class="flex items-center gap-2.5 text-[14px] text-[var(--text-primary)] cursor-pointer min-h-[44px]">
            <input type="checkbox" bind:checked={eveningBriefEnabled} class="h-5 w-5 accent-[var(--accent)]" />
            <span>Evening wrap-up</span>
          </label>
          <label class="flex items-center gap-2.5 text-[14px] text-[var(--text-primary)] cursor-pointer min-h-[44px]">
            <input type="checkbox" bind:checked={eventUpdatesEnabled} class="h-5 w-5 accent-[var(--accent)]" />
            <span>Timeline updates</span>
          </label>
        </div>

        <label class="flex items-start gap-3 p-3 rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-raised)] cursor-pointer min-h-[52px]">
          <input type="checkbox" bind:checked={feedbackConsent} class="h-5 w-5 accent-[var(--accent)] mt-0.5 shrink-0" />
          <div>
            <span class="text-[13.5px] font-medium text-[var(--text-primary)] block">
              Consent to share anonymized feedback outcomes
            </span>
            <span class="text-[12px] text-[var(--text-secondary)] block">
              Optional: allow Verdant to use your explicit helpful/outcome ratings to evaluate model accuracy and drift.
            </span>
          </div>
        </label>

        {#if fields.length > 0}
          <div class="space-y-2 pt-2 border-t border-[var(--border-hairline)]">
            <p class="text-[13.5px] font-medium text-[var(--text-primary)]">
              Focus fields in Farm Brief
              <span class="font-normal text-[var(--text-muted)]">(leave all unselected to include every field)</span>
            </p>
            <div class="flex flex-wrap gap-2">
              {#each fields as f}
                {@const active = preferredFieldIDs.includes(f.id)}
                <button
                  type="button"
                  onclick={() => toggleFieldFocus(f.id)}
                  class="v-press min-h-[42px] px-3.5 py-1.5 rounded-full border text-[13.5px] font-medium cursor-pointer transition-colors {active
                    ? 'bg-[var(--accent)] text-[var(--accent-fg)] border-[var(--accent)]'
                    : 'bg-[var(--bg-raised)] text-[var(--text-primary)] border-[var(--border-hairline)]'}"
                >
                  {f.field_name}
                </button>
              {/each}
            </div>
          </div>
        {/if}
      </section>

      <div class="flex flex-wrap items-center justify-between gap-3 pt-2">
        <button type="button" onclick={handleSignOut} class="v-btn-ghost v-press min-h-[46px] px-4 text-[14px] text-[var(--status-danger-text)]">
          <Icon name="log-out" size={16} />
          <span>{$currentLanguage === 'hi' ? 'लॉग आउट' : $currentLanguage === 'kn' ? 'ಸೈನ್ ಔಟ್' : 'Sign out'}</span>
        </button>

        <button type="submit" disabled={saving} class="v-btn-primary v-press min-h-[48px] px-6 text-[14.5px]">
          {saving ? 'Saving...' : $currentLanguage === 'hi' ? 'बदलाव सहेजें' : $currentLanguage === 'kn' ? 'ಬದಲಾವಣೆಗಳನ್ನು ಉಳಿಸಿ' : 'Save changes'}
        </button>
      </div>
    </form>
  {/if}
</div>
