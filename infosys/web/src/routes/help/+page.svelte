<script lang="ts">
  import { currentLanguage } from '$lib/i18n';
  import { pt } from '$lib/plainLanguage';
  import { openAssistant } from '$lib/stores/assistant';
  import Icon from '$lib/components/Icon.svelte';

  let copy = $derived(pt($currentLanguage));
</script>

<svelte:head>
  <title>{copy.navHelp} - Verdant</title>
</svelte:head>

<div class="mx-auto max-w-3xl space-y-6">
  <div class="pb-4 border-b border-[var(--border-hairline)]">
    <h1 class="text-[22px] font-semibold tracking-[-0.02em] text-[var(--text-primary)]">
      {$currentLanguage === 'hi' ? 'मदद और खेती मार्गदर्शिका' : $currentLanguage === 'kn' ? 'ಸಹಾಯ ಮತ್ತು ಕೃಷಿ ಮಾರ್ಗದರ್ಶಿ' : 'How Verdant helps on your farm'}
    </h1>
    <p class="text-[13.5px] text-[var(--text-secondary)] mt-0.5">
      Simple explanations of soil moisture, rain checks, and asking questions by voice or text
    </p>
  </div>

  <div class="grid grid-cols-1 md:grid-cols-2 gap-4">
    <div class="v-card p-5 space-y-2">
      <h2 class="text-[15.5px] font-semibold text-[var(--text-primary)]">Understanding soil water</h2>
      <p class="text-[13.5px] text-[var(--text-secondary)] leading-relaxed">
        Every crop has a comfortable soil moisture range. When soil is recent and drops below the lower limit, Verdant recommends watering. If the last reading is old, Verdant asks you to check soil first instead of guessing.
      </p>
    </div>

    <div class="v-card p-5 space-y-2">
      <h2 class="text-[15.5px] font-semibold text-[var(--text-primary)]">Rain and field location</h2>
      <p class="text-[13.5px] text-[var(--text-secondary)] leading-relaxed">
        When a field has its location saved, Verdant checks upcoming rain at that exact spot before suggesting irrigation so you do not waste water ahead of rain.
      </p>
    </div>

    <div class="v-card p-5 space-y-3 md:col-span-2">
      <h2 class="text-[15.5px] font-semibold text-[var(--text-primary)]">Using {copy.talkToVerdant}</h2>
      <p class="text-[13.5px] text-[var(--text-secondary)] leading-relaxed">
        Ask natural questions in English, Hindi, or Kannada about which field needs water, which field looks wet, or when rain is expected. Tap the microphone button anytime to speak instead of typing.
      </p>
      <div class="pt-1">
        <button type="button" onclick={() => openAssistant()} class="v-btn-primary min-h-[44px] px-4 text-[13.5px]">
          <Icon name="message-square" size={15} />
          <span>{copy.talkToVerdant}</span>
        </button>
      </div>
    </div>
  </div>
</div>
