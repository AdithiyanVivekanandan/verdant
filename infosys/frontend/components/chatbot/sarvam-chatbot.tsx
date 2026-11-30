"use client"

import Box from "@mui/material/Box"
import { useState, useRef, useEffect } from "react"
import { useTranslation } from "react-i18next"
import {
  MessageSquare,
  X,
  Send,
  Sparkles,
  Bot,
  User,
  CheckCircle2,
  Calendar,
  Droplets,
  AlertCircle,
  HelpCircle,
  Play,
} from "lucide-react"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { api } from "@/lib/api"
import type { FieldSummary, TodaySchedule, WeatherCurrent } from "@/lib/types"

interface Message {
  id: string
  sender: "user" | "bot"
  text: string
  action?: {
    type: string
    title: string
    scheduleId?: number
    fieldId?: number
    volume?: number
    durationMinutes?: number
    time?: string
    description?: string
  }
  executed?: boolean
  timestamp: string
}

interface SarvamChatbotProps {
  fields?: FieldSummary[]
  weather?: WeatherCurrent | null
  schedule?: TodaySchedule | null
  open?: boolean
  onToggle?: () => void
  onScheduleUpdated?: () => void
}

export function SarvamChatbot({
  fields = [],
  weather,
  schedule,
  open: controlledOpen,
  onToggle,
  onScheduleUpdated,
}: SarvamChatbotProps) {
  const { t, i18n } = useTranslation()
  const [internalOpen, setInternalOpen] = useState(false)
  const isOpen = controlledOpen !== undefined ? controlledOpen : internalOpen
  const toggle = onToggle || (() => setInternalOpen((prev) => !prev))

  const [input, setInput] = useState("")
  const [loading, setLoading] = useState(false)
  const [executingActionId, setExecutingActionId] = useState<string | null>(null)
  const messagesEndRef = useRef<HTMLDivElement>(null)

  const [messages, setMessages] = useState<Message[]>([
    {
      id: "init-1",
      sender: "bot",
      text: "Namaste! I am your **Verdant Agronomist & Student AI Assistant**.\n\nI can check your real-time field telemetry, explain agronomic science (FAO-56, wilting points, crop coefficients), or execute irrigation actions directly from our conversation.\n\nHow can I help you today?",
      timestamp: new Date().toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" }),
    },
  ])

  const scrollToBottom = () => {
    messagesEndRef.current?.scrollIntoView({ behavior: "smooth" })
  }

  useEffect(() => {
    if (isOpen) {
      scrollToBottom()
    }
  }, [messages, isOpen])

  const handleSend = async (customPrompt?: string) => {
    const textToSend = (customPrompt || input).trim()
    if (!textToSend || loading) return

    const userMsg: Message = {
      id: `u-${Date.now()}`,
      sender: "user",
      text: textToSend,
      timestamp: new Date().toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" }),
    }

    setMessages((prev) => [...prev, userMsg])
    setInput("")
    setLoading(true)

    try {
      const res = await fetch("/api/sarvam-chat", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          message: textToSend,
          language: i18n.language || "en",
          farmerContext: {
            fields: fields.map((f) => ({
              id: f.id,
              field_name: f.field_name,
              crop_type: f.crop_type,
              latest_moisture: f.latest_moisture,
              status: f.status,
            })),
            weather: {
              temperature: weather?.temperature,
              humidity: weather?.humidity,
              conditions: weather?.conditions,
              rainfall: weather?.rainfall,
            },
            todaySchedule: {
              entries: schedule?.entries?.map((e) => ({
                id: e.id,
                field_id: e.field_id,
                field_name: e.field_name,
                estimated_volume_litres: e.estimated_volume_litres,
                recommended_start_time: e.recommended_start_time,
                status: e.status,
                priority: e.priority,
              })),
            },
          },
        }),
      })

      const data = await res.json()
      const botMsg: Message = {
        id: `b-${Date.now()}`,
        sender: "bot",
        text: data.reply || "I am analyzing your field records.",
        action: data.action,
        timestamp: new Date().toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" }),
      }
      setMessages((prev) => [...prev, botMsg])
    } catch (err) {
      setMessages((prev) => [
        ...prev,
        {
          id: `b-err-${Date.now()}`,
          sender: "bot",
          text: "I experienced a temporary communication glitch. Please try again.",
          timestamp: new Date().toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" }),
        },
      ])
    } finally {
      setLoading(false)
    }
  }

  const handleExecuteAction = async (msg: Message) => {
    if (!msg.action || msg.executed) return
    setExecutingActionId(msg.id)

    try {
      const { action } = msg
      if (action.type === "ACCEPT_SCHEDULE" && action.scheduleId) {
        await api.post(`/api/v1/irrigation/schedule/${action.scheduleId}/accept`)
      } else if (action.type === "SKIP_SCHEDULE" && action.scheduleId) {
        await api.post(`/api/v1/irrigation/schedule/${action.scheduleId}/skip`)
      } else if (action.type === "LOG_IRRIGATION") {
        await api.post(`/api/v1/irrigation/events`, {
          field_id: action.fieldId || 1,
          start_time: new Date().toISOString(),
          duration_minutes: action.durationMinutes || 30,
          water_volume_litres: action.volume || 1000,
          application_method: "drip",
          water_source: "borewell",
          notes: "Recorded via Verdant AI Agronomist Chatbot",
        })
      }

      setMessages((prev) =>
        prev.map((m) => (m.id === msg.id ? { ...m, executed: true } : m))
      )
      if (onScheduleUpdated) onScheduleUpdated()
    } catch (err: any) {
      alert(`Action could not be executed: ${err.message || "Request failed"}`)
    } finally {
      setExecutingActionId(null)
    }
  }

  const suggestions = [
    "Check current soil moisture for my plots",
    "How does the FAO-56 water balance equation work?",
    "Accept today's recommended irrigation schedule",
    "Explain Field Capacity vs Permanent Wilting Point",
  ]

  return (
    <>
      {/* Floating Action Button */}
      <Box
        component="div"
        sx={{
          position: "fixed",
          bottom: { xs: 72, sm: 28 },
          right: { xs: 20, sm: 28 },
          zIndex: 1200,
        }}
      >
        <Box
          component="button"
          type="button"
          onClick={toggle}
          aria-label="Open Verdant AI Chatbot"
          sx={{
            width: 58,
            height: 58,
            borderRadius: "50%",
            backgroundColor: "var(--mui-palette-primary-main)",
            color: "white",
            border: "2px solid rgba(255, 255, 255, 0.4)",
            boxShadow: "0 10px 25px -3px rgba(56, 107, 85, 0.5), 0 0 15px rgba(67, 134, 106, 0.4)",
            display: "flex",
            alignItems: "center",
            justifyContent: "center",
            cursor: "pointer",
            transition: "transform 200ms ease, box-shadow 200ms ease",
            "&:hover": {
              transform: "scale(1.08)",
              boxShadow: "0 14px 30px -3px rgba(56, 107, 85, 0.6)",
            },
          }}
        >
          {isOpen ? <X size={26} /> : <Bot size={28} />}
        </Box>
      </Box>

      {/* Slide-over / Popup Chat Window */}
      {isOpen && (
        <Box
          component="div"
          sx={{
            position: "fixed",
            bottom: { xs: 136, sm: 96 },
            right: { xs: 16, sm: 28 },
            width: { xs: "calc(100vw - 32px)", sm: 420 },
            height: { xs: 520, sm: 580 },
            maxHeight: "calc(100vh - 160px)",
            backgroundColor: "rgba(255, 255, 255, 0.94)",
            backdropFilter: "blur(24px)",
            borderRadius: "20px",
            border: "1px solid rgba(56, 107, 85, 0.2)",
            boxShadow: "0 25px 50px -12px rgba(0, 0, 0, 0.25), 0 0 0 1px rgba(56, 107, 85, 0.1)",
            zIndex: 1200,
            display: "flex",
            flexDirection: "column",
            overflow: "hidden",
            animation: "fadeIn 200ms ease",
          }}
        >
          {/* Header */}
          <Box
            component="div"
            sx={{
              p: 2,
              backgroundColor: "var(--mui-palette-primary-main)",
              color: "white",
              display: "flex",
              alignItems: "center",
              justifyContent: "space-between",
            }}
          >
            <Box component="div" sx={{ display: "flex", alignItems: "center", gap: 1.25 }}>
              <Box
                component="div"
                sx={{
                  width: 36,
                  height: 36,
                  borderRadius: "10px",
                  bgcolor: "rgba(255, 255, 255, 0.2)",
                  display: "flex",
                  alignItems: "center",
                  justifyContent: "center",
                }}
              >
                <Sparkles size={20} />
              </Box>
              <Box component="div">
                <Box component="strong" sx={{ fontSize: 15, fontWeight: 750, display: "block" }}>
                  Verdant AI Agronomist
                </Box>
                <Box component="span" sx={{ fontSize: 11, opacity: 0.85 }}>
                  Powered by Sarvam AI · Multilingual Student Tutor
                </Box>
              </Box>
            </Box>
            <Box
              component="button"
              type="button"
              onClick={toggle}
              sx={{
                background: "transparent",
                border: 0,
                color: "white",
                cursor: "pointer",
                p: 0.5,
                borderRadius: "6px",
                "&:hover": { bgcolor: "rgba(255, 255, 255, 0.2)" },
              }}
            >
              <X size={20} />
            </Box>
          </Box>

          {/* Messages list */}
          <Box
            component="div"
            sx={{
              flex: 1,
              overflowY: "auto",
              p: 2,
              display: "flex",
              flexDirection: "column",
              gap: 1.5,
            }}
          >
            {messages.map((m) => (
              <Box
                key={m.id}
                component="div"
                sx={{
                  alignSelf: m.sender === "user" ? "flex-end" : "flex-start",
                  maxWidth: "88%",
                  display: "flex",
                  flexDirection: "column",
                  gap: 0.5,
                }}
              >
                <Box
                  component="div"
                  sx={{
                    p: 1.5,
                    borderRadius: m.sender === "user" ? "16px 16px 4px 16px" : "16px 16px 16px 4px",
                    backgroundColor: m.sender === "user" ? "var(--mui-palette-primary-main)" : "rgba(240, 245, 242, 0.9)",
                    color: m.sender === "user" ? "white" : "var(--mui-palette-text-primary)",
                    fontSize: 13,
                    lineHeight: 1.5,
                    border: m.sender === "user" ? "none" : "1px solid rgba(56, 107, 85, 0.12)",
                    boxShadow: "0 2px 6px rgba(0,0,0,0.04)",
                    whiteSpace: "pre-wrap",
                  }}
                >
                  {m.text}
                </Box>

                {/* Executable Action Card */}
                {m.action && (
                  <Box
                    component="div"
                    sx={{
                      mt: 1,
                      p: 1.75,
                      borderRadius: "12px",
                      backgroundColor: "rgba(255, 255, 255, 0.95)",
                      border: "1.5px solid var(--mui-palette-primary-main)",
                      boxShadow: "0 6px 16px -4px rgba(56, 107, 85, 0.18)",
                    }}
                  >
                    <Box component="div" sx={{ display: "flex", alignItems: "center", gap: 1, color: "var(--mui-palette-primary-main)", mb: 0.5 }}>
                      <Droplets size={16} />
                      <Box component="strong" sx={{ fontSize: 13, fontWeight: 700 }}>
                        {m.action.title}
                      </Box>
                    </Box>
                    <Box component="p" sx={{ fontSize: 12, color: "var(--mui-palette-text-secondary)", mb: 1.5 }}>
                      {m.action.description}
                    </Box>

                    {m.executed ? (
                      <Box component="div" sx={{ display: "flex", alignItems: "center", gap: 0.75, color: "#43866A", fontSize: 12, fontWeight: 700 }}>
                        <CheckCircle2 size={16} />
                        <span>Action successfully executed in DB!</span>
                      </Box>
                    ) : (
                      <Button
                        size="sm"
                        onClick={() => handleExecuteAction(m)}
                        loading={executingActionId === m.id}
                        sx={{
                          width: "100%",
                          borderRadius: "8px",
                          fontWeight: 700,
                          fontSize: 12,
                          gap: 0.75,
                        }}
                      >
                        <Play size={13} fill="currentColor" />
                        <span>Confirm & Execute Task</span>
                      </Button>
                    )}
                  </Box>
                )}

                <Box
                  component="span"
                  sx={{
                    fontSize: 10,
                    color: "var(--mui-palette-text-secondary)",
                    alignSelf: m.sender === "user" ? "flex-end" : "flex-start",
                    px: 0.5,
                  }}
                >
                  {m.timestamp}
                </Box>
              </Box>
            ))}

            {loading && (
              <Box component="div" sx={{ alignSelf: "flex-start", display: "flex", alignItems: "center", gap: 1, p: 1.5, borderRadius: "12px", bgcolor: "rgba(240, 245, 242, 0.9)" }}>
                <Sparkles size={16} className="animate-spin" color="var(--mui-palette-primary-main)" />
                <Box component="span" sx={{ fontSize: 12, color: "var(--mui-palette-text-secondary)" }}>
                  Consulting Sarvam AI & agricultural database…
                </Box>
              </Box>
            )}
            <div ref={messagesEndRef} />
          </Box>

          {/* Quick Suggestion Chips */}
          <Box
            component="div"
            sx={{
              px: 1.5,
              py: 1,
              display: "flex",
              gap: 1,
              overflowX: "auto",
              borderTop: "1px solid rgba(56, 107, 85, 0.08)",
              bgcolor: "rgba(255, 255, 255, 0.6)",
              "&::-webkit-scrollbar": { display: "none" },
            }}
          >
            {suggestions.map((s, idx) => (
              <Box
                key={idx}
                component="button"
                type="button"
                onClick={() => handleSend(s)}
                sx={{
                  whiteSpace: "nowrap",
                  px: 1.25,
                  py: 0.5,
                  borderRadius: "16px",
                  fontSize: 11,
                  fontWeight: 600,
                  bgcolor: "rgba(56, 107, 85, 0.08)",
                  color: "var(--mui-palette-primary-main)",
                  border: "1px solid rgba(56, 107, 85, 0.15)",
                  cursor: "pointer",
                  transition: "all 150ms ease",
                  "&:hover": {
                    bgcolor: "rgba(56, 107, 85, 0.16)",
                  },
                }}
              >
                {s}
              </Box>
            ))}
          </Box>

          {/* Input Box */}
          <Box
            component="form"
            onSubmit={(e) => {
              e.preventDefault()
              handleSend()
            }}
            sx={{
              p: 1.5,
              borderTop: "1px solid rgba(56, 107, 85, 0.15)",
              display: "flex",
              gap: 1,
              bgcolor: "white",
            }}
          >
            <Input
              value={input}
              onChange={(e) => setInput(e.target.value)}
              placeholder="Ask a question or order an irrigation task…"
              sx={{ flex: 1, borderRadius: "10px", fontSize: 13 }}
              disabled={loading}
            />
            <Button
              type="submit"
              disabled={!input.trim() || loading}
              sx={{
                borderRadius: "10px",
                width: 42,
                height: 42,
                p: 0,
                minWidth: 42,
              }}
            >
              <Send size={16} />
            </Button>
          </Box>
        </Box>
      )}
    </>
  )
}
