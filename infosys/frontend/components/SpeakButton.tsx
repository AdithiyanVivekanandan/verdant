"use client"

import { useState } from "react"
import { Volume2 } from "lucide-react"
import { api } from "@/lib/api"
import { Lang, useI18n } from "@/lib/i18n"

type SpeechSource = { kind: "text"; text: string; source_language?: "en" } |
  { kind: "alert"; id: string } | { kind: "schedule"; id: number }

export function SpeakButton({ source, language }: { source: SpeechSource; language?: Lang }) {
  const { lang, t } = useI18n()
  const speechLang = language ?? lang
  const [busy, setBusy] = useState(false)
  const [result, setResult] = useState<{ audio: string | null; text: string } | null>(null)
  const [failed, setFailed] = useState(false)
  const [browserFailed, setBrowserFailed] = useState(false)

  async function prepare() {
    setBusy(true)
    setResult(null)
    setFailed(false)
    setBrowserFailed(false)
    try {
      setResult(await api.post("/api/v1/speech/synthesize", { ...source, language: speechLang }))
    } catch {
      setFailed(true)
    } finally {
      setBusy(false)
    }
  }

  const translatedText = source.kind === "text" && source.source_language && source.source_language !== speechLang

  function speakInBrowser() {
    const text = result?.text ?? (source.kind === "text" ? source.text : "")
    const synthesis = window.speechSynthesis
    if (!synthesis || !text) return setBrowserFailed(true)
    const voice = synthesis.getVoices().find((item) => item.lang.toLowerCase().split("-")[0] === speechLang)
    if (!voice) return setBrowserFailed(true)
    setBrowserFailed(false)
    synthesis.cancel()
    const utterance = new SpeechSynthesisUtterance(text)
    utterance.voice = voice
    utterance.lang = voice.lang
    utterance.onerror = () => setBrowserFailed(true)
    synthesis.speak(utterance)
  }

  const fallback = (result && !result.audio) || (failed && source.kind === "text" && !translatedText)
  return (
    <div className="min-w-0 space-y-2 text-sm">
      <button type="button" className="v-btn-secondary min-h-11" disabled={busy} onClick={prepare}>
        <Volume2 size={16} aria-hidden /> {busy ? t("voice.preparing") : t("voice.listen")}
      </button>
      {(source.kind !== "text" || translatedText) && result?.text && <p lang={speechLang}>{result.text}</p>}
      {result?.audio && (
        <audio aria-label={t("voice.listen")} controls preload="none" className="max-w-full"
          src={`data:audio/wav;base64,${result.audio}`} onError={() => {
            setResult({ ...result, audio: null })
          }} />
      )}
      {(failed || fallback) && <p role="status">{t("voice.unavailable")}</p>}
      {fallback && (
        <button type="button" className="v-btn-secondary min-h-11" onClick={speakInBrowser}>
          {t("voice.browserPlayback")}
        </button>
      )}
      {browserFailed && <p role="status">{t("voice.browserUnavailable")}</p>}
    </div>
  )
}
