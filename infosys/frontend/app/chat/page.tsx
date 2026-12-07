"use client"

import React, { useCallback, useEffect, useRef, useState } from "react"
import Link from "next/link"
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
  confidence: number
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
}

export default function ChatPage() {
  const [threads, setThreads] = useState<ThreadItem[]>([])
  const [activeConvId, setActiveConvId] = useState<string | null>(null)
  const [messages, setMessages] = useState<ChatMessage[]>([])
  const [fields, setFields] = useState<any[]>([])
  const [selectedFieldId, setSelectedFieldId] = useState<number | null>(null)
  const [input, setInput] = useState("")
  const [sending, setSending] = useState(false)
  const [uploadingImage, setUploadingImage] = useState(false)
  const [sidebarOpen, setSidebarOpen] = useState(false)
  const [listening, setListening] = useState(false)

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
    api
      .get<any[]>("/api/v1/fields/")
      .then((res) => {
        if (Array.isArray(res) && res.length > 0) {
          setFields(res)
          setSelectedFieldId(res[0].id)
        }
      })
      .catch(() => {})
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
        conversation_id: string
        sources?: ChatSource[]
        follow_up_questions?: string[]
      }>("/api/v1/copilot/chat", {
        message: trimmed,
        conversation_id: activeConvId,
        field_id: selectedFieldId,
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
          content: "Could not fetch farm response. Please check your connection and try again.",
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
    const cropHint = activeField?.crop_type || "Tomato"

    setMessages((prev) => [
      ...prev,
      {
        id: `img-u-${Date.now()}`,
        role: "user",
        content: `Uploaded leaf photo for ML disease detection (${activeField ? activeField.field_name : cropHint})`,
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
      form.append("crop_type", cropHint)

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
          content: `**Plant Pathology ML Result**: **${data.diagnosis_label}** (${Math.round(data.confidence * 100)}% confidence, severity: ${data.severity}).`,
          vision: data,
          followups: [
            `How should I treat ${data.diagnosis_label} on ${cropHint}?`,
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

  function startVoiceDictation() {
    if (typeof window === "undefined") return
    const SpeechRec = (window as any).SpeechRecognition || (window as any).webkitSpeechRecognition
    if (!SpeechRec) return
    const rec = new SpeechRec()
    rec.lang = "en-IN"
    rec.onstart = () => setListening(true)
    rec.onend = () => setListening(false)
    rec.onresult = (ev: any) => {
      const t = ev.results?.[0]?.[0]?.transcript?.trim()
      if (t) setInput((prev) => (prev ? `${prev} ${t}` : t))
    }
    rec.start()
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
              <span>New Chat</span>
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
            <div className="px-2 py-1 text-[11px] font-semibold text-[var(--text-muted)]">
              Saved Conversations
            </div>
            {threads.length === 0 ? (
              <div className="px-2 py-4 text-[12.5px] text-[var(--text-muted)]">
                Your chats are saved automatically with full follow-up memory.
              </div>
            ) : (
              threads.map((t) => (
                <div
                  key={t.id}
                  onClick={() => selectThread(t.id)}
                  className={`group flex items-center justify-between gap-2 px-2.5 py-2 rounded-lg cursor-pointer text-[13px] transition-colors ${
                    activeConvId === t.id
                      ? "bg-[var(--accent-soft)] text-[var(--accent)] font-semibold"
                      : "text-[var(--text-secondary)] hover:bg-[var(--bg-card)]"
                  }`}
                >
                  <div className="flex items-center gap-2 min-w-0">
                    <MessageSquare size={14} className="shrink-0" />
                    <span className="truncate">{t.title}</span>
                  </div>
                  <button
                    type="button"
                    onClick={(e) => deleteThread(t.id, e)}
                    aria-label="Delete conversation"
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
                <span>History</span>
              </button>
              <div>
                <h1 className="font-editorial text-[19px] font-semibold leading-tight">Ask Verdant</h1>
                <p className="text-[11.5px] text-[var(--text-muted)]">
                  Live farm memory · Follow-ups · Leaf disease ML scan
                </p>
              </div>
            </div>

            {fields.length > 0 && (
              <select
                value={selectedFieldId ?? ""}
                onChange={(e) => setSelectedFieldId(Number(e.target.value))}
                className="v-input w-auto max-w-[200px] py-1.5 px-2.5 text-[12.5px]"
              >
                {fields.map((f) => (
                  <option key={f.id} value={f.id}>
                    Context: {f.field_name}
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
                    <span>Perplexity-style Farm Intelligence</span>
                  </div>
                  <h2 className="font-editorial text-[24px] font-semibold text-[var(--text-primary)]">
                    Ask anything about any field, or upload a leaf photo
                  </h2>
                  <p className="text-[13.5px] text-[var(--text-secondary)]">
                    Every answer fetches your live moisture, 128h rain, soil pH, crop growth stage, and ML models, and remembers your conversation for follow-ups.
                  </p>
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
                    <img
                      src={m.vision.imagePreview}
                      alt="Uploaded crop leaf"
                      className="w-48 h-36 object-cover rounded-lg mb-2 border border-white/20"
                    />
                  )}
                  <div>{m.content}</div>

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
                          {Math.round(m.vision.confidence * 100)}% conf · {m.vision.provider}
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
                {uploadingImage ? "Running 22-class EfficientNet-B0 pathology scan..." : "Fetching live field & ML data..."}
              </div>
            )}
          </div>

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
              title="Upload leaf photo for ML disease detection"
              className="v-btn-secondary p-2.5 shrink-0"
            >
              <ImagePlus size={18} />
            </button>
            <button
              type="button"
              onClick={startVoiceDictation}
              title="Voice input"
              className={`v-btn-secondary p-2.5 shrink-0 ${listening ? "border-[var(--status-critical)] text-[var(--status-critical)]" : ""}`}
            >
              <Mic size={18} />
            </button>
            <input
              type="text"
              value={input}
              onChange={(e) => setInput(e.target.value)}
              placeholder="Ask follow-ups about any field, pH, rain, or next crop..."
              className="v-input flex-1 py-2.5 text-[14px]"
            />
            <button
              type="submit"
              disabled={!input.trim() || sending}
              className="v-btn-primary py-2.5 px-4 shrink-0"
            >
              <Send size={16} />
              <span className="hidden sm:inline">Send</span>
            </button>
          </form>
        </div>
      </div>
    </AppShell>
  )
}
