import Link from "next/link"

export default function ForgotPasswordPage() {
  return (
    <div className="min-h-screen flex items-center justify-center bg-[var(--bg-page)] px-4">
      <div className="v-card p-6 max-w-md space-y-3">
        <h1 className="font-editorial text-[22px] font-semibold">Reset Password</h1>
        <p className="text-[13.5px] text-[var(--text-secondary)]">Contact your administrator or use Supabase Auth recovery.</p>
        <Link href="/login" className="text-[var(--accent)] font-semibold text-[13px] hover:underline">Back to Sign in</Link>
      </div>
    </div>
  )
}
