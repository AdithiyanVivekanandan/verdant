"use client"

import React, { useCallback, useEffect, useState } from "react"
import Link from "next/link"
import { AppShell } from "@/components/AppShell"
import { useI18n } from "@/lib/i18n"
import { api } from "@/lib/api"
import {
  getPushSupportAndPermission,
  PushPermissionState,
  subscribeBrowserPush,
} from "@/lib/pushNotifications"
import { Bell, Smartphone, Mail, Trash2 } from "lucide-react"

const supervisorEmailTypes = [
  ["critical_alerts", "Field risk alerts"],
  ["sensor_alerts", "Sensor failure alerts"],
  ["irrigation_updates", "Irrigation recommendations"],
  ["resolution_alerts", "Alert resolutions"],
  ["daily_summary", "Daily summary at 6:00 AM"],
  ["weekly_report", "Weekly report on Monday at 7:00 AM"],
] as const

export default function SettingsPage() {
  const { setLang: setAppLang, t } = useI18n()
  const [profile, setProfile] = useState<any>(null)
  const [fullName, setFullName] = useState("")
  const [lang, setLang] = useState("en")
  const [saved, setSaved] = useState("")
  const [notificationSetup, setNotificationSetup] = useState(false)

  // Notification preferences state
  const [phone, setPhone] = useState<string | null>(null)
  const [maskedPhone, setMaskedPhone] = useState("")
  const [telegramAvailable, setTelegramAvailable] = useState(false)
  const [telegramConnected, setTelegramConnected] = useState(false)
  const [telegramEnabled, setTelegramEnabled] = useState(false)
  const [telegramLink, setTelegramLink] = useState<{ url: string; expiresAt: number } | null>(null)
  const [telegramBusy, setTelegramBusy] = useState(false)
  const [telegramMessage, setTelegramMessage] = useState("")
  const [telegramError, setTelegramError] = useState("")
  const [smsConsent, setSmsConsent] = useState(false)
  const [emailConsent, setEmailConsent] = useState(false)
  const [supervisorEmail, setSupervisorEmail] = useState<Record<string, boolean>>({})
  const [accountEmail, setAccountEmail] = useState("")
  const [notificationRole, setNotificationRole] = useState<string | null>(null)
  const [savingNotifications, setSavingNotifications] = useState(false)
  const [pushEnabled, setPushEnabled] = useState(true)
  const [pushMinSev, setPushMinSev] = useState("info")
  const [smsMinSev, setSmsMinSev] = useState("info")
  const [emailMinSev, setEmailMinSev] = useState("warning")
  const [quietStart, setQuietStart] = useState("")
  const [quietEnd, setQuietEnd] = useState("")
  const [tz, setTz] = useState("Asia/Kolkata")
  const [notifMsg, setNotifMsg] = useState("")
  const [notifErr, setNotifErr] = useState("")
  const [testChannel, setTestChannel] = useState<"email" | "telegram" | null>(null)
  const [testMessage, setTestMessage] = useState("")
  const [testError, setTestError] = useState("")

  // Web Push device state
  const [pushPerm, setPushPerm] = useState<PushPermissionState>("default")
  const [pushSupported, setPushSupported] = useState(true)
  const [devices, setDevices] = useState<any[]>([])
  const [pushBusy, setPushBusy] = useState(false)
  const supervisor = notificationRole === "supervisor" || notificationRole === "admin"

  const loadDevices = useCallback(async () => {
    const subscriptions = await api.get<any[]>("/api/v1/notifications/push/subscriptions")
    setDevices(subscriptions)
  }, [])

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
      setNotificationRole(np.role)
      setSupervisorEmail(np.supervisor_email || {})
      setAccountEmail(np.email || "")
      setPhone(null)
      setMaskedPhone(np.phone_masked || "")
      setTelegramAvailable(Boolean(np.telegram_available))
      setTelegramConnected(Boolean(np.telegram_connected))
      setEmailConsent(Boolean(np.email_consent && !np.email_unsubscribed))
      const prefs = np.preferences || []
      const findPref = (ch: string) => prefs.find((x: any) => x.channel === ch && x.alert_type === "*")
      const pp = findPref("push")
      const sp = findPref("sms")
      const ep = findPref("email")
      if (pp) {
        setPushEnabled(pp.enabled)
        setPushMinSev(pp.severity_minimum || "info")
      }
      const schedule = np.role === "supervisor" || np.role === "admin" ? ep : pp || sp || ep
      setQuietStart(schedule?.quiet_hours_start || "")
      setQuietEnd(schedule?.quiet_hours_end || "")
      setTz(schedule?.timezone || "Asia/Kolkata")
      setSmsConsent(Boolean(np.sms_consent && !np.sms_opted_out && sp?.enabled !== false))
      setSmsMinSev(sp?.severity_minimum === "critical" ? "critical" : "info")
      setTelegramEnabled(Boolean(findPref("telegram")?.enabled))
      if (ep) setEmailMinSev(ep.severity_minimum || "warning")
    } else {
      setNotificationRole(null)
      setNotifErr("settings.prefLoadError")
    }
    setDevices(Array.isArray(subs) ? subs : [])
  }, [])

  useEffect(() => {
    setNotificationSetup(new URLSearchParams(window.location.search).get("setup") === "notifications")
    loadAll()
  }, [loadAll])

  async function handleSaveProfile(e: React.FormEvent) {
    e.preventDefault()
    setSaved("")
    try {
      const updated = await api.patch<any>("/api/v1/auth/me", { full_name: fullName, preferred_language: lang })
      setProfile(updated)
      if (lang === "en" || lang === "hi" || lang === "kn") setAppLang(lang)
      setSaved("settings.profileSaved")
    } catch {
      setSaved("settings.profileError")
    }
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
        setNotifMsg(t("settings.pushEnabled"))
        await loadDevices()
      }
    } catch (e: any) {
      setNotifErr(e?.message || t("settings.pushError"))
    } finally {
      setPushBusy(false)
    }
  }

  async function handleRemoveDevice(subId: string) {
    setNotifErr("")
    try {
      await api.del(`/api/v1/notifications/push/subscribe?subscription_id=${encodeURIComponent(subId)}`)
      await loadDevices()
    } catch {
      setNotifErr(t("settings.removeError"))
    }
  }

  useEffect(() => {
    if (!telegramLink) return
    let active = true
    let timer: ReturnType<typeof setTimeout>
    async function refreshConnection() {
      if (!telegramLink || !active) return
      try {
        const preferences = await api.get<{ telegram_connected: boolean }>("/api/v1/notifications/preferences")
        if (!active) return
        if (preferences.telegram_connected) {
          setTelegramConnected(true)
          setTelegramLink(null)
          setTelegramMessage("settings.telegramLinked")
          return
        }
      } catch {
        // A dropped mobile connection can recover during the link window.
      }
      if (!active) return
      if (Date.now() >= telegramLink.expiresAt) {
        setTelegramLink(null)
        setTelegramError("settings.telegramExpired")
        return
      }
      timer = setTimeout(refreshConnection, 3000)
    }
    timer = setTimeout(refreshConnection, 3000)
    return () => {
      active = false
      clearTimeout(timer)
    }
  }, [telegramLink])

  async function handleTelegramLink(disconnect: boolean) {
    setTelegramBusy(true)
    setTelegramMessage("")
    setTelegramError("")
    setTelegramLink(null)
    try {
      if (disconnect) {
        await api.del("/api/v1/notifications/telegram/link")
        setTelegramConnected(false)
        setTelegramMessage("settings.telegramDisconnected")
      } else {
        const link = await api.post<{ url: string; expires_in: number }>("/api/v1/notifications/telegram/link")
        setTelegramLink({ url: link.url, expiresAt: Date.now() + link.expires_in * 1000 })
      }
    } catch {
      setTelegramError(disconnect ? "settings.telegramDisconnectError" : "settings.telegramConnectError")
    } finally {
      setTelegramBusy(false)
    }
  }

  async function handleNotificationTest(channel: "email" | "telegram") {
    setTestChannel(channel)
    setTestMessage("")
    setTestError("")
    try {
      await api.post(`/api/v1/notifications/test/${channel}`)
      setTestMessage(t(channel === "email" ? "settings.testEmailAccepted" : "settings.testTelegramAccepted"))
    } catch (error) {
      setTestError(error instanceof Error ? error.message : t("settings.testError"))
    } finally {
      setTestChannel(null)
    }
  }

  async function handleSaveNotifPrefs(e: React.FormEvent) {
    e.preventDefault()
    setNotifMsg("")
    setNotifErr("")
    setSavingNotifications(true)
    try {
      await api.put("/api/v1/notifications/preferences", {
        ...(supervisor ? {} : {
          ...(phone === null ? {} : { phone_number: phone }),
          sms_consent: smsConsent,
        }),
        email_consent: emailConsent,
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
            enabled: emailConsent,
            severity_minimum: emailMinSev,
            quiet_hours_start: quietStart || null,
            quiet_hours_end: quietEnd || null,
            timezone: tz,
          },
          ...(supervisor ? supervisorEmailTypes.map(([alert_type]) => ({
            channel: "email",
            alert_type,
            enabled: Boolean(supervisorEmail[alert_type]),
            severity_minimum: "info",
            timezone: tz,
          })) : [{
            channel: "telegram",
            alert_type: "*",
            enabled: telegramEnabled,
            severity_minimum: "info",
            quiet_hours_start: quietStart || null,
            quiet_hours_end: quietEnd || null,
            timezone: tz,
          }]),
        ].filter((pref) => !supervisor || pref.channel === "email"),
      })
      setNotifMsg(t("settings.savedPrefs"))
      setTelegramMessage("")
      await loadAll()
    } catch (err: any) {
      setNotifErr(err?.message || t("settings.savePrefsError"))
    } finally {
      setSavingNotifications(false)
    }
  }

  return (
    <AppShell>
      <div className="max-w-2xl space-y-6">
        <h1 className="font-editorial text-[26px] font-semibold">{notificationSetup ? t("settings.setup") : t("settings.title")}</h1>
        {notificationSetup && (
          <div className="text-[13px] text-[var(--text-secondary)]">
            <p>{t("settings.setupHint")}</p>
            <Link href="/" className="inline-flex min-h-[44px] items-center font-semibold underline">
              {notifMsg === t("settings.savedPrefs") ? t("settings.continue") : t("settings.skip")}
            </Link>
          </div>
        )}

        {saved && <div className="p-3 rounded-lg bg-[var(--status-ok-bg)] text-[var(--status-ok-text)] text-[13px]">{t(saved)}</div>}

        {!notificationSetup && <form onSubmit={handleSaveProfile} className="v-card p-5 space-y-4">
          <div className="font-semibold text-[15px]">{t("settings.profile")}</div>
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
            <div>
              <label className="block text-[12.5px] font-medium mb-1">{t("settings.name")}</label>
              <input className="v-input" value={fullName} onChange={(e) => setFullName(e.target.value)} />
            </div>
            <div>
              <label className="block text-[12.5px] font-medium mb-1">{t("common.email")}</label>
              <input className="v-input opacity-70" value={profile?.email || ""} readOnly disabled />
            </div>
          </div>
          <div>
            <label className="block text-[12.5px] font-medium mb-1">{t("settings.language")}</label>
            <select className="v-input max-w-xs" value={lang} onChange={(e) => setLang(e.target.value)}>
              <option value="en">English</option>
              <option value="hi">हिन्दी</option>
              <option value="kn">ಕನ್ನಡ</option>
              <option value="ta">தமிழ்</option>
            </select>
          </div>
          <button type="submit" className="v-btn-primary">{t("settings.saveProfile")} </button>
        </form>}

        {/* Web Push Device Subscription */}
        {notificationRole !== null && !supervisor && <div className="v-card p-5 space-y-4">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="font-semibold text-[15px] flex items-center gap-2">
              <Bell size={17} className="text-[var(--accent)]" />
              <span>{t("settings.push")}</span>
            </div>
            <span className="mono text-[11.5px] px-2.5 py-0.5 rounded bg-[var(--bg-raised)] capitalize">{t("settings.permission")} {pushSupported ? pushPerm : "unsupported"}
            </span>
          </div>

          {!pushSupported ? (
            <p className="text-[13px] text-[var(--text-secondary)]">{t("settings.unsupportedPush")} </p>
          ) : pushPerm === "denied" ? (
            <p className="text-[13px] text-[var(--status-danger-text)]">{t("settings.blockedPush")} </p>
          ) : (
            <button type="button" onClick={handleEnablePush} disabled={pushBusy} className="v-btn-primary">
              {pushBusy ? t("settings.subscribing") : t("settings.enablePush")}
            </button>
          )}

          {devices.length > 0 && (
            <div className="space-y-2 pt-2 border-t border-[var(--border-hairline)]">
              <div className="text-[12.5px] font-semibold">{t("settings.devices")}{devices.length})</div>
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
                    aria-label={t("settings.removeDevice")}
                  >
                    <Trash2 size={14} />
                  </button>
                </div>
              ))}
            </div>
          )}
        </div>}

        {/* Multi-Channel Preferences (SMS, Email, Quiet Hours) */}
        <form onSubmit={handleSaveNotifPrefs} className="v-card p-5 space-y-4">
          <div className="font-semibold text-[15px] flex items-center gap-2">
            <Mail size={17} className="text-[var(--accent)]" />
            <span>{supervisor ? t("settings.assignedEmail") : t("settings.preferences")}</span>
          </div>

          {notifMsg && <div role="status" className="p-3 rounded-lg bg-[var(--status-ok-bg)] text-[var(--status-ok-text)] text-[13px]">{notifMsg}</div>}
          {notifErr && <div role="alert" className="p-3 rounded-lg bg-[var(--status-danger-bg)] text-[var(--status-danger-text)] text-[13px]">{t(notifErr)}</div>}

          <fieldset disabled={notificationRole === null || savingNotifications} className="space-y-4">
            {!supervisor && <section aria-labelledby="telegram-settings-title" className="space-y-2">
              <h2 id="telegram-settings-title" className="text-sm font-semibold">{t("settings.telegram")}</h2>
              <p className="text-[13px] text-[var(--text-secondary)]">
                {t(telegramConnected ? "settings.telegramConnected" : telegramAvailable ? "settings.telegramNotConnected" : "settings.telegramUnavailable")}
              </p>
              {(telegramAvailable || telegramConnected) && (
                <div className="flex flex-wrap items-center gap-3">
                  <button type="button" className="v-btn-secondary min-h-[44px]" disabled={telegramBusy}
                    onClick={() => void handleTelegramLink(telegramConnected)}>
                    {t(telegramBusy ? "settings.telegramWorking" : telegramConnected ? "settings.telegramDisconnect" : "settings.telegramConnect")}
                  </button>
                  {telegramLink && (
                    <a href={telegramLink.url} target="_blank" rel="noopener noreferrer" className="v-btn-secondary min-h-[44px]">
                      {t("settings.telegramOpen")}
                    </a>
                  )}
                </div>
              )}
              {telegramLink && <p role="status" className="text-[13px]">{t("settings.telegramStart")}</p>}
              {telegramMessage && <p role="status" className="text-[13px] text-[var(--status-ok-text)]">{t(telegramMessage)}</p>}
              {telegramError && <p role="alert" className="text-[13px] text-[var(--status-danger-text)]">{t(telegramError)}</p>}
              <label className="flex min-h-[44px] items-center gap-2.5 text-[13.5px]">
                <input type="checkbox" checked={telegramEnabled} disabled={!telegramConnected && !telegramEnabled}
                  onChange={(e) => setTelegramEnabled(e.target.checked)} className="w-4 h-4 accent-[var(--accent)]" />
                <span>{t("settings.telegramPreference")}</span>
              </label>
            </section>}
            {!supervisor && <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <div>
                <label htmlFor="alert-phone" className="block text-[12.5px] font-medium mb-1">{t("settings.mobile")}</label>
                <input
                  id="alert-phone"
                  type="tel"
                  autoComplete="tel"
                  required={smsConsent && !(phone === null && maskedPhone)}
                  className="v-input placeholder:text-[var(--text-secondary)]"
                  placeholder={phone === null && maskedPhone ? maskedPhone : "+919876543210"}
                  value={phone ?? ""}
                  onChange={(e) => {
                    setPhone(e.target.value)
                    setSmsConsent(false)
                  }}
                />
                {maskedPhone && phone === null && (
                  <button type="button" className="v-btn-ghost mt-1 min-h-[44px]" onClick={() => {
                    setPhone("")
                    setSmsConsent(false)
                  }}>{t("settings.removeMobile")}</button>
                )}
                {maskedPhone && phone !== null && (
                  <button type="button" className="v-btn-ghost mt-1 min-h-[44px]" onClick={() => setPhone(null)}>
                    {t("settings.keepMobile")}
                  </button>
                )}
              </div>
              <div>
                <label htmlFor="alert-timezone" className="block text-[12.5px] font-medium mb-1">{t("common.timezone")}</label>
                <input id="alert-timezone" className="v-input" value={tz} onChange={(e) => setTz(e.target.value)} />
              </div>
            </div>}

            <div className="space-y-2 text-[13.5px]">
              {!supervisor && <label className="flex min-h-[44px] items-center gap-2.5 cursor-pointer">
                <input type="checkbox" checked={pushEnabled} onChange={(e) => setPushEnabled(e.target.checked)} className="w-4 h-4 accent-[var(--accent)]" />
                <span>{t("settings.pushSeverity")} {pushMinSev})</span>
              </label>}
              {!supervisor && <label className="flex min-h-[44px] items-center gap-2.5 cursor-pointer">
                <input type="checkbox" checked={smsConsent} onChange={(e) => setSmsConsent(e.target.checked)} className="w-4 h-4 accent-[var(--accent)]" />
                <span>{t("settings.smsConsent")}</span>
              </label>}
              <label className="flex min-h-[44px] items-center gap-2.5 cursor-pointer">
                <input type="checkbox" checked={emailConsent} disabled={!accountEmail} onChange={(e) => setEmailConsent(e.target.checked)} className="w-4 h-4 accent-[var(--accent)]" />
                <span>{t("settings.emailConsent")} {accountEmail || "my account email"}</span>
              </label>
            </div>

            {supervisor && (
              <fieldset disabled={!emailConsent} className="space-y-3">
                <legend className="text-sm font-semibold">{t("settings.emailTypes")}</legend>
                <div className="grid sm:grid-cols-2 gap-x-4">
                  {supervisorEmailTypes.map(([key, label]) => (
                    <label key={key} className="flex min-h-[44px] items-center gap-3 text-sm">
                      <input
                        type="checkbox"
                        checked={Boolean(supervisorEmail[key])}
                        onChange={(e) => setSupervisorEmail({ ...supervisorEmail, [key]: e.target.checked })}
                        className="w-4 h-4 accent-[var(--accent)]"
                      />
                      {label}
                    </label>
                  ))}
                </div>
                <div>
                  <label htmlFor="email-timezone" className="block text-sm font-medium mb-1">{t("settings.notificationZone")}</label>
                  <input
                    id="email-timezone"
                    className="v-input min-h-[44px] sm:max-w-xs"
                    value={tz}
                    onChange={(e) => setTz(e.target.value)}
                    maxLength={64}
                    required
                    aria-describedby="email-timezone-hint"
                  />
                  <p id="email-timezone-hint" className="mt-1 text-xs text-[var(--text-muted)]">{t("settings.zoneHint")} </p>
                </div>
              </fieldset>
            )}

            <div className="grid grid-cols-2 sm:grid-cols-3 gap-3">
              <div>
                <label htmlFor="quiet-start" className="block text-[12px] text-[var(--text-muted)] mb-1">{t("settings.quietStart")}</label>
                <input id="quiet-start" type="time" value={quietStart} onChange={(e) => setQuietStart(e.target.value)} className="v-input py-2 text-[13px]" />
              </div>
              <div>
                <label htmlFor="quiet-end" className="block text-[12px] text-[var(--text-muted)] mb-1">{t("settings.quietEnd")}</label>
                <input id="quiet-end" type="time" value={quietEnd} onChange={(e) => setQuietEnd(e.target.value)} className="v-input py-2 text-[13px]" />
              </div>
              {!supervisor && <div>
                <label htmlFor="alert-sms-severity" className="block text-[12px] text-[var(--text-muted)] mb-1">{t("settings.smsMinimum")}</label>
                <select id="alert-sms-severity" value={smsMinSev} onChange={(e) => setSmsMinSev(e.target.value)} className="v-input py-2 text-[13px]">
                  <option value="critical">{t("common.criticalOnly")}</option>
                  <option value="info">{t("settings.smsCriticalAndSensors")}</option>
                </select>
              </div>}
              <div className={supervisor ? "col-span-2 sm:col-span-1" : undefined}>
                <label htmlFor="alert-email-severity" className="block text-[12px] text-[var(--text-muted)] mb-1">{supervisor ? t("settings.otherMinimum") : t("settings.emailMinimum")}</label>
                <select id="alert-email-severity" value={emailMinSev} onChange={(e) => setEmailMinSev(e.target.value)} className="v-input min-h-[44px] py-2 text-[13px]">
                  <option value="info">{t("settings.allAlerts")}</option>
                  <option value="warning">{t("settings.warningAbove")}</option>
                  <option value="urgent">{t("settings.urgentAndCritical")}</option>
                  <option value="critical">{t("common.criticalOnly")}</option>
                </select>
              </div>
            </div>

            <button type="submit" className="v-btn-primary">
              {savingNotifications ? t("settings.saving") : t("settings.savePrefs")}
            </button>
            <section aria-labelledby="notification-test-title" className="space-y-2">
              <h2 id="notification-test-title" className="text-sm font-semibold">{t("settings.testNotifications")}</h2>
              <p className="text-[13px] text-[var(--text-secondary)]">{t("settings.testNotificationsHint")}</p>
              <div className="flex flex-wrap gap-2">
                <button type="button" className="v-btn-secondary min-h-[44px]" disabled={!accountEmail || testChannel !== null}
                  onClick={() => void handleNotificationTest("email")}>
                  {t(testChannel === "email" ? "settings.testSending" : "settings.testEmail")}
                </button>
                {!supervisor && (
                  <button type="button" className="v-btn-secondary min-h-[44px]"
                    disabled={!telegramConnected || !telegramAvailable || testChannel !== null}
                    onClick={() => void handleNotificationTest("telegram")}>
                    {t(testChannel === "telegram" ? "settings.testSending" : "settings.testTelegram")}
                  </button>
                )}
              </div>
              {testMessage && <p role="status" className="text-[13px] text-[var(--status-ok-text)]">{testMessage}</p>}
              {testError && <p role="alert" className="text-[13px] text-[var(--status-danger-text)]">{testError}</p>}
            </section>
          </fieldset>
        </form>
      </div>
    </AppShell>
  )
}
