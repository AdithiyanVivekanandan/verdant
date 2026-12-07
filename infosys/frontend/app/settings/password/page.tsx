import Link from "next/link"
import { AppShell } from "@/components/AppShell"

export default function PasswordSettingsPage() {
  return (
    <AppShell>
      <div className="max-w-lg space-y-4">
        <h1 className="font-editorial text-[24px] font-semibold">Password & Security</h1>
        <div className="v-card p-5 text-[13.5px] text-[var(--text-secondary)] space-y-3">
          <p>Password resets are handled via Supabase Auth.</p>
          <Link href="/settings" className="text-[var(--accent)] font-semibold hover:underline">Back to Settings</Link>
        </div>
      </div>
    </AppShell>
  )
}
