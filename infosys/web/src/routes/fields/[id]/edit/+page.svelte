<script lang="ts">
  import { onMount } from 'svelte';
  import { page } from '$app/stores';
  import { goto } from '$app/navigation';
  import Icon from '$lib/components/Icon.svelte';
  import { api, ApiError } from '$lib/api';
  import type { Field } from '$lib/types';

  const CROPS = ['Rice', 'Wheat', 'Maize', 'Cotton', 'Sugarcane', 'Tomato', 'Zucchini', 'Ragi', 'Other'];
  const SOILS = ['Red soil', 'Black soil', 'Loamy soil', 'Sandy soil', 'Clay soil', 'Clay Loam', 'Sandy Loam'];
  const STAGES = ['Seedling', 'Vegetative', 'Flowering', 'Fruiting / Grain formation', 'Maturity', 'Harvest'];

  const id = $derived(Number($page.params.id));
  let form = $state({
    field_name: '',
    farmer_name: '',
    location: '',
    village: '',
    district: '',
    state: '',
    latitude: '',
    longitude: '',
    area_acres: '',
    crop_type: 'Rice',
    soil_type: 'Loamy soil',
    growth_stage: 'Vegetative',
    sowing_date: ''
  });

  let loading = $state(true);
  let saving = $state(false);
  let error = $state('');

  onMount(async () => {
    try {
      const data = await api.get<Field>(`/api/v1/fields/${id}`);
      form = {
        field_name: data.field_name || '',
        farmer_name: data.farmer_name || '',
        location: data.location || '',
        village: data.village || '',
        district: data.district || '',
        state: data.state || '',
        latitude: data.latitude == null ? '' : String(data.latitude),
        longitude: data.longitude == null ? '' : String(data.longitude),
        area_acres: String(data.area_acres || ''),
        crop_type: data.crop_type || 'Rice',
        soil_type: data.soil_type || 'Loamy soil',
        growth_stage: data.growth_stage || 'Vegetative',
        sowing_date: data.sowing_date ? data.sowing_date.slice(0, 10) : ''
      };
    } catch (err: any) {
      error = err instanceof ApiError ? err.message : 'Unable to load field.';
    } finally {
      loading = false;
    }
  });

  async function handleSubmit(e: Event) {
    e.preventDefault();
    saving = true;
    error = '';
    try {
      await api.put(`/api/v1/fields/${id}`, {
        field_name: form.field_name.trim(),
        farmer_name: form.farmer_name.trim(),
        location: form.location.trim(),
        village: form.village.trim() || null,
        district: form.district.trim() || null,
        state: form.state.trim() || null,
        latitude: form.latitude.trim() === '' ? null : Number(form.latitude),
        longitude: form.longitude.trim() === '' ? null : Number(form.longitude),
        area_acres: Number(form.area_acres),
        crop_type: form.crop_type,
        soil_type: form.soil_type,
        growth_stage: form.growth_stage,
        sowing_date: form.sowing_date ? new Date(`${form.sowing_date}T00:00:00`).toISOString() : null
      });
      goto(`/fields/${id}`);
    } catch (err: any) {
      error = err instanceof ApiError ? err.message : 'Failed to save changes.';
    } finally {
      saving = false;
    }
  }
</script>

<svelte:head>
  <title>Edit field - Verdant</title>
</svelte:head>

