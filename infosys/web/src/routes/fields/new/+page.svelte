<script lang="ts">
  import { onMount } from 'svelte';
  import Icon from '$lib/components/Icon.svelte';
  import { api, ApiError } from '$lib/api';
  import type { Field, Profile } from '$lib/types';

  const CROPS = ['Rice', 'Wheat', 'Maize', 'Cotton', 'Sugarcane', 'Tomato', 'Zucchini', 'Ragi', 'Other'];
  const SOILS = ['Red soil', 'Black soil', 'Loamy soil', 'Sandy soil', 'Clay soil', 'Clay Loam', 'Sandy Loam'];
  const STAGES = ['Seedling', 'Vegetative', 'Flowering', 'Fruiting / Grain formation', 'Maturity', 'Harvest'];
  const SENSOR_TYPES = ['Soil Moisture', 'Soil Moisture + Temperature', 'Multi-parameter'];

  let loading = $state(false);
  let error = $state('');
  let created = $state<Field | null>(null);
  let sensorWarning = $state('');
  let sensorAdded = $state(false);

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
    growth_stage: 'Seedling',
    sowing_date: '',
    sensor_identifier: '',
    sensor_type: 'Soil Moisture',
    installation_date: ''
  });

  onMount(() => {
    api.get<Profile>('/api/v1/auth/me')
      .then((profile) => {
        if (!form.farmer_name && profile?.full_name) form.farmer_name = profile.full_name;
      })
      .catch(() => {});
  });

  async function handleSubmit(e: Event) {
    e.preventDefault();
    error = '';
    sensorWarning = '';
    loading = true;
    try {
      const field = await api.post<Field>('/api/v1/fields/', {
        field_name: form.field_name.trim(),
        farmer_name: form.farmer_name.trim() || 'Farmer',
        location: form.location.trim(),
        village: form.village.trim() || null,
        district: form.district.trim() || null,
        state: form.state.trim() || null,
        latitude: form.latitude.trim() ? parseFloat(form.latitude) : null,
        longitude: form.longitude.trim() ? parseFloat(form.longitude) : null,
        area_acres: parseFloat(form.area_acres),
        crop_type: form.crop_type,
        soil_type: form.soil_type,
        growth_stage: form.growth_stage,
        sowing_date: form.sowing_date || null
      });
      created = field;

      if (form.sensor_identifier.trim()) {
        try {
          await api.post(`/api/v1/fields/${field.id}/sensors`, {
            sensor_identifier: form.sensor_identifier.trim(),
            sensor_type: form.sensor_type,
            installation_date: form.installation_date || null
          });
          sensorAdded = true;
        } catch (sErr: any) {
          sensorWarning = sErr instanceof ApiError ? sErr.message : 'Field created, but sensor failed to attach.';
        }
      }
    } catch (err: any) {
      error = err instanceof ApiError ? err.message : 'Failed to register field.';
    } finally {
      loading = false;
    }
  }
</script>

<svelte:head>
  <title>Register field - Verdant</title>
</svelte:head>

