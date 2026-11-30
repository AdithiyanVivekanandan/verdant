<script lang="ts">
  interface Props {
    size?: number;
    showWordmark?: boolean;
    showTagline?: boolean;
    inverted?: boolean;
    wordmarkClass?: string;
    class?: string;
  }

  let {
    size = 32,
    showWordmark = true,
    showTagline = false,
    inverted = false,
    wordmarkClass = '',
    class: className = ''
  }: Props = $props();

  const uid = Math.random().toString(36).slice(2, 8);
</script>

<span class="inline-flex items-center gap-2.5 select-none {className}">
  <svg
    width={size}
    height={size}
    viewBox="0 0 80 80"
    fill="none"
    xmlns="http://www.w3.org/2000/svg"
    class="shrink-0"
    aria-hidden="true"
  >
    <defs>
      <clipPath id={`vleaf-${uid}`}>
        <path d="M8 70 L18 28 C23 13 36 6 56 6 L72 6 L61 46 C55 64 41 70 21 70 Z" />
      </clipPath>
      <linearGradient id={`vsky-${uid}`} x1="18" y1="6" x2="62" y2="54" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stop-color="#133824" />
        <stop offset="55%" stop-color="#194B32" />
        <stop offset="100%" stop-color="#225B3C" />
      </linearGradient>
      <linearGradient id={`vsun-${uid}`} x1="47" y1="16" x2="47" y2="38" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stop-color="#F2DDA0" />
        <stop offset="100%" stop-color="#DFB968" />
      </linearGradient>
      <linearGradient id={`vhill1-${uid}`} x1="10" y1="42" x2="66" y2="70" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stop-color="#184930" />
        <stop offset="100%" stop-color="#3E7743" />
      </linearGradient>
      <linearGradient id={`vhill2-${uid}`} x1="18" y1="50" x2="66" y2="72" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stop-color="#2E6B40" />
        <stop offset="100%" stop-color="#76A44C" />
      </linearGradient>
    </defs>

    <g clip-path={`url(#vleaf-${uid})`}>
      <!-- Deep forest leaf backdrop -->
      <rect x="6" y="4" width="68" height="68" fill={`url(#vsky-${uid})`} />

      <!-- Golden sun -->
      <circle cx="48" cy="26" r="10.5" fill={`url(#vsun-${uid})`} />

      <!-- Terraced hillside bands -->
      <path d="M6 47 C22 39 38 41 53 48 C61 52 68 48 74 44 L74 74 L6 74 Z" fill={`url(#vhill1-${uid})`} />
      <path d="M8 55 C24 44 43 44 68 46 L72 74 L8 74 Z" fill={`url(#vhill2-${uid})`} />
      <path d="M12 68 C26 53 45 48 68 48 L66 74 L10 74 Z" fill="#639246" opacity="0.88" />

      <!-- Crisp ivory horizon contour lines -->
      <path d="M6 48 C22 40 38 42 54 49" stroke="#F6F3E8" stroke-width="1.5" stroke-linecap="round" opacity="0.92" />
      <path d="M9 58 C25 46 43 45 68 46" stroke="#F6F3E8" stroke-width="2.1" stroke-linecap="round" opacity="0.96" />
      <path d="M18 71 C30 57 45 50 66 49" stroke="#F6F3E8" stroke-width="1.6" stroke-linecap="round" opacity="0.9" />

      <!-- Centered two-leaf white sprout rising from terrace crest -->
      <path d="M40.5 46.5 L40.5 34.5" stroke="#FAF8F2" stroke-width="2.2" stroke-linecap="round" />
      <path d="M40.5 36 C39 30 33.5 27.5 28.5 28.5 C29.5 34 34 37.5 40.5 36 Z" fill="#FAF8F2" />
      <path d="M40.5 36 C42 30 47.5 27.5 52.5 28.5 C51.5 34 47 37.5 40.5 36 Z" fill="#FAF8F2" />
    </g>

    <!-- Subtle inner leaf hairline framing -->
    <path
      d="M8 70 L18 28 C23 13 36 6 56 6 L72 6 L61 46 C55 64 41 70 21 70 Z"
      stroke={inverted ? 'rgba(240,247,243,0.18)' : 'rgba(18,52,34,0.14)'}
      stroke-width="1"
    />
  </svg>

  {#if showWordmark}
    <span class="flex flex-col leading-none min-w-0">
      <span
        class="font-editorial font-semibold tracking-[-0.025em] truncate {wordmarkClass || 'text-[22px]'} {inverted
          ? 'text-[#F0F5F2]'
          : 'text-[var(--text-primary)]'}"
      >
        Verdant
      </span>
      {#if showTagline}
        <span
          class="text-[9.5px] font-semibold tracking-[0.22em] uppercase mt-1 {inverted
            ? 'text-[#A5BEB2]'
            : 'text-[var(--text-secondary)]'}"
        >
          Farming Intelligence
        </span>
      {/if}
    </span>
  {/if}
</span>