<div class="mx-auto max-w-3xl space-y-6">
  <div class="pb-4 border-b border-[var(--border-hairline)]">
    <a href={`/fields/${id}`} class="inline-flex items-center gap-1.5 text-[12px] text-[var(--text-secondary)] hover:text-[var(--accent)] mb-1">
      <Icon name="arrow-left" size={13} />
      <span>Back to field</span>
    </a>
    <h1 class="text-[22px] font-semibold tracking-[-0.02em] text-[var(--text-primary)]">Edit field</h1>
  </div>

  {#if error}
    <div role="alert" class="rounded-lg border border-[var(--status-danger-text)]/30 bg-[var(--status-danger-bg)] p-3.5 text-[13px] text-[var(--status-danger-text)]">
      {error}
    </div>
  {/if}

  {#if loading}
    <div class="v-card h-64 bg-[var(--bg-raised)]"></div>
  {:else}
    <form onsubmit={handleSubmit} class="v-card p-5 sm:p-6 space-y-5">
      <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
        <div class="sm:col-span-2">
          <label for="ef-name" class="block text-[12.5px] font-medium text-[var(--text-primary)] mb-1">Field name</label>
          <input id="ef-name" type="text" required bind:value={form.field_name} class="v-input min-h-[44px]" />
        </div>

        <div>
          <label for="ef-farmer" class="block text-[12.5px] font-medium text-[var(--text-primary)] mb-1">Farmer</label>
          <input id="ef-farmer" type="text" required bind:value={form.farmer_name} class="v-input min-h-[44px]" />
        </div>

        <div>
          <label for="ef-area" class="block text-[12.5px] font-medium text-[var(--text-primary)] mb-1">Area (acres)</label>
          <input id="ef-area" type="number" step="0.1" min="0.1" required bind:value={form.area_acres} class="v-input min-h-[44px]" />
        </div>

        <div>
          <label for="ef-crop" class="block text-[12.5px] font-medium text-[var(--text-primary)] mb-1">Crop</label>
          <select id="ef-crop" bind:value={form.crop_type} class="v-input min-h-[44px]">
            {#each CROPS as c}<option value={c}>{c}</option>{/each}
          </select>
        </div>

        <div>
          <label for="ef-soil" class="block text-[12.5px] font-medium text-[var(--text-primary)] mb-1">Soil type</label>
          <select id="ef-soil" bind:value={form.soil_type} class="v-input min-h-[44px]">
            {#each SOILS as s}<option value={s}>{s}</option>{/each}
          </select>
        </div>

        <div>
          <label for="ef-stage" class="block text-[12.5px] font-medium text-[var(--text-primary)] mb-1">Growth stage</label>
          <select id="ef-stage" bind:value={form.growth_stage} class="v-input min-h-[44px]">
            {#each STAGES as st}<option value={st}>{st}</option>{/each}
          </select>
        </div>

        <div>
          <label for="ef-sow" class="block text-[12.5px] font-medium text-[var(--text-primary)] mb-1">Sowing date</label>
          <input id="ef-sow" type="date" bind:value={form.sowing_date} class="v-input min-h-[44px]" />
        </div>

        <div class="sm:col-span-2">
          <label for="ef-loc" class="block text-[12.5px] font-medium text-[var(--text-primary)] mb-1">Village / location</label>
          <input id="ef-loc" type="text" bind:value={form.location} class="v-input min-h-[44px]" />
        </div>

        <div>
          <label for="ef-lat" class="block text-[12.5px] font-medium text-[var(--text-primary)] mb-1">Latitude (for local weather)</label>
          <input id="ef-lat" type="number" step="any" bind:value={form.latitude} class="v-input min-h-[44px] font-mono" />
        </div>

        <div>
          <label for="ef-lon" class="block text-[12.5px] font-medium text-[var(--text-primary)] mb-1">Longitude (for local weather)</label>
          <input id="ef-lon" type="number" step="any" bind:value={form.longitude} class="v-input min-h-[44px] font-mono" />
        </div>
      </div>

      <div class="flex flex-wrap justify-end gap-3 pt-2 border-t border-[var(--border-hairline)]">
        <a href={`/fields/${id}`} class="v-btn-secondary min-h-[44px] px-4">Cancel</a>
        <button type="submit" disabled={saving} class="v-btn-primary min-h-[44px] px-5">
          {saving ? 'Saving...' : 'Save changes'}
        </button>
      </div>
    </form>
  {/if}
</div>
