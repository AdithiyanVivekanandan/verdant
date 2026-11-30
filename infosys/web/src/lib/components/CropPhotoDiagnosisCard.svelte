<script lang="ts">
  import { onMount } from 'svelte';
  import Icon from './Icon.svelte';
  import { api, ApiError } from '$lib/api';
  import { currentLanguage } from '$lib/i18n';

  interface Props {
    fieldId?: number | null;
    cropHint?: string;
    compact?: boolean;
    onDiagnosed?: (diag: any) => void;
  }

  let { fieldId = null, cropHint = '', compact = false, onDiagnosed }: Props = $props();

  let uploading = $state(false);
  let error = $state('');
  let latest = $state<any | null>(null);
  let history = $state<any[]>([]);
  let previewUrl = $state('');
  let fileInput: HTMLInputElement | null = $state(null);
  let feedbackSent = $state<boolean | null>(null);

  let labels = $derived.by(() => {
    if ($currentLanguage === 'ta') {
      return {
        title: 'பயிர் இலை புகைப்பட சோதனை',
        subtitle: 'தெளிவான பகல் வெளிச்சத்தில் பாதிக்கப்பட்ட இலையைப் படம் பிடித்துப் பதிவேற்றவும் (JPEG/PNG/WEBP, 8 MB வரை).',
        btn: 'புகைப்படம் எடு / பதிவேற்று',
        checking: 'படம் சரிபார்க்கப்படுகிறது...',
        retake: 'தெளிவான புதிய படம் எடுக்கவும்',
        confidence: 'நம்பகத்தன்மை',
        qualityOk: 'தரம் சரி',
        qualityWarn: 'புகைப்படத் தரம் குறைவு',
        recent: 'சமீபத்திய சோதனைகள்',
        sizeErr: 'படம் 8 MB க்குள் இருக்க வேண்டும்.'
      };
    }
    if ($currentLanguage === 'hi') {
      return {
        title: 'फसल पत्ती फोटो जाँच',
        subtitle: 'प्रभावित पत्ती की दिन के उजाले में साफ़ तस्वीर अपलोड करें (JPEG/PNG/WEBP, अधिकतम 8 MB)।',
        btn: 'फ़ोटो लें / अपलोड करें',
        checking: 'फ़ोटो की जाँच हो रही है...',
        retake: 'साफ़ फ़ोटो दोबारा लें',
        confidence: 'भरोसा',
        qualityOk: 'गुणवत्ता ठीक',
        qualityWarn: 'गुणवत्ता कम',
        recent: 'हाल की जाँच',
        sizeErr: 'फ़ोटो 8 MB से छोटी होनी चाहिए।'
      };
    }
    if ($currentLanguage === 'kn') {
      return {
        title: 'ಬೆಳೆ ಎಲೆ ಫೋಟೋ ಪರೀಕ್ಷೆ',
        subtitle: 'ಹಗಲಿನ ಬೆಳಕಿನಲ್ಲಿ ಎಲೆಯ ಸ್ಪಷ್ಟ ಫೋಟೋ ಅಪ್‌ಲೋಡ್ ಮಾಡಿ (JPEG/PNG/WEBP, ಗರಿಷ್ಠ 8 MB).',
        btn: 'ಫೋಟೋ ತೆಗೆಯಿರಿ / ಅಪ್‌ಲೋಡ್',
        checking: 'ಫೋಟೋ ಪರಿಶೀಲಿಸಲಾಗುತ್ತಿದೆ...',
        retake: 'ಸ್ಪಷ್ಟ ಫೋಟೋ ಮತ್ತೆ ತೆಗೆಯಿರಿ',
        confidence: 'ವಿಶ್ವಾಸಾರ್ಹತೆ',
        qualityOk: 'ಗುಣಮಟ್ಟ ಸರಿ',
        qualityWarn: 'ಗುಣಮಟ್ಟ ಕಡಿಮೆ',
        recent: 'ಇತ್ತೀಚಿನ ಪರೀಕ್ಷೆಗಳು',
        sizeErr: 'ಫೋಟೋ ಗಾತ್ರ 8 MB ಒಳಗಿರಬೇಕು.'
      };
    }
    return {
      title: 'Crop Leaf Photo Diagnosis',
      subtitle: 'Upload a sharp daylight close-up of affected leaves (JPEG, PNG or WEBP, max 8 MB).',
      btn: 'Take or upload leaf photo',
      checking: 'Checking photo quality & symptoms...',
      retake: 'Retake clearer photo',
      confidence: 'Confidence',
      qualityOk: 'Quality OK',
      qualityWarn: 'Quality issue',
      recent: 'Recent photo checks',
      sizeErr: 'Photo must be 8 MB or smaller.'
    };
  });

  async function loadHistory() {
    try {
      const qs = fieldId ? `?field_id=${fieldId}&limit=3` : '?limit=3';
      const res = await api.get<{ diagnoses: any[] }>(`/api/v1/vision/diagnoses${qs}`);
      history = Array.isArray(res?.diagnoses) ? res.diagnoses : [];
      if (!latest && history.length > 0 && !compact) {
        latest = history[0];
      }
    } catch {}
  }

  onMount(() => {
    loadHistory();
  });

  async function handleFileSelect(e: Event) {
    const input = e.target as HTMLInputElement;
    const file = input.files?.[0];
    if (!file) return;
    error = '';
    if (file.size > 8 * 1024 * 1024) {
      error = labels.sizeErr;
      input.value = '';
      return;
    }

    if (previewUrl) URL.revokeObjectURL(previewUrl);
    previewUrl = URL.createObjectURL(file);
    uploading = true;

    try {
      const fd = new FormData();
      fd.append('image', file);
      if (fieldId) fd.append('field_id', String(fieldId));
      if (cropHint) fd.append('crop', cropHint);
      fd.append('language', $currentLanguage);

      const res = await api.postForm<any>('/api/v1/vision/diagnose', fd, { timeoutMs: 25000 });
      latest = res;
      feedbackSent = null;
      await loadHistory();
      onDiagnosed?.(res);
    } catch (err: any) {
      error = err instanceof ApiError ? err.message : 'Photo diagnosis failed.';
    } finally {
      uploading = false;
      input.value = '';
    }
  }
