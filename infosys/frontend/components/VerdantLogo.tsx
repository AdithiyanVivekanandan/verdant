import React, { useId } from "react"

export function VerdantLogo({
  size = 36,
  showWordmark = true,
  showTagline = false,
  inverted = false,
  wordmarkClass = "text-[21px]",
  className = "",
}: {
  size?: number
  showWordmark?: boolean
  showTagline?: boolean
  inverted?: boolean
  wordmarkClass?: string
  className?: string
}) {
  const uid = useId().replace(/:/g, "")

  return (
    <span className={`inline-flex items-center gap-2.5 select-none ${className}`}>
      <svg
        width={size}
        height={size}
        viewBox="0 0 80 80"
        fill="none"
        xmlns="http://www.w3.org/2000/svg"
        className="shrink-0"
        aria-hidden="true"
      >
        <defs>
          <clipPath id={`vleaf-${uid}`}>
            <path d="M8 70 L18 28 C23 13 36 6 56 6 L72 6 L61 46 C55 64 41 70 21 70 Z" />
          </clipPath>
          <linearGradient id={`vsky-${uid}`} x1="18" y1="6" x2="62" y2="54" gradientUnits="userSpaceOnUse">
            <stop offset="0%" stopColor="#133824" />
            <stop offset="55%" stopColor="#194B32" />
            <stop offset="100%" stopColor="#225B3C" />
          </linearGradient>
          <linearGradient id={`vsun-${uid}`} x1="47" y1="16" x2="47" y2="38" gradientUnits="userSpaceOnUse">
            <stop offset="0%" stopColor="#F2DDA0" />
            <stop offset="100%" stopColor="#DFB968" />
          </linearGradient>
          <linearGradient id={`vhill1-${uid}`} x1="10" y1="42" x2="66" y2="70" gradientUnits="userSpaceOnUse">
            <stop offset="0%" stopColor="#184930" />
            <stop offset="100%" stopColor="#3E7743" />
          </linearGradient>
          <linearGradient id={`vhill2-${uid}`} x1="18" y1="50" x2="66" y2="72" gradientUnits="userSpaceOnUse">
            <stop offset="0%" stopColor="#2E6B40" />
            <stop offset="100%" stopColor="#76A44C" />
          </linearGradient>
        </defs>

        <g clipPath={`url(#vleaf-${uid})`}>
          <rect x="6" y="4" width="68" height="68" fill={`url(#vsky-${uid})`} />
          <circle cx="48" cy="26" r="10.5" fill={`url(#vsun-${uid})`} />
          <path d="M6 47 C22 39 38 41 53 48 C61 52 68 48 74 44 L74 74 L6 74 Z" fill={`url(#vhill1-${uid})`} />
          <path d="M8 55 C24 44 43 44 68 46 L72 74 L8 74 Z" fill={`url(#vhill2-${uid})`} />
          <path d="M12 68 C26 53 45 48 68 48 L66 74 L10 74 Z" fill="#639246" opacity="0.88" />

          <path d="M6 48 C22 40 38 42 54 49" stroke="#F6F3E8" strokeWidth="1.5" strokeLinecap="round" opacity="0.92" />
          <path d="M9 58 C25 46 43 45 68 46" stroke="#F6F3E8" strokeWidth="2.1" strokeLinecap="round" opacity="0.96" />
          <path d="M18 71 C30 57 45 50 66 49" stroke="#F6F3E8" strokeWidth="1.6" strokeLinecap="round" opacity="0.9" />

          <path d="M40.5 46.5 L40.5 34.5" stroke="#FAF8F2" strokeWidth="2.2" strokeLinecap="round" />
          <path d="M40.5 36 C39 30 33.5 27.5 28.5 28.5 C29.5 34 34 37.5 40.5 36 Z" fill="#FAF8F2" />
          <path d="M40.5 36 C42 30 47.5 27.5 52.5 28.5 C51.5 34 47 37.5 40.5 36 Z" fill="#FAF8F2" />
        </g>

        <path
          d="M8 70 L18 28 C23 13 36 6 56 6 L72 6 L61 46 C55 64 41 70 21 70 Z"
          stroke={inverted ? "rgba(240,247,243,0.18)" : "rgba(18,52,34,0.14)"}
          strokeWidth="1"
        />
      </svg>

      {showWordmark && (
        <span className="flex flex-col leading-none min-w-0">
          <span
            className={`font-editorial font-semibold tracking-[-0.025em] truncate ${wordmarkClass} ${
              inverted ? "text-[#F0F5F2]" : "text-[var(--text-primary)]"
            }`}
          >
            Verdant
          </span>
          {showTagline && (
            <span
              className={`text-[10px] font-semibold tracking-[0.16em] uppercase mt-1 ${
                inverted ? "text-[#A5BEB2]" : "text-[var(--text-muted)]"
              }`}
            >
              Farming Intelligence
            </span>
          )}
        </span>
      )}
    </span>
  )
}
