import { AppShell } from "@/components/AppShell"

export default function HelpPage() {
  return (
    <AppShell>
      <div className="max-w-2xl space-y-4">
        <h1 className="font-editorial text-[24px] font-semibold">Help & Agronomic Guide</h1>
        <div className="v-card p-5 space-y-2 text-[14px] text-[var(--text-secondary)]">
          <p><strong>1. Register Fields:</strong> Add each plot with crop, soil type, and growth stage.</p>
          <p><strong>2. Record Moisture:</strong> Log manual probe readings or connect IoT sensors via REST/MQTT.</p>
          <p><strong>3. Daily Brief & Schedule:</strong> Review farm-wide priorities and accept or skip daily irrigation schedules.</p>
        </div>
      </div>
    </AppShell>
  )
}