</script>

<div class="space-y-3">
  <div class="flex flex-wrap items-center justify-between gap-2">
    <div class="min-w-0">
      <h3 class="text-[14.5px] font-semibold text-[var(--text-primary)]">{labels.title}</h3>
      <p class="text-[12.5px] text-[var(--text-secondary)] mt-0.5">{labels.subtitle}</p>
    </div>

    <input
      bind:this={fileInput}
      type="file"
      accept="image/jpeg,image/png,image/webp"
      capture="environment"
      onchange={handleFileSelect}
      class="sr-only"
      aria-label={labels.btn}
    />
    <button
      type="button"
      disabled={uploading}
      onclick={() => fileInput?.click()}
      class="v-btn-secondary v-press min-h-[44px] px-3.5 text-[13px] shrink-0"
    >
      <Icon name="camera" size={16} />
      <span>{uploading ? labels.checking : labels.btn}</span>
    </button>
  </div>

  {#if error}
    <div role="alert" class="rounded-lg border border-[color-mix(in_srgb,var(--status-danger-text)_30%,transparent)] bg-[var(--status-danger-bg)] p-3 text-[13px] text-[var(--status-danger-text)]">
      {error}
    </div>
  {/if}

  {#if latest}
    <div class="rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-page)] p-3.5 space-y-2.5">
      <div class="flex flex-wrap items-start gap-3">
        {#if previewUrl}
          <img src={previewUrl} alt={latest.detected_crop || 'Leaf sample'} class="h-16 w-16 rounded-lg object-cover border border-[var(--border-hairline)] shrink-0" />
        {/if}

        <div class="min-w-0 flex-1 space-y-1">
          <div class="flex flex-wrap items-center gap-1.5">
            <span class="rounded-full px-2.5 py-0.5 text-[11px] font-semibold {latest.quality_passed ? 'bg-[var(--status-ok-bg)] text-[var(--status-ok-text)]' : 'bg-[var(--status-warn-bg)] text-[var(--status-warn-text)]'}">
              {latest.quality_passed ? labels.qualityOk : labels.qualityWarn}
            </span>
            {#if latest.confidence > 0}
              <span class="font-mono text-[11.5px] text-[var(--text-muted)]">
                {labels.confidence}: {Math.round(latest.confidence * 100)}%
              </span>
            {/if}
          </div>

          <p class="text-[14.5px] font-semibold text-[var(--text-primary)] break-words">
            {latest.primary_issue}
          </p>
        </div>
      </div>

      <p class="text-[13px] text-[var(--text-secondary)] whitespace-pre-line leading-relaxed">
        {latest.advisory_summary}
      </p>

      {#if latest.insufficient_evidence}
        <button
          type="button"
          onclick={() => fileInput?.click()}
          class="v-btn-secondary min-h-[40px] px-3 text-[12.5px]"
        >
          <Icon name="camera" size={14} />
          <span>{labels.retake}</span>
        </button>
      {:else if latest.citations?.length}
        <div class="flex flex-wrap gap-1.5 pt-1">
          {#each latest.citations as cit}
            <a
              href={cit.url}
              target="_blank"
              rel="noopener noreferrer"
              class="inline-flex items-center gap-1 rounded-full border border-[var(--border-hairline)] bg-[var(--bg-raised)] px-2.5 py-1 text-[11.5px] font-medium text-[var(--accent)] hover:border-[var(--accent)]"
            >
              <Icon name="check-circle" size={11} />
              <span>{cit.source_org}</span>
            </a>
          {/each}
        </div>
      {/if}

      <div class="flex flex-wrap items-center justify-between gap-2 pt-2 border-t border-[var(--border-hairline)] text-[12px]">
        <span class="text-[var(--text-muted)]">
          {#if feedbackSent !== null}
            Feedback saved — thank you.
          {:else}
            Was this photo check helpful?
          {/if}
        </span>
        {#if feedbackSent === null}
          <div class="flex items-center gap-1.5">
            <button
              type="button"
              onclick={async () => {
                feedbackSent = true;
                await api.post('/api/v1/ops/feedback', { field_id: fieldId || null, target_type: 'vision_diagnosis', target_id: String(latest.id || ''), rating_helpful: true, outcome_status: 'improved' }).catch(() => {});
              }}
              class="rounded-md border border-[var(--border-hairline)] px-2.5 py-1 text-[var(--text-primary)] hover:border-[var(--accent)] cursor-pointer"
            >
              Helpful
            </button>
            <button
              type="button"
              onclick={async () => {
                feedbackSent = false;
                await api.post('/api/v1/ops/feedback', { field_id: fieldId || null, target_type: 'vision_diagnosis', target_id: String(latest.id || ''), rating_helpful: false, outcome_status: 'rejected' }).catch(() => {});
              }}
              class="rounded-md border border-[var(--border-hairline)] px-2.5 py-1 text-[var(--text-secondary)] hover:border-[var(--status-danger-text)] cursor-pointer"
            >
              Unclear
            </button>
          </div>
        {/if}
      </div>
    </div>
  {/if}

  {#if !compact && history.length > 1}
    <div class="space-y-1.5 pt-1">
      <p class="text-[12px] font-semibold text-[var(--text-muted)] uppercase tracking-wider">{labels.recent}</p>
      {#each history.slice(0, 3) as item}
        <div class="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-[var(--border-hairline)] px-3 py-2 text-[12.5px]">
          <span class="font-medium text-[var(--text-primary)] truncate max-w-[200px]">{item.primary_issue}</span>
          <span class="font-mono text-[11.5px] text-[var(--text-muted)]">
            {item.insufficient_evidence ? 'Retake needed' : `${Math.round((item.confidence || 0) * 100)}%`}
          </span>
        </div>
      {/each}
    </div>
  {/if}
</div>