<div class="mx-auto max-w-3xl space-y-6">
  {#if created}
    <div class="v-card p-8 text-center space-y-4">
      <div class="mx-auto flex h-12 w-12 items-center justify-center rounded-lg bg-[var(--status-ok-bg)] text-[var(--status-ok-text)]">
        <Icon name="check-circle" size={24} />
      </div>
      <h1 class="text-[20px] font-semibold text-[var(--text-primary)]">Field registered</h1>
      <p class="text-[13px] text-[var(--text-secondary)]">
        <strong>{created.field_name}</strong> ({created.crop_type}, {created.area_acres} acres) is now tracked.
      </p>
      {#if form.sensor_identifier.trim()}
        <p class="text-[12.5px] {sensorAdded ? 'text-[var(--status-ok-text)]' : 'text-[var(--status-warn-text)]'}">
          {sensorAdded ? `Sensor ${form.sensor_identifier.trim()} attached.` : sensorWarning}
        </p>
      {/if}
      <div class="flex justify-center gap-3 pt-2">
        <a href={`/fields/${created.id}?created=1`} class="v-btn-primary">Open field</a>
        <a href="/fields" class="v-btn-secondary">Back to fields</a>
      </div>
    </div>
  {:else}
    <div class="pb-4 border-b border-[var(--border-hairline)]">
      <a href="/fields" class="inline-flex items-center gap-1.5 text-[12px] text-[var(--text-secondary)] hover:text-[var(--accent)] mb-1">
        <Icon name="arrow-left" size={13} />
        <span>Fields</span>
      </a>
      <h1 class="text-[22px] font-semibold tracking-[-0.02em] text-[var(--text-primary)]">Register field</h1>
      <p class="text-[13px] text-[var(--text-secondary)] mt-0.5">
        Add crop, soil, area, and coordinates so FAO-56 and weather intelligence can evaluate this field.
      </p>
    </div>

    {#if error}
      <div role="alert" class="rounded-lg border border-[var(--status-danger-text)]/30 bg-[var(--status-danger-bg)] p-3.5 text-[13px] text-[var(--status-danger-text)]">
        {error}
      </div>
    {/if}

    <form onsubmit={handleSubmit} class="v-card p-6 space-y-6">
      <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
        <div class="sm:col-span-2">
          <label for="f-name" class="block text-[12.5px] font-medium text-[var(--text-primary)] mb-1">Field name *</label>
          <input id="f-name" type="text" required bind:value={form.field_name} placeholder="e.g. North Paddy Plot" class="v-input" />
        </div>

        <div>
          <label for="f-farmer" class="block text-[12.5px] font-medium text-[var(--text-primary)] mb-1">Farmer / Manager</label>
          <input id="f-farmer" type="text" required bind:value={form.farmer_name} class="v-input" />
        </div>

        <div>
          <label for="f-area" class="block text-[12.5px] font-medium text-[var(--text-primary)] mb-1">Area (acres) *</label>
          <input id="f-area" type="number" step="0.1" min="0.1" required bind:value={form.area_acres} placeholder="e.g. 2.5" class="v-input" />
        </div>

        <div>
          <label for="f-crop" class="block text-[12.5px] font-medium text-[var(--text-primary)] mb-1">Crop *</label>
          <select id="f-crop" bind:value={form.crop_type} class="v-input">
            {#each CROPS as c}<option value={c}>{c}</option>{/each}
          </select>
        </div>

        <div>
          <label for="f-soil" class="block text-[12.5px] font-medium text-[var(--text-primary)] mb-1">Soil type *</label>
          <select id="f-soil" bind:value={form.soil_type} class="v-input">
            {#each SOILS as s}<option value={s}>{s}</option>{/each}
          </select>
        </div>

        <div>
          <label for="f-stage" class="block text-[12.5px] font-medium text-[var(--text-primary)] mb-1">Growth stage</label>
          <select id="f-stage" bind:value={form.growth_stage} class="v-input">
            {#each STAGES as st}<option value={st}>{st}</option>{/each}
          </select>
        </div>

        <div>
          <label for="f-sow" class="block text-[12.5px] font-medium text-[var(--text-primary)] mb-1">Sowing date</label>
          <input id="f-sow" type="date" bind:value={form.sowing_date} class="v-input" />
        </div>

        <div class="sm:col-span-2">
          <label for="f-loc" class="block text-[12.5px] font-medium text-[var(--text-primary)] mb-1">Location description</label>
          <input id="f-loc" type="text" bind:value={form.location} placeholder="Village, District, State" class="v-input" />
        </div>

        <div>
          <label for="f-lat" class="block text-[12.5px] font-medium text-[var(--text-primary)] mb-1">Latitude (for local weather)</label>
          <input id="f-lat" type="number" step="any" bind:value={form.latitude} placeholder="e.g. 11.2320" class="v-input min-h-[44px] font-mono" />
        </div>

        <div>
          <label for="f-lon" class="block text-[12.5px] font-medium text-[var(--text-primary)] mb-1">Longitude (for local weather)</label>
          <input id="f-lon" type="number" step="any" bind:value={form.longitude} placeholder="e.g. 77.1068" class="v-input min-h-[44px] font-mono" />
        </div>
      </div>

      <div class="pt-4 border-t border-[var(--border-hairline)] space-y-3">
        <h2 class="text-[14px] font-semibold text-[var(--text-primary)]">Optional field sensor</h2>
        <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
          <div>
            <label for="s-ident" class="block text-[12.5px] font-medium text-[var(--text-primary)] mb-1">Sensor ID</label>
            <input id="s-ident" type="text" bind:value={form.sensor_identifier} placeholder="e.g. PROBE-S4-01" class="v-input min-h-[44px] font-mono" />
          </div>
          <div>
            <label for="s-kind" class="block text-[12.5px] font-medium text-[var(--text-primary)] mb-1">Sensor type</label>
            <select id="s-kind" bind:value={form.sensor_type} class="v-input min-h-[44px]">
              {#each SENSOR_TYPES as st}<option value={st}>{st}</option>{/each}
            </select>
          </div>
        </div>
      </div>

      <div class="flex flex-wrap items-center justify-end gap-3 pt-2">
        <a href="/fields" class="v-btn-secondary min-h-[44px] px-4">Cancel</a>
        <button type="submit" disabled={loading} class="v-btn-primary min-h-[44px] px-5">
          {loading ? 'Saving...' : 'Add field'}
        </button>
      </div>
    </form>
  {/if}
</div>
