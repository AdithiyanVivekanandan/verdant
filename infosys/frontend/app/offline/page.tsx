import Link from "next/link"

export default function OfflinePage() {
  return (
    <div className="min-h-screen flex items-center justify-center bg-[var(--bg-page)] px-4">
      <div className="v-card p-6 max-w-md text-center space-y-3">
        <h1 className="font-editorial text-[22px] font-semibold">You are offline</h1>
        <p className="text-[13.5px] text-[var(--text-secondary)]">
          Check your internet connection and try again. Cached farm data remains available when you return online.
        </p>
        <Link href="/" className="inline-block px-4 py-2 rounded-lg bg-[var(--accent)] text-white text-[13px] font-semibold">
          Retry Home
        </Link>
      </div>
    </div>
  )
}
