"use client"

import React, { useCallback, useEffect, useState } from "react"
import { AppShell } from "@/components/AppShell"
import { api } from "@/lib/api"
import {
  getPushSupportAndPermission,
  PushPermissionState,
  subscribeBrowserPush,
  unsubscribeBrowserPush,
} from "@/lib/pushNotifications"
import { Bell, Smartphone, Mail, Trash2 } from "lucide-react"

export default function SettingsPage() {
  const [profile, setProfile] = useState<any>(null)
  const [fullName, setFullName] = useState("")
  const [lang, setLang] = useState("en")
  const [saved, setSaved] = useState("")

  // Notification preferences state
  const [phone, setPhone] = useState("")
  const [smsConsent, setSmsConsent] = useState(false)
  const [emailUnsub, setEmailUnsub] = useState(false)
  const [pushEnabled, setPushEnabled] = useState(true)
  const [pushMinSev, setPushMinSev] = useState("info")
  const [smsMinSev, setSmsMinSev] = useState("urgent")
  const [emailMinSev, setEmailMinSev] = useState("warning")
  const [quietStart, setQuietStart] = useState("")
  const [quietEnd, setQuietEnd] = useState("")
  const [tz, setTz] = useState("Asia/Kolkata")
  const [notifMsg, setNotifMsg] = useState("")
  const [notifErr, setNotifErr] = useState("")

  // Web Push device state
  const [pushPerm, setPushPerm] = useState<PushPermissionState>("default")
  const [pushSupported, setPushSupported] = useState(true)
  const [devices, setDevices] = useState<any[]>([])
  const [pushBusy, setPushBusy] = useState(false)

  const loadAll = useCallback(async () => {
    const sup = getPushSupportAndPermission()
    setPushSupported(sup.supported)
    setPushPerm(sup.permission)

    const [p, np, subs] = await Promise.all([
      api.get<any>("/api/v1/auth/me").catch(() => null),
      api.get<any>("/api/v1/notifications/preferences").catch(() => null),
      api.get<any[]>("/api/v1/notifications/push/subscriptions").catch(() => []),
    ])

    if (p) {
      setProfile(p)
      setFullName(p.full_name || "")
      setLang(p.preferred_language || "en")
    }
    if (np) {
      setPhone(np.phone_e164 || "")
      setSmsConsent(Boolean(np.sms_consent))
      setEmailUnsub(Boolean(np.email_unsubscribed))
      const prefs = np.preferences || []
      const findPref = (ch: string) => prefs.find((x: any) => x.channel === ch && x.alert_type === "*")
      const pp = findPref("push")
      const sp = findPref("sms")
      const ep = findPref("email")
      if (pp) {
        setPushEnabled(pp.enabled)
        setPushMinSev(pp.severity_minimum || "info")
        setQuietStart(pp.quiet_hours_start || "")
        setQuietEnd(pp.quiet_hours_end || "")
        setTz(pp.timezone || "Asia/Kolkata")
      }
      if (sp) setSmsMinSev(sp.severity_minimum || "urgent")
      if (ep) setEmailMinSev(ep.severity_minimum || "warning")
    }
    setDevices(Array.isArray(subs) ? subs : [])
  }, [])

  useEffect(() => {
    loadAll()
  }, [loadAll])

  async function handleSaveProfile(e: React.FormEvent) {
    e.preventDefault()
    setSaved("")
    const updated = await api.patch<any>("/api/v1/auth/me", { full_name: fullName, preferred_language: lang })
    setProfile(updated)
    setSaved("Profile settings saved.")
  }

  async function handleEnablePush() {
    setPushBusy(true)
    setNotifMsg("")
    setNotifErr("")
    try {
      const res = await subscribeBrowserPush()
      const sup = getPushSupportAndPermission()
      setPushPerm(sup.permission)
      if (!res.ok) {
        setNotifErr(res.reason || "Could not enable browser push notifications.")
      } else {
        setNotifMsg("Browser push notifications enabled for this device.")
        await loadAll()
      }
    } catch (e: any) {
      setNotifErr(e?.message || "Push subscription failed.")
    } finally {
      setPushBusy(false)
    }
  }

  async function handleRemoveDevice(subId: string) {
    await api.del(`/api/v1/notifications/push/subscribe?subscription_id=${encodeURIComponent(subId)}`)
    await unsubscribeBrowserPush().catch(() => {})
    loadAll()
  }

  async function handleSaveNotifPrefs(e: React.FormEvent) {
    e.preventDefault()
    setNotifMsg("")
    setNotifErr("")
    try {
      await api.put("/api/v1/notifications/preferences", {
        phone_number: phone,
        sms_consent: smsConsent,
        email_unsubscribed: emailUnsub,
        preferences: [
          {
            channel: "push",
            alert_type: "*",
            enabled: pushEnabled,
            severity_minimum: pushMinSev,
            quiet_hours_start: quietStart || null,
            quiet_hours_end: quietEnd || null,
            timezone: tz,
          },
          {
            channel: "sms",
            alert_type: "*",
            enabled: smsConsent,
            severity_minimum: smsMinSev,
            quiet_hours_start: quietStart || null,
            quiet_hours_end: quietEnd || null,
            timezone: tz,
          },
          {
            channel: "email",
            alert_type: "*",
            enabled: !emailUnsub,
            severity_minimum: emailMinSev,
            quiet_hours_start: quietStart || null,
            quiet_hours_end: quietEnd || null,
            timezone: tz,
          },
        ],
      })
      setNotifMsg("Notification preferences saved.")
      await loadAll()
    } catch (err: any) {
      setNotifErr(err?.message || "Failed to save notification preferences.")
    }
  }

  return (
    <AppShell>
      <div className="max-w-2xl space-y-6">
        <h1 className="font-editorial text-[26px] font-semibold">Settings & Notifications</h1>

        {saved && <div className="p-3 rounded-lg bg-[var(--status-ok-bg)] text-[var(--status-ok-text)] text-[13px]">{saved}</div>}

        <form onSubmit={handleSaveProfile} className="v-card p-5 space-y-4">
          <div className="font-semibold text-[15px]">Profile</div>
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
            <div>
              <label className="block text-[12.5px] font-medium mb-1">Full Name</label>
              <input className="v-input" value={fullName} onChange={(e) => setFullName(e.target.value)} />
            </div>
            <div>
              <label className="block text-[12.5px] font-medium mb-1">Email</label>
              <input className="v-input opacity-70" value={profile?.email || ""} readOnly disabled />
            </div>
          </div>
          <div>
            <label className="block text-[12.5px] font-medium mb-1">Preferred Language</label>
            <select className="v-input max-w-xs" value={lang} onChange={(e) => setLang(e.target.value)}>
              <option value="en">English</option>
              <option value="hi">हिन्दी</option>
              <option value="kn">ಕನ್ನಡ</option>
              <option value="ta">தமிழ்</option>
            </select>
          </div>
          <button type="submit" className="v-btn-primary">
            Save Profile
          </button>
        </form>

        {/* Web Push Device Subscription */}
        <div className="v-card p-5 space-y-4">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="font-semibold text-[15px] flex items-center gap-2">
              <Bell size={17} className="text-[var(--accent)]" />
              <span>Browser Push Notifications</span>
            </div>
            <span className="mono text-[11.5px] px-2.5 py-0.5 rounded bg-[var(--bg-raised)] capitalize">
              Permission: {pushSupported ? pushPerm : "unsupported"}
            </span>
          </div>

          {!pushSupported ? (
            <p className="text-[13px] text-[var(--text-secondary)]">
              Web Push is not supported in this browser. You can still view all alerts in the Alert Centre or receive SMS.
            </p>
          ) : pushPerm === "denied" ? (
            <p className="text-[13px] text-[var(--status-danger-text)]">
              Notifications are blocked in your browser settings. Allow notifications for this site to subscribe.
            </p>
          ) : (
            <button type="button" onClick={handleEnablePush} disabled={pushBusy} className="v-btn-primary">
              {pushBusy ? "Subscribing..." : "Enable Push on This Device"}
            </button>
          )}

          {devices.length > 0 && (
            <div className="space-y-2 pt-2 border-t border-[var(--border-hairline)]">
              <div className="text-[12.5px] font-semibold">Registered Devices ({devices.length})</div>
              {devices.map((d) => (
                <div key={d.id} className="flex items-center justify-between p-2.5 rounded-lg bg-[var(--bg-raised)] text-[13px]">
                  <span className="flex items-center gap-2">
                    <Smartphone size={14} className="text-[var(--accent)]" />
                    <span>{d.device_label}</span>
                  </span>
                  <button
                    type="button"
                    onClick={() => handleRemoveDevice(d.id)}
                    className="p-1 text-[var(--text-muted)] hover:text-[var(--status-critical)]"
                    aria-label="Remove device"
                  >
                    <Trash2 size={14} />
                  </button>
                </div>
              ))}
            </div>
          )}
        </div>

        {/* Multi-Channel Preferences (SMS, Email, Quiet Hours) */}
        <form onSubmit={handleSaveNotifPrefs} className="v-card p-5 space-y-4">
          <div className="font-semibold text-[15px] flex items-center gap-2">
            <Mail size={17} className="text-[var(--accent)]" />
            <span>SMS, Email & Quiet Hours</span>
          </div>

          {notifMsg && <div className="p-3 rounded-lg bg-[var(--status-ok-bg)] text-[var(--status-ok-text)] text-[13px]">{notifMsg}</div>}
          {notifErr && <div className="p-3 rounded-lg bg-[var(--status-danger-bg)] text-[var(--status-danger-text)] text-[13px]">{notifErr}</div>}

          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
            <div>
              <label className="block text-[12.5px] font-medium mb-1">Mobile Number (India / E.164)</label>
              <input
                className="v-input"
                placeholder="+919876543210"
                value={phone}
                onChange={(e) => setPhone(e.target.value)}
              />
            </div>
            <div>
              <label className="block text-[12.5px] font-medium mb-1">Timezone</label>
              <input className="v-input" value={tz} onChange={(e) => setTz(e.target.value)} />
            </div>
          </div>

          <div className="space-y-2 text-[13.5px]">
            <label className="flex items-center gap-2.5 cursor-pointer">
              <input type="checkbox" checked={pushEnabled} onChange={(e) => setPushEnabled(e.target.checked)} className="w-4 h-4 accent-[var(--accent)]" />
              <span>Enable Web Push alerts (min severity: {pushMinSev})</span>
            </label>
            <label className="flex items-center gap-2.5 cursor-pointer">
              <input type="checkbox" checked={smsConsent} onChange={(e) => setSmsConsent(e.target.checked)} className="w-4 h-4 accent-[var(--accent)]" />
              <span>I consent to receive critical & fallback SMS alerts via Twilio</span>
            </label>
            <label className="flex items-center gap-2.5 cursor-pointer">
              <input type="checkbox" checked={!emailUnsub} onChange={(e) => setEmailUnsub(!e.target.checked)} className="w-4 h-4 accent-[var(--accent)]" />
              <span>Receive email alert summaries</span>
            </label>
          </div>

          <div className="grid grid-cols-2 sm:grid-cols-3 gap-3">
            <div>
              <label className="block text-[12px] text-[var(--text-muted)] mb-1">Quiet Hours Start</label>
              <input type="time" value={quietStart} onChange={(e) => setQuietStart(e.target.value)} className="v-input py-2 text-[13px]" />
            </div>
            <div>
              <label className="block text-[12px] text-[var(--text-muted)] mb-1">Quiet Hours End</label>
              <input type="time" value={quietEnd} onChange={(e) => setQuietEnd(e.target.value)} className="v-input py-2 text-[13px]" />
            </div>
            <div>
              <label className="block text-[12px] text-[var(--text-muted)] mb-1">SMS Min Severity</label>
              <select value={smsMinSev} onChange={(e) => setSmsMinSev(e.target.value)} className="v-input py-2 text-[13px]">
                <option value="critical">Critical only</option>
                <option value="urgent">Urgent & Critical</option>
                <option value="warning">Warning+</option>
              </select>
            </div>
          </div>

          <button type="submit" className="v-btn-primary">
            Save Notification Preferences
          </button>
        </form>
      </div>
    </AppShell>
  )
}
