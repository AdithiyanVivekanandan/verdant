"use client"

import React, { useCallback, useEffect, useRef, useState } from "react"
import Link from "next/link"
import {
  Mic,
  MicOff,
  Volume2,
  VolumeX,
  Send,
  X,
  ArrowUpRight,
  Radio,
  MessageSquare,
} from "lucide-react"
import { api } from "@/lib/api"
import { Lang, useI18n } from "@/lib/i18n"

interface VoiceMsg {
  id: string
  role: "user" | "assistant"
  content: string
  sources?: { label: string; moisture: string; ph: string; rain: string; field_id: number }[]
}

export function VoiceAssistant({
  open,
  onClose,
}: {
  open: boolean
  onClose: () => void
}) {
  const { lang, t } = useI18n()
  const [messages, setMessages] = useState<VoiceMsg[]>([])
  const [input, setInput] = useState("")
  const [loading, setLoading] = useState(false)
  const [conversationId, setConversationId] = useState<string | null>(null)

  const [duplexMode, setDuplexMode] = useState(true)
  const [listening, setListening] = useState(false)
  const [speaking, setSpeaking] = useState(false)
  const [muted, setMuted] = useState(false)
  const [voiceNote, setVoiceNote] = useState("voice.askAny")

  const recognitionRef = useRef<any>(null)
  const scrollRef = useRef<HTMLDivElement>(null)
  const duplexRef = useRef(duplexMode)
  const mutedRef = useRef(muted)
  const openRef = useRef(open)

  useEffect(() => {
    duplexRef.current = duplexMode
  }, [duplexMode])

  useEffect(() => {
    mutedRef.current = muted
  }, [muted])

  useEffect(() => {
    if (scrollRef.current) {
      scrollRef.current.scrollTop = scrollRef.current.scrollHeight
    }
  }, [messages, loading])

  const stopSpeaking = useCallback(() => {
    if (typeof window !== "undefined" && "speechSynthesis" in window) {
      window.speechSynthesis.cancel()
    }
    setSpeaking(false)
  }, [])

  const stopListening = useCallback(() => {
    if (recognitionRef.current) {
      try {
        recognitionRef.current.onend = null
        recognitionRef.current.stop()
      } catch {
        // ignore
      }
      recognitionRef.current = null
    }
    setListening(false)
  }, [])

  const stopAllVoice = useCallback(() => {
    stopListening()
    stopSpeaking()
  }, [stopListening, stopSpeaking])

  useEffect(() => {
    openRef.current = open
    if (!open) stopAllVoice()
    return stopAllVoice
  }, [open, stopAllVoice])

  function speakText(text: string, language: Lang = lang) {
    if (mutedRef.current || typeof window === "undefined" || !("speechSynthesis" in window)) {
      if (duplexRef.current && openRef.current) {
        startListening()
      }
      return
    }
    stopSpeaking()
    const clean = text.replace(/\*\*/g, "").replace(/[#`]/g, "")
    const utter = new SpeechSynthesisUtterance(clean)
    utter.lang = `${language}-IN`
    utter.rate = 0.98
    utter.onstart = () => {
      setSpeaking(true)
      setVoiceNote(t("voice.speaking"))
    }
    utter.onend = () => {
      setSpeaking(false)
      if (duplexRef.current && openRef.current) {
        setVoiceNote(t("voice.followup"))
        startListening()
      } else {
        setVoiceNote(t("voice.tapMic"))
      }
    }
    utter.onerror = () => {
      setSpeaking(false)
    }
    window.speechSynthesis.speak(utter)
  }

  function startListening() {
    if (typeof window === "undefined") return
    const SpeechRec = (window as any).SpeechRecognition || (window as any).webkitSpeechRecognition
    if (!SpeechRec) {
      setVoiceNote(t("voice.unsupported"))
      return
    }
    stopSpeaking()
    stopListening()

    const rec = new SpeechRec()
    rec.lang = `${lang}-IN`
    rec.interimResults = false
    rec.continuous = false

    rec.onstart = () => {
      setListening(true)
      setVoiceNote(t("voice.listening"))
    }

    rec.onresult = (event: any) => {
      const transcript = event.results?.[0]?.[0]?.transcript?.trim()
      setListening(false)
      if (transcript) {
        sendMessage(transcript, true)
      }
    }

    rec.onerror = (e: any) => {
      setListening(false)
      if (e?.error === "not-allowed") {
        setVoiceNote(t("voice.permissionDenied"))
      } else {
        setVoiceNote(t("voice.unclear"))
      }
    }

    rec.onend = () => {
      setListening(false)
    }

    recognitionRef.current = rec
    try {
      rec.start()
    } catch {
      setListening(false)
    }
  }

  async function sendMessage(text: string, fromVoice = false) {
    const trimmed = text.trim()
    if (!trimmed || loading) return
    setInput("")
    const userMsg: VoiceMsg = { id: `u-${Date.now()}`, role: "user", content: trimmed }
    setMessages((prev) => [...prev, userMsg])
    setLoading(true)
    setVoiceNote(t("voice.fetching"))

    try {
      const res = await api.post<{
        reply: string
        reply_language: Lang
        provider: string
        conversation_id: string
        sources?: VoiceMsg["sources"]
      }>("/api/v1/copilot/chat", {
        message: trimmed,
        conversation_id: conversationId,
        voice_mode: fromVoice || duplexMode,
        language: lang,
      })
      if (res.conversation_id) setConversationId(res.conversation_id)
      const botMsg: VoiceMsg = {
        id: `a-${Date.now()}`,
        role: "assistant",
        content: res.provider === "verdant_evidence" ? `${t("chat.evidenceFallback")}\n\n${res.reply}` : res.reply,
        sources: res.sources,
      }
      setMessages((prev) => [...prev, botMsg])
      if (fromVoice || !muted) {
        speakText(res.reply, res.reply_language)
      } else {
        setVoiceNote(t("voice.ready"))
      }
    } catch {
      setMessages((prev) => [
        ...prev,
        { id: `e-${Date.now()}`, role: "assistant", content: "Could not reach the farm assistant right now. Please try again." },
      ])
      setVoiceNote(t("voice.connection"))
    } finally {
      setLoading(false)
    }
  }

  if (!open) return null

  return (
    <div className="fixed inset-0 z-50 flex items-end sm:items-center justify-end sm:p-4 bg-black/35">
      <div className="w-full sm:w-[420px] h-[85vh] sm:h-[620px] bg-[var(--bg-card)] border border-[var(--border-hairline)] rounded-t-2xl sm:rounded-2xl shadow-2xl flex flex-col overflow-hidden">
        {/* Header */}
        <div className="px-4 py-3.5 border-b border-[var(--border-hairline)] flex items-center justify-between bg-[var(--bg-raised)]">
          <div className="flex items-center gap-2.5">
            <span
              className={`w-2.5 h-2.5 rounded-full ${
                listening
                  ? "bg-[var(--status-critical)]"
                  : speaking
                  ? "bg-[var(--status-healthy)]"
                  : "bg-[var(--accent)]"
              }`}
            />
            <div>
              <div className="text-[14px] font-semibold text-[var(--text-primary)]">{t("voice.browserTitle")}</div>
              <div className="text-[11px] text-[var(--text-muted)]">
                {duplexMode ? t("voice.handsFree") : t("voice.pushTalk")}
              </div>
            </div>
          </div>
          <div className="flex items-center gap-1.5">
            <button
              type="button"
              onClick={() => setDuplexMode((v) => !v)}
              title={t("voice.mode")}
              className={`px-2 py-1 rounded-md text-[11px] font-medium border transition-colors ${
                duplexMode
                  ? "bg-[var(--accent-soft)] text-[var(--accent)] border-[var(--accent)]/30"
                  : "bg-[var(--bg-card)] text-[var(--text-secondary)] border-[var(--border-hairline)]"
              }`}
            >
              <Radio size={12} className="inline mr-1" />
              {duplexMode ? t("voice.auto") : t("voice.manual")}
            </button>
            <button
              type="button"
              onClick={() => {
                if (speaking) stopSpeaking()
                setMuted((m) => !m)
              }}
              aria-label={muted ? t("voice.unmute") : t("voice.mute")}
              className="p-1.5 rounded-lg text-[var(--text-secondary)] hover:bg-[var(--bg-card)]"
            >
              {muted ? <VolumeX size={16} /> : <Volume2 size={16} />}
            </button>
            <Link
              href="/chat"
              onClick={onClose}
              title={t("nav.chat")}
              aria-label={t("nav.chat")}
              className="p-1.5 rounded-lg text-[var(--text-secondary)] hover:bg-[var(--bg-card)]"
            >
              <ArrowUpRight size={16} />
            </Link>
            <button
              type="button"
              onClick={onClose}
              aria-label={t("voice.close")}
              className="p-1.5 rounded-lg text-[var(--text-secondary)] hover:bg-[var(--bg-card)]"
            >
              <X size={16} />
            </button>
          </div>
        </div>

        {/* Messages */}
        <div ref={scrollRef} className="flex-1 overflow-y-auto p-4 space-y-3">
          {messages.length === 0 && (
            <div className="v-panel p-4 space-y-3">
              <div className="flex items-center gap-2 text-[13px] font-semibold text-[var(--text-primary)]">
                <MessageSquare size={15} className="text-[var(--accent)]" />
                <span>{t("voice.askAny")}</span>
              </div>
              <p className="text-[12.5px] text-[var(--text-secondary)] leading-relaxed">{t("voice.askHint")} </p>
              <div className="flex flex-wrap gap-1.5">
                {[
                  t("voice.firstQuestion"),
                  t("voice.secondQuestion"),
                  t("voice.thirdQuestion"),
                ].map((q) => (
                  <button
                    key={q}
                    type="button"
                    onClick={() => sendMessage(q, false)}
                    className="text-left text-[12px] px-2.5 py-1.5 rounded-lg bg-[var(--bg-card)] border border-[var(--border-hairline)] hover:border-[var(--accent)] text-[var(--text-primary)] transition-colors"
                  >
                    {q}
                  </button>
                ))}
              </div>
            </div>
          )}

          {messages.map((m) => (
            <div key={m.id} className={`flex flex-col ${m.role === "user" ? "items-end" : "items-start"}`}>
              <div
                className={`max-w-[88%] rounded-xl px-3.5 py-2.5 text-[13.5px] leading-relaxed whitespace-pre-line ${
                  m.role === "user"
                    ? "bg-[var(--accent)] text-[var(--accent-fg)]"
                    : "bg-[var(--bg-raised)] text-[var(--text-primary)] border border-[var(--border-hairline)]"
                }`}
              >
                {m.content}
              </div>
              {m.sources && m.sources.length > 0 && (
                <div className="flex flex-wrap gap-1 mt-1.5">
                  {m.sources.map((s) => (
                    <span
                      key={s.field_id}
                      className="text-[10.5px] mono px-2 py-0.5 rounded bg-[var(--bg-raised)] border border-[var(--border-hairline)] text-[var(--text-muted)]"
                    >
                      {s.label}: {s.moisture} · {s.ph}
                    </span>
                  ))}
                </div>
              )}
            </div>
          ))}

          {loading && (
            <div className="text-[12px] text-[var(--text-muted)]">{t("voice.checking")}</div>
          )}
        </div>

        {/* Voice Control Bar */}
        <div className="px-4 py-2.5 bg-[var(--bg-raised)] border-t border-[var(--border-hairline)] flex items-center justify-between gap-3">
          <span className="text-[11.5px] text-[var(--text-secondary)] truncate">{t(voiceNote)}</span>
          <button
            type="button"
            onClick={() => (listening ? stopListening() : startListening())}
            className={`shrink-0 inline-flex items-center gap-1.5 px-3 py-1.5 rounded-full text-[12.5px] font-semibold transition-colors ${
              listening
                ? "bg-[var(--status-critical)] text-white"
                : "bg-[var(--accent)] hover:bg-[var(--accent-hover)] text-[var(--accent-fg)]"
            }`}
          >
            {listening ? <MicOff size={14} /> : <Mic size={14} />}
            <span>{listening ? t("voice.stopListening") : speaking ? t("voice.interrupt") : t("voice.speak")}</span>
          </button>
        </div>

        {/* Text Input */}
        <form
          onSubmit={(e) => {
            e.preventDefault()
            sendMessage(input, false)
          }}
          className="p-3 border-t border-[var(--border-hairline)] bg-[var(--bg-card)] flex items-center gap-2"
        >
          <input
            type="text"
            value={input}
            onChange={(e) => setInput(e.target.value)}
            placeholder={t("voice.placeholder")}
            className="v-input flex-1 py-2 text-[13.5px]"
          />
          <button type="submit" disabled={!input.trim() || loading} className="v-btn-primary py-2 px-3">
            <Send size={15} />
          </button>
        </form>
      </div>
    </div>
  )
}
