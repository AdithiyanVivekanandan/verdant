<script lang="ts">
  import Icon from './Icon.svelte';
  import { api, ApiError } from '$lib/api';
  import type { IrrigationSchedule, FieldSummary } from '$lib/types';

  interface Props {
    entries?: IrrigationSchedule[];
    onChanged?: () => void;
    emptyTitle?: string;
    emptyDescription?: string;
    showDate?: boolean;
    fieldStatuses?: FieldSummary[];
  }

  let {
    entries = [],
    onChanged,
    emptyTitle,
    emptyDescription,
    showDate = false,
    fieldStatuses = []
  }: Props = $props();

  let busyId: number | null = $state(null);
  let error = $state('');
  let completingId: number | null = $state(null);
  let volumeDraft: Record<number, string> = $state({});
  let durationDraft: Record<number, string> = $state({});

  async function run(action: () => Promise<unknown>) {
    error = '';
    try {
      await action();
      onChanged?.();
    } catch (err: any) {
      error = err instanceof ApiError ? err.message : err?.message || 'Operation failed. Please try again.';
    }
  }

  async function accept(entry: IrrigationSchedule) {
    busyId = entry.id;
    await run(() => api.post(`/api/v1/irrigation/schedule/${entry.id}/accept`));
    busyId = null;
  }

  async function skip(entry: IrrigationSchedule) {
    busyId = entry.id;
    await run(() => api.post(`/api/v1/irrigation/schedule/${entry.id}/skip`, { reason: 'Skipped by farmer' }));
    busyId = null;
  }

  async function complete(entry: IrrigationSchedule) {
    busyId = entry.id;
    const rawVolume = volumeDraft[entry.id];
    const rawDuration = durationDraft[entry.id];
    await run(() =>
      api.post(`/api/v1/irrigation/schedule/${entry.id}/complete`, {
        actual_volume_litres: rawVolume === undefined || rawVolume === '' ? null : Number(rawVolume),
        actual_duration_minutes: rawDuration === undefined || rawDuration === '' ? null : Number(rawDuration)
      })
    );
    busyId = null;
    completingId = null;
  }

  function priorityBadgeClass(priority: string) {
    if (priority === 'high' || priority === 'critical') {
      return 'bg-[var(--status-danger-bg)] text-[var(--status-danger-text)]';
    }
    if (priority === 'medium') {
      return 'bg-[var(--status-warn-bg)] text-[var(--status-warn-text)]';
    }
    return 'bg-[var(--status-neutral-bg)] text-[var(--status-neutral-text)]';
  }

  function statusBadgeClass(status: string) {
    if (status === 'accepted' || status === 'completed') {
      return 'bg-[var(--status-ok-bg)] text-[var(--status-ok-text)]';
    }
    if (status === 'pending') {
      return 'bg-[var(--status-warn-bg)] text-[var(--status-warn-text)]';
    }
    return 'bg-[var(--status-neutral-bg)] text-[var(--status-neutral-text)]';
  }
</script>

