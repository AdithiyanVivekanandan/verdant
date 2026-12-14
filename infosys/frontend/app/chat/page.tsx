"use client"

import React, { useCallback, useEffect, useRef, useState } from "react"
import Link from "next/link"
import { SpeakButton } from "@/components/SpeakButton"
import { Lang, useI18n } from "@/lib/i18n"
import { AppShell } from "@/components/AppShell"
import { api, getAuthToken } from "@/lib/api"
import {
  Send,
  Plus,
  Trash2,
  ImagePlus,
  Mic,
  MessageSquare,
  History,
  X,
  Sparkles,
  ExternalLink,
  ShieldAlert,
  CheckCircle2,
} from "lucide-react"

import type { FieldOption } from "@/lib/farmData"

interface ThreadItem {
  id: string
  title: string
  language: string
  last_message_at: string
}

interface ChatSource {
  label: string
  moisture: string
  ph: string
  rain: string
  field_id: number
}

interface VisionResult {
  diagnosis_label: string
  confidence: number | null
  severity: string
  recommendations: string[]
  provider: string
  imagePreview?: string
}

interface ChatMessage {
  id: string
  role: "user" | "assistant"
  content: string
  sources?: ChatSource[]
  followups?: string[]
  vision?: VisionResult
  replyLanguage?: Lang
  evidenceFallback?: boolean
}

