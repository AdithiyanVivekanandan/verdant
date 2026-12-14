import React from "react"

export function SkeletonBlock({ className = "h-4 w-full" }: { className?: string }) {
  return <div className={`animate-pulse rounded-lg bg-[var(--bg-raised)] ${className}`} />
}

export function CardSkeleton({ lines = 3 }: { lines?: number }) {
  return (
    <div className="v-card p-5 space-y-3">
      <SkeletonBlock className="h-5 w-1/3" />
      {Array.from({ length: lines }).map((_, idx) => (
        <SkeletonBlock key={idx} className={`h-3.5 ${idx === lines - 1 ? "w-2/3" : "w-full"}`} />
      ))}
    </div>
  )
}