{#if entries.length === 0}
  <div class="v-card py-10 px-6 text-center space-y-2.5">
    <div class="mx-auto flex h-10 w-10 items-center justify-center rounded-lg bg-[var(--accent-soft)] text-[var(--accent)]">
      <Icon name="calendar-check" size={20} />
    </div>
    <h3 class="text-[14px] font-semibold text-[var(--text-primary)]">
      {emptyTitle || 'No irrigation scheduled for today'}
    </h3>
    <p class="text-[12.5px] text-[var(--text-secondary)] max-w-md mx-auto">
      {emptyDescription || 'Fields currently maintain adequate soil moisture or lack fresh readings for automated volume scheduling.'}
    </p>
  </div>
{:else}
  <div class="space-y-3">
    {#if error}
      <div role="alert" class="rounded-lg border border-[var(--status-danger-text)]/30 bg-[var(--status-danger-bg)] px-3.5 py-2.5 text-[12.5px] font-medium text-[var(--status-danger-text)] flex items-center gap-2">
        <Icon name="alert-triangle" size={15} />
        <span>{error}</span>
      </div>
    {/if}

    <div class="v-card divide-y divide-[var(--border-hairline)] overflow-hidden">
      {#each entries as entry}
        {@const busy = busyId === entry.id}
        {@const isCompleting = completingId === entry.id}
        {@const actionable = entry.status === 'pending' || entry.status === 'accepted'}
        {@const fieldStatus = fieldStatuses.find((f) => f.id === entry.field_id)}

        <div class="p-4 sm:p-5 space-y-3 hover:bg-[var(--bg-raised)]/40 transition-colors">
          <div class="flex flex-col sm:flex-row sm:items-start justify-between gap-3">
            <div class="space-y-1.5 min-w-0">
              <div class="flex flex-wrap items-center gap-2">
                <a href="/fields/{entry.field_id}" class="text-[14px] font-semibold text-[var(--text-primary)] hover:text-[var(--accent)] hover:underline">
                  {entry.field_name || `Field ${entry.field_id}`}
                </a>
                <span class="px-2 py-0.5 rounded text-[11px] font-medium {priorityBadgeClass(entry.priority)}">
                  {entry.priority} priority
                </span>
                <span class="px-2 py-0.5 rounded text-[11px] font-medium {statusBadgeClass(entry.status)}">
                  {entry.status}
                </span>
                {#if showDate && entry.scheduled_date}
                  <span class="text-[11.5px] font-mono text-[var(--text-muted)]">· {entry.scheduled_date}</span>
                {/if}
              </div>

              {#if entry.reason}
                <p class="text-[12.5px] text-[var(--text-secondary)] leading-relaxed max-w-2xl">
                  {entry.reason}
                </p>
              {/if}

              {#if fieldStatus}
                <p class="text-[11.5px] text-[var(--text-muted)] font-mono tabular-nums">
                  Moisture: {fieldStatus.latest_moisture != null ? `${fieldStatus.latest_moisture.toFixed(1)}%` : 'None'}
                  {#if fieldStatus.last_updated}
                    · {new Date(fieldStatus.last_updated).toLocaleDateString()}
                  {/if}
                </p>
              {/if}
            </div>

            <div class="text-left sm:text-right shrink-0">
              <div class="text-[15px] font-semibold font-mono tabular-nums text-[var(--text-primary)]">
                {entry.estimated_volume_litres == null ? 'None calculated' : `${Math.round(entry.estimated_volume_litres).toLocaleString()} L`}
              </div>
              <div class="flex items-center gap-2 sm:justify-end text-[11.5px] text-[var(--text-muted)] mt-0.5 font-mono tabular-nums">
                {#if entry.estimated_duration_minutes != null}
                  <span class="inline-flex items-center gap-1">
                    <Icon name="clock" size={12} />
                    <span>{entry.estimated_duration_minutes} min</span>
                  </span>
                {/if}
                {#if entry.recommended_start_time}
                  <span class="text-[var(--accent)]">
                    {entry.recommended_start_time}{entry.recommended_window_end ? `–${entry.recommended_window_end}` : ''}
                  </span>
                {/if}
              </div>
            </div>
          </div>

          {#if entry.status === 'completed'}
            <div class="inline-flex items-center gap-2 text-[12px] font-medium text-[var(--status-ok-text)] bg-[var(--status-ok-bg)] px-2.5 py-1 rounded">
              <Icon name="check-circle" size={14} />
              <span class="font-mono tabular-nums">
                Delivered: {entry.actual_volume_litres != null ? `${entry.actual_volume_litres.toLocaleString()} L` : 'Recorded'}
              </span>
            </div>
          {/if}

          {#if actionable}
            <div class="pt-2.5 flex flex-wrap items-center justify-between gap-3 border-t border-[var(--border-hairline)]">
              {#if isCompleting}
                <div class="flex flex-wrap items-end gap-3 w-full bg-[var(--bg-raised)] p-3 rounded-lg border border-[var(--border-hairline)]">
                  <div class="space-y-1">
                    <label for="vol-{entry.id}" class="block text-[11.5px] font-medium text-[var(--text-secondary)]">Actual volume (L)</label>
                    <input
                      id="vol-{entry.id}"
                      type="number"
                      placeholder="e.g. 1200"
                      bind:value={volumeDraft[entry.id]}
                      class="v-input w-36 py-1.5 text-[12.5px]"
                    />
                  </div>
                  <div class="space-y-1">
                    <label for="dur-{entry.id}" class="block text-[11.5px] font-medium text-[var(--text-secondary)]">Actual duration (min)</label>
                    <input
                      id="dur-{entry.id}"
                      type="number"
                      placeholder="e.g. 45"
                      bind:value={durationDraft[entry.id]}
                      class="v-input w-36 py-1.5 text-[12.5px]"
                    />
                  </div>
                  <div class="flex flex-wrap items-center gap-2">
                    <button type="button" disabled={busy} onclick={() => complete(entry)} class="v-btn-primary min-h-[42px] text-[13px] px-3.5">
                      <Icon name="check" size={14} />
                      <span>Save watering</span>
                    </button>
                    <button type="button" onclick={() => (completingId = null)} class="v-btn-secondary min-h-[42px] text-[13px] px-3.5">
                      Cancel
                    </button>
                  </div>
                </div>
              {:else}
                <div class="flex flex-wrap items-center gap-2">
                  {#if entry.status === 'pending'}
                    <button type="button" disabled={busy} onclick={() => accept(entry)} class="v-btn-primary min-h-[42px] text-[13px] px-3.5">
                      <Icon name="check" size={14} />
                      <span>Approve</span>
                    </button>
                  {/if}
                  <button type="button" disabled={busy} onclick={() => (completingId = entry.id)} class="v-btn-secondary min-h-[42px] text-[13px] px-3.5">
                    <Icon name="droplets" size={14} />
                    <span>Mark watered</span>
                  </button>
                  <button type="button" disabled={busy} onclick={() => skip(entry)} class="v-btn-ghost min-h-[42px] text-[13px] px-3">
                    Skip
                  </button>
                </div>
              {/if}

              {#if entry.confidence != null}
                <div class="text-[11.5px] text-[var(--text-muted)] font-mono tabular-nums">
                  Confidence {Math.round(entry.confidence * 100)}%
                  {#if entry.model_version}
                    · {entry.model_version}
                  {/if}
                </div>
              {/if}
            </div>
          {/if}
        </div>
      {/each}
    </div>
  </div>
{/if}