export default function ChatPage() {
  const { lang, t } = useI18n()
  const [threads, setThreads] = useState<ThreadItem[]>([])
  const [activeConvId, setActiveConvId] = useState<string | null>(null)
  const [messages, setMessages] = useState<ChatMessage[]>([])
  const [fields, setFields] = useState<FieldOption[]>([])
  const [fieldError, setFieldError] = useState("")
  const [selectedFieldId, setSelectedFieldId] = useState<number | null>(null)
  const [input, setInput] = useState("")
  const [sending, setSending] = useState(false)
  const [uploadingImage, setUploadingImage] = useState(false)
  const [sidebarOpen, setSidebarOpen] = useState(false)
  const [listening, setListening] = useState(false)
  const [voiceBusy, setVoiceBusy] = useState(false)
  const [voiceError, setVoiceError] = useState("")
  const recorder = useRef<MediaRecorder | null>(null)
  const cancelVoice = useRef<(() => void) | undefined>()
  useEffect(() => () => cancelVoice.current?.(), [])

  const fileInputRef = useRef<HTMLInputElement>(null)
  const scrollRef = useRef<HTMLDivElement>(null)

  const loadThreads = useCallback(async () => {
    try {
      const list = await api.get<ThreadItem[]>("/api/v1/conversations/")
      setThreads(Array.isArray(list) ? list : [])
    } catch {
      setThreads([])
    }
  }, [])

  useEffect(() => {
    loadThreads()
    let active = true
    api.get<FieldOption[]>("/api/v1/fields/")
      .then((options) => {
        if (!active) return
        setFields(options)
        setSelectedFieldId((id) => options.some((field) => field.id === id) ? id : null)
      })
      .catch((error: Error) => {
        if (active) setFieldError(error.message)
      })
    return () => { active = false }
  }, [loadThreads])

  useEffect(() => {
    if (scrollRef.current) {
      scrollRef.current.scrollTop = scrollRef.current.scrollHeight
    }
  }, [messages, sending, uploadingImage])

  async function selectThread(id: string) {
    setActiveConvId(id)
    setSidebarOpen(false)
    try {
      const detail = await api.get<{ id: string; title: string; messages: { id: string; role: "user" | "assistant"; content: string }[] }>(
        `/api/v1/conversations/${id}`
      )
      setMessages(
        (detail.messages || []).map((m) => ({
          id: m.id,
          role: m.role,
          content: m.content,
        }))
      )
    } catch {
      setMessages([])
    }
  }

  function startNewChat() {
    setActiveConvId(null)
    setMessages([])
    setSidebarOpen(false)
  }

  async function deleteThread(id: string, e: React.MouseEvent) {
    e.stopPropagation()
    try {
      await api.del(`/api/v1/conversations/${id}`)
      setThreads((prev) => prev.filter((t) => t.id !== id))
      if (activeConvId === id) {
        startNewChat()
      }
    } catch {
      // ignore
    }
  }

  async function sendPrompt(text: string) {
    const trimmed = text.trim()
    if (!trimmed || sending) return
    setInput("")
    const userMsg: ChatMessage = { id: `u-${Date.now()}`, role: "user", content: trimmed }
    setMessages((prev) => [...prev, userMsg])
    setSending(true)

    try {
      const res = await api.post<{
        reply: string
        provider: string
        reply_language: Lang
        conversation_id: string
        sources?: ChatSource[]
        follow_up_questions?: string[]
      }>("/api/v1/copilot/chat", {
        message: trimmed,
        conversation_id: activeConvId,
        field_id: selectedFieldId,
        language: lang,
        voice_mode: false,
      })

      if (res.conversation_id && res.conversation_id !== activeConvId) {
        setActiveConvId(res.conversation_id)
        loadThreads()
      }

      setMessages((prev) => [
        ...prev,
        {
          id: `a-${Date.now()}`,
          role: "assistant",
          content: res.reply,
          replyLanguage: res.reply_language,
          evidenceFallback: res.provider === "verdant_evidence",
          sources: res.sources,
          followups: res.follow_up_questions,
        },
      ])
    } catch {
      setMessages((prev) => [
        ...prev,
        {
          id: `err-${Date.now()}`,
          role: "assistant",
          content: t("chat.responseError"),
        },
      ])
    } finally {
      setSending(false)
    }
  }

  async function handleImageUpload(e: React.ChangeEvent<HTMLInputElement>) {
    const file = e.target.files?.[0]
    if (!file) return
    e.target.value = ""

    const previewUrl = URL.createObjectURL(file)
    const activeField = fields.find((f) => f.id === selectedFieldId)
    const cropHint = activeField?.crop_type

    setMessages((prev) => [
      ...prev,
      {
        id: `img-u-${Date.now()}`,
        role: "user",
        content: `Uploaded leaf photo for ML disease detection (${activeField?.field_name || t("chat.farm")})`,
        vision: {
          diagnosis_label: "",
          confidence: 0,
          severity: "",
          recommendations: [],
          provider: "",
          imagePreview: previewUrl,
        },
      },
    ])

    setUploadingImage(true)
    try {
      const form = new FormData()
      form.append("file", file)
      if (selectedFieldId) form.append("field_id", String(selectedFieldId))
      if (cropHint) form.append("crop_type", cropHint)

      const token = getAuthToken()
      const res = await fetch("/api/v1/vision/diagnose-upload", {
        method: "POST",
        headers: token ? { Authorization: `Bearer ${token}` } : {},
        body: form,
      })
      if (!res.ok) throw new Error("Vision analysis failed")
      const data: VisionResult = await res.json()

      setMessages((prev) => [
        ...prev,
        {
          id: `img-a-${Date.now()}`,
          role: "assistant",
          content: `**Leaf assessment**: **${data.diagnosis_label}**${data.confidence == null ? "" : ` (${Math.round(data.confidence * 100)}% model score)`}.`,
          vision: data,
          followups: [
            `How should I treat ${data.diagnosis_label} on ${cropHint || "this crop"}?`,
            `Should I adjust irrigation for ${activeField?.field_name || "this field"}?`,
          ],
        },
      ])
    } catch {
      setMessages((prev) => [
        ...prev,
        {
          id: `img-err-${Date.now()}`,
          role: "assistant",
          content: "Could not analyze the uploaded leaf image. Ensure it is a clear JPEG/PNG photo and try again.",
        },
      ])
    } finally {
      setUploadingImage(false)
    }
  }

  function appendTranscript(transcript: string) {
    setInput((prev) => prev ? `${prev} ${transcript}` : transcript)
  }

  function browserDictation() {
    const SpeechRec = (window as any).SpeechRecognition || (window as any).webkitSpeechRecognition
    if (!SpeechRec) return setVoiceError("voice.browserUnavailable")
    const recognition = new SpeechRec()
    recognition.lang = `${lang}-IN`
    recognition.onresult = (event: any) => {
      const transcript = event.results?.[0]?.[0]?.transcript?.trim()
      if (transcript) appendTranscript(transcript)
    }
    recognition.onerror = () => setVoiceError("voice.browserUnavailable")
    recognition.onend = () => setVoiceBusy(false)
    try {
      cancelVoice.current = () => recognition.abort()
      setVoiceBusy(true)
      setVoiceError("")
      recognition.start()
    } catch {
      setVoiceBusy(false)
      setVoiceError("voice.browserUnavailable")
    }
  }

  async function toggleVoiceDictation() {
    if (recorder.current?.state === "recording") {
      recorder.current.stop()
      return
    }
    if (!navigator.mediaDevices?.getUserMedia || typeof MediaRecorder === "undefined") {
      setVoiceError("voice.unavailable")
      return
    }
    const controller = new AbortController()
    let stream: MediaStream | undefined
    let timer: number | undefined
    cancelVoice.current = () => {
      controller.abort()
      window.clearTimeout(timer)
      stream?.getTracks().forEach((track) => track.stop())
    }
    setVoiceBusy(true)
    setVoiceError("")
    try {
      stream = await navigator.mediaDevices.getUserMedia({ audio: true })
      if (controller.signal.aborted) {
        stream.getTracks().forEach((track) => track.stop())
        return
      }
      const recording = new MediaRecorder(stream)
      const chunks: Blob[] = []
      recording.ondataavailable = (event) => chunks.push(event.data)
      recording.onstop = async () => {
        window.clearTimeout(timer)
        stream?.getTracks().forEach((track) => track.stop())
        recorder.current = null
        if (controller.signal.aborted) return
        setListening(false)
        try {
          const token = getAuthToken()
          if (!token) throw new Error("Sign-in required")
          const audio = new Blob(chunks, { type: recording.mimeType })
          const response = await fetch(`/api/v1/speech/transcribe?language=${lang}`, {
            method: "POST", body: audio, signal: controller.signal,
            headers: { Authorization: `Bearer ${token}`, "Content-Type": audio.type },
          })
          if (!response.ok) throw new Error("Transcription failed")
          const data = await response.json()
          appendTranscript(data.transcript)
        } catch {
          if (!controller.signal.aborted) setVoiceError("voice.unavailable")
        } finally {
          if (!controller.signal.aborted) setVoiceBusy(false)
        }
      }
      recording.onerror = () => {
        if (controller.signal.aborted) return
        cancelVoice.current?.()
        recorder.current = null
        setListening(false)
        setVoiceBusy(false)
        setVoiceError("voice.unavailable")
      }
      recording.start()
      recorder.current = recording
      timer = window.setTimeout(() => {
        if (recording.state === "recording") recording.stop()
      }, 20_000)
      setListening(true)
    } catch {
      if (!controller.signal.aborted) {
        cancelVoice.current?.()
        setVoiceBusy(false)
        setVoiceError("voice.unavailable")
      }
    }
  }

  return (
    <AppShell>
      <div className="flex h-[calc(100vh-140px)] md:h-[calc(100vh-64px)] rounded-2xl border border-[var(--border-hairline)] bg-[var(--bg-card)] overflow-hidden relative">
        {/* Saved Chats Sidebar (Desktop + Mobile Drawer) */}
        <aside
          className={`${
            sidebarOpen ? "flex fixed inset-y-0 left-0 z-50 w-72 shadow-2xl" : "hidden"
          } md:flex md:static md:w-64 md:shrink-0 flex-col border-r border-[var(--border-hairline)] bg-[var(--bg-raised)]`}
        >
          <div className="p-3.5 border-b border-[var(--border-hairline)] flex items-center justify-between gap-2">
            <button
              type="button"
              onClick={startNewChat}
              className="v-btn-primary flex-1 justify-center py-2 text-[13px]"
            >
              <Plus size={15} />
              <span>{t("chat.new")}</span>
            </button>
            <button
              type="button"
              onClick={() => setSidebarOpen(false)}
              className="md:hidden p-2 rounded-lg text-[var(--text-secondary)]"
            >
              <X size={18} />
            </button>
          </div>

          <div className="flex-1 overflow-y-auto p-2.5 space-y-1">
            <div className="px-2 py-1 text-[11px] font-semibold text-[var(--text-muted)]">{t("chat.saved")} </div>
            {threads.length === 0 ? (
              <div className="px-2 py-4 text-[12.5px] text-[var(--text-muted)]">{t("chat.savedHint")} </div>
            ) : (
              threads.map((thread) => (
                <div
                  key={thread.id}
                  onClick={() => selectThread(thread.id)}
                  className={`group flex items-center justify-between gap-2 px-2.5 py-2 rounded-lg cursor-pointer text-[13px] transition-colors ${
                    activeConvId === thread.id
                      ? "bg-[var(--accent-soft)] text-[var(--accent)] font-semibold"
                      : "text-[var(--text-secondary)] hover:bg-[var(--bg-card)]"
                  }`}
                >
                  <div className="flex items-center gap-2 min-w-0">
                    <MessageSquare size={14} className="shrink-0" />
                    <span className="truncate">{thread.title}</span>
                  </div>
                  <button
                    type="button"
                    onClick={(e) => deleteThread(thread.id, e)}
                    aria-label={t("chat.delete")}
                    className="opacity-0 group-hover:opacity-100 p-1 text-[var(--text-muted)] hover:text-[var(--status-critical)]"
                  >
                    <Trash2 size={13} />
                  </button>
                </div>
              ))
            )}
          </div>
        </aside>

        {/* Main Chat Area */}
        <div className="flex-1 flex flex-col min-w-0">
          {/* Top Bar */}
          <div className="px-4 py-3 border-b border-[var(--border-hairline)] flex flex-wrap items-center justify-between gap-2 bg-[var(--bg-card)]">
            <div className="flex items-center gap-2">
              <button
                type="button"
                onClick={() => setSidebarOpen(true)}
                className="md:hidden v-btn-secondary py-1.5 px-2.5 text-[12px]"
              >
                <History size={14} />
                <span>{t("chat.history")}</span>
              </button>
              <div>
                <h1 className="font-editorial text-[19px] font-semibold leading-tight">{t("nav.chat")}</h1>
                <p className="text-[11.5px] text-[var(--text-muted)]">{t("chat.subtitle")} </p>
              </div>
            </div>

            {fieldError && <p role="status">{t("common.fieldError")}</p>}
            {fields.length > 0 && (
              <select
                value={selectedFieldId ?? ""}
                onChange={(e) => setSelectedFieldId(e.target.value ? Number(e.target.value) : null)}
                aria-label={t("chat.scope")}
                className="v-input w-auto max-w-[200px] py-1.5 px-2.5 text-[12.5px]"
              >
                <option value="">{t("chat.farm")}</option>
                {fields.map((f) => (
                  <option key={f.id} value={f.id}>
                    {f.field_name}
                  </option>
                ))}
              </select>
            )}
          </div>

          {/* Messages */}
          <div ref={scrollRef} className="flex-1 overflow-y-auto p-4 sm:p-6 space-y-4">
            {messages.length === 0 && (
              <div className="max-w-xl mx-auto py-8 space-y-5">
                <div className="space-y-1.5">
                  <div className="inline-flex items-center gap-1.5 text-[12px] font-semibold text-[var(--accent)]">
                    <Sparkles size={14} />
                    <span>{t("chat.intro")}</span>
                  </div>
                  <h2 className="font-editorial text-[24px] font-semibold text-[var(--text-primary)]">{t("chat.ask")} </h2>
                  <p className="text-[13.5px] text-[var(--text-secondary)]">{t("chat.context")} </p>
                </div>

                <div className="grid grid-cols-1 sm:grid-cols-2 gap-2.5">
                  {[
                    "Give me a full summary of all my fields today",
                    "What is the next best crop to grow for max profit?",
                    "Check soil pH and 128h rain across my fields",
                    "Which field is closest to flowering or harvest?",
                  ].map((q) => (
                    <button
                      key={q}
                      type="button"
                      onClick={() => sendPrompt(q)}
                      className="text-left p-3 rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-raised)] hover:border-[var(--accent)] text-[13px] font-medium text-[var(--text-primary)] transition-colors"
                    >
                      {q}
                    </button>
                  ))}
                </div>
              </div>
            )}

            {messages.map((m) => (
              <div key={m.id} className={`flex flex-col ${m.role === "user" ? "items-end" : "items-start"}`}>
                {/* Perplexity-style Live Sources */}
                {m.role === "assistant" && m.sources && m.sources.length > 0 && (
                  <div className="flex flex-wrap gap-1.5 mb-1.5">
                    {m.sources.map((s) => (
                      <Link
                        key={s.field_id}
                        href={`/fields/${s.field_id}`}
                        className="inline-flex items-center gap-1 text-[11px] mono px-2 py-0.5 rounded-md bg-[var(--bg-raised)] border border-[var(--border-hairline)] hover:border-[var(--accent)] text-[var(--text-secondary)]"
                      >
                        <span>{s.label} · {s.moisture} · {s.ph} · {s.rain}</span>
                        <ExternalLink size={10} />
                      </Link>
                    ))}
                  </div>
                )}

                <div
                  className={`max-w-[90%] sm:max-w-[78%] rounded-2xl px-4 py-3 text-[14px] leading-relaxed whitespace-pre-line ${
                    m.role === "user"
                      ? "bg-[var(--accent)] text-[var(--accent-fg)]"
                      : "bg-[var(--bg-raised)] text-[var(--text-primary)] border border-[var(--border-hairline)]"
                  }`}
                >
                  {m.vision?.imagePreview && (
                    // User-selected object URLs stay in the browser.
                    // eslint-disable-next-line @next/next/no-img-element
                    <img
                      src={m.vision.imagePreview}
                      alt={t("chat.leaf")}
                      className="w-48 h-36 object-cover rounded-lg mb-2 border border-white/20"
                    />
                  )}
                  {m.evidenceFallback && <p className="mb-2 text-sm">{t("chat.evidenceFallback")}</p>}
                  <div lang={m.replyLanguage}>{m.content}</div>
                  {m.replyLanguage && (
                    <div className="mt-2">
                      <SpeakButton source={{ kind: "text", text: m.content.slice(0, 2500) }} language={m.replyLanguage} />
                    </div>
                  )}

                  {m.vision && m.vision.diagnosis_label && (
                    <div className="mt-3 p-3 rounded-xl bg-[var(--bg-card)] border border-[var(--border-hairline)] space-y-2 text-[13px]">
                      <div className="flex items-center justify-between gap-2">
                        <span className="font-semibold flex items-center gap-1.5 text-[var(--text-primary)]">
                          {m.vision.diagnosis_label.toLowerCase().includes("healthy") ? (
                            <CheckCircle2 size={15} className="text-[var(--status-healthy)]" />
                          ) : (
                            <ShieldAlert size={15} className="text-[var(--status-warning)]" />
                          )}
                          {m.vision.diagnosis_label}
                        </span>
                        <span className="mono text-[11.5px] text-[var(--text-muted)]">
                          {m.vision.confidence == null ? "" : `${Math.round(m.vision.confidence * 100)}% model score · `}{m.vision.provider}
                        </span>
                      </div>
                      {m.vision.recommendations?.length > 0 && (
                        <ul className="list-disc pl-4 space-y-1 text-[12.5px] text-[var(--text-secondary)]">
                          {m.vision.recommendations.map((r, i) => (
                            <li key={i}>{r}</li>
                          ))}
                        </ul>
                      )}
                    </div>
                  )}
                </div>

                {/* Follow-up Suggestions */}
                {m.role === "assistant" && m.followups && m.followups.length > 0 && (
                  <div className="flex flex-wrap gap-1.5 mt-2">
                    {m.followups.map((fq) => (
                      <button
                        key={fq}
                        type="button"
                        onClick={() => sendPrompt(fq)}
                        className="text-[12px] px-2.5 py-1 rounded-full bg-[var(--bg-card)] border border-[var(--border-hairline)] hover:border-[var(--accent)] text-[var(--text-secondary)] hover:text-[var(--accent)] transition-colors"
                      >
                        {fq}
                      </button>
                    ))}
                  </div>
                )}
              </div>
            ))}

            {(sending || uploadingImage) && (
              <div className="text-[13px] text-[var(--text-muted)]">
                {uploadingImage ? t("chat.scanning") : t("chat.fetching")}
              </div>
            )}
          </div>

          {voiceError && (
            <div className="flex flex-wrap items-center gap-2 px-3 py-2 text-sm">
              <p role="status">{t(voiceError)}</p>
              {voiceError !== "voice.browserUnavailable" && (
                <button type="button" className="v-btn-secondary min-h-11" disabled={voiceBusy} onClick={browserDictation}>
                  {t("voice.browserDictation")}
                </button>
              )}
            </div>
          )}
          {/* Composer */}
          <form
            onSubmit={(e) => {
              e.preventDefault()
              sendPrompt(input)
            }}
            className="p-3 border-t border-[var(--border-hairline)] bg-[var(--bg-card)] flex items-center gap-2"
          >
            <input
              ref={fileInputRef}
              type="file"
              accept="image/*"
              onChange={handleImageUpload}
              className="hidden"
            />
            <button
              type="button"
              onClick={() => fileInputRef.current?.click()}
              title={t("chat.upload")}
              className="v-btn-secondary p-2.5 shrink-0"
            >
              <ImagePlus size={18} />
            </button>
            <button
              type="button"
              onClick={toggleVoiceDictation}
              disabled={voiceBusy && !listening}
              aria-pressed={listening}
              aria-label={t(listening ? "voice.stop" : "voice.record")}
              title={t(listening ? "voice.stop" : "voice.record")}
              className={`v-btn-secondary p-2.5 shrink-0 ${listening ? "border-[var(--status-critical)] text-[var(--status-critical)]" : ""}`}
            >
              <Mic size={18} />
            </button>
            <input
              type="text"
              value={input}
              onChange={(e) => setInput(e.target.value)}
              placeholder={t("chat.placeholder.detail")}
              className="v-input min-w-0 flex-1 py-2.5 text-[14px]"
            />
            <button
              type="submit"
              disabled={!input.trim() || sending}
              className="v-btn-primary py-2.5 px-4 shrink-0"
            >
              <Send size={16} />
              <span className="hidden sm:inline">{t("chat.send")}</span>
            </button>
          </form>
        </div>
      </div>
    </AppShell>
  )
}
