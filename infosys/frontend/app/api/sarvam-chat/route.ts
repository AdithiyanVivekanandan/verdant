import { NextRequest, NextResponse } from "next/server"

interface ChatPayload {
  message: string
  language?: string
  farmerContext?: {
    fields?: Array<{
      id: number
      field_name: string
      crop_type?: string
      soil_type?: string
      latest_moisture?: number | null
      status?: string
    }>
    weather?: {
      temperature?: number | null
      humidity?: number | null
      conditions?: string | null
      rainfall?: number | null
    }
    todaySchedule?: {
      entries?: Array<{
        id: number
        field_id: number
        field_name?: string
        estimated_volume_litres?: number | null
        recommended_start_time?: string | null
        status?: string
        priority?: string
      }>
    }
  }
}

export async function POST(req: NextRequest) {
  try {
    const body: ChatPayload = await req.json()
    const { message, language = "en", farmerContext } = body

    if (!message || typeof message !== "string") {
      return NextResponse.json({ error: "Message is required" }, { status: 400 })
    }

    const sarvamApiKey = process.env.SARVAM_API_KEY
    const lower = message.toLowerCase().trim()

    // 1. Detect Actionable Orders / Commands
    // e.g., "accept schedule", "irrigate field 1", "log 1000 litres", "skip schedule"
    let action = null
    const matchedField = farmerContext?.fields?.find(
      (f) => lower.includes(f.field_name.toLowerCase()) || lower.includes(`field ${f.id}`)
    ) || farmerContext?.fields?.[0]

    const matchedSchedule = farmerContext?.todaySchedule?.entries?.find(
      (e) => (matchedField && e.field_id === matchedField.id) || e.status === "pending"
    )

    if (lower.includes("accept") && (lower.includes("schedule") || lower.includes("irrigation") || matchedSchedule)) {
      if (matchedSchedule) {
        action = {
          type: "ACCEPT_SCHEDULE",
          title: `Accept Today's Schedule for ${matchedSchedule.field_name || "Field"}`,
          scheduleId: matchedSchedule.id,
          volume: matchedSchedule.estimated_volume_litres,
          time: matchedSchedule.recommended_start_time,
          description: `Confirm scheduled application of ${Math.round(matchedSchedule.estimated_volume_litres || 0)} L at ${matchedSchedule.recommended_start_time || "scheduled window"}.`,
        }
      }
    } else if (lower.includes("skip") && (lower.includes("schedule") || matchedSchedule)) {
      if (matchedSchedule) {
        action = {
          type: "SKIP_SCHEDULE",
          title: `Skip Today's Schedule for ${matchedSchedule.field_name || "Field"}`,
          scheduleId: matchedSchedule.id,
          description: `Mark the irrigation recommendation as skipped for today.`,
        }
      }
    } else if (lower.includes("irrigate") || lower.includes("apply water") || lower.includes("log irrigation") || lower.includes("water now")) {
      const volMatch = message.match(/(\d+[\d,]*)\s*(litres?|l|liters?)/i)
      const durMatch = message.match(/(\d+)\s*(mins?|minutes?|hours?|hrs?)/i)
      const litres = volMatch ? parseFloat(volMatch[1].replace(/,/g, "")) : 1200
      const duration = durMatch ? parseInt(durMatch[1], 10) : 35

      action = {
        type: "LOG_IRRIGATION",
        title: `Record Irrigation for ${matchedField ? matchedField.field_name : "Field"}`,
        fieldId: matchedField ? matchedField.id : 1,
        volume: litres,
        durationMinutes: duration,
        description: `Apply and record ${litres} L for ${matchedField ? matchedField.field_name : "Field"} (${duration} minutes).`,
      }
    }

    // 2. Query Sarvam AI API if Key is present
    if (sarvamApiKey) {
      try {
        const systemPrompt = `You are the Verdant AI Agronomist & Student Tutor, powered by Sarvam AI.
You assist both smallholder farmers and agricultural students in India.
Current Farmer State:
Fields: ${JSON.stringify(farmerContext?.fields || [])}
Weather: ${JSON.stringify(farmerContext?.weather || {})}
Today's Irrigation Recommendations: ${JSON.stringify(farmerContext?.todaySchedule || {})}

Rules:
- Be clear, practical, and grounded in agronomy (FAO-56 water balance, soil moisture, Wilting Point, Field Capacity).
- Respond in the requested language: ${language}.
- If the user orders or asks to execute a task, state clearly that an action card has been prepared for their confirmation.`

        const sarvamRes = await fetch("https://api.sarvam.ai/v1/chat/completions", {
          method: "POST",
          headers: {
            "Content-Type": "application/json",
            "api-subscription-key": sarvamApiKey,
          },
          body: JSON.stringify({
            model: "sarvam-2b",
            messages: [
              { role: "system", content: systemPrompt },
              { role: "user", content: message },
            ],
            temperature: 0.3,
            max_tokens: 500,
          }),
        })

        if (sarvamRes.ok) {
          const sarvamData = await sarvamRes.json()
          const text = sarvamData?.choices?.[0]?.message?.content
          if (text) {
            return NextResponse.json({ reply: text, action, poweredBy: "Sarvam AI" })
          }
        }
      } catch (sarvamErr) {
        console.warn("Sarvam AI API fallback triggered:", sarvamErr)
      }
    }

    // 3. High-Quality Agronomic & Student Assistant Engine (Local / Offline Parity)
    let reply = ""
    const f0 = farmerContext?.fields?.[0]
    const w = farmerContext?.weather
    const s0 = farmerContext?.todaySchedule?.entries?.[0]

    if (lower.includes("fao-56") || lower.includes("equation") || lower.includes("how does") || lower.includes("water balance")) {
      reply = `**Agronomic Physics: The FAO-56 Soil Water Balance**\n\n` +
        `Verdant calculates irrigation requirement using the FAO-56 root zone depletion formula:\n` +
        `$$\\text{Requirement (mm)} = (\\text{Target Moisture} - \\theta_{\\text{current}}) \\cdot Z_r + ET_c - P_{\\text{eff}}$$\n\n` +
        `• **$ET_c$ (Crop Evapotranspiration):** $ET_0 \\times K_c$, where $ET_0$ is computed via Hargreaves-Samani / Penman-Monteith and $K_c$ is the crop coefficient.\n` +
        `• **$P_{\\text{eff}}$ (Effective Rainfall):** Computed via the USDA-SCS method to account only for water infiltrating the root zone.\n` +
        `• **Volume in Litres:** $\\text{Depth (mm)} \\times \\text{Area (ha)} \\times 10,000 \\div \\text{Efficiency}$.`
    } else if (lower.includes("wilting point") || lower.includes("field capacity") || lower.includes("pwp") || lower.includes("madp")) {
      reply = `**Soil Moisture Agronomic Zones:**\n\n` +
        `1. **Field Capacity (FC):** Maximum water held by soil after gravitational drainage (~60–70% for clay loam). Optimal aeration & uptake.\n` +
        `2. **Management Allowed Depletion (MADP):** The critical trigger point (~40–45%). Below this threshold, crops experience water stress and yield reduction starts.\n` +
        `3. **Permanent Wilting Point (PWP):** The lower limit (~20%). Soil matrix suction exceeds plant root osmotic pressure; plants permanently wilt and cannot recover.`
    } else if (lower.includes("moisture") || lower.includes("status") || lower.includes("how are my fields")) {
      if (f0) {
        const m = f0.latest_moisture != null ? `${f0.latest_moisture.toFixed(1)}%` : "no reading"
        reply = `**Current Field Status:**\n\n` +
          `• **${f0.field_name}** (${f0.crop_type || "Crop"}): Soil moisture is currently **${m}** (Status: **${f0.status?.toUpperCase() || "OK"}**).\n` +
          (w?.temperature ? `• **Weather Outlook:** ${Math.round(w.temperature)}°C with ${w.conditions || "clear sky"} and ${Math.round(w.humidity || 0)}% humidity.\n` : "") +
          (s0?.estimated_volume_litres ? `• **Today's Plan:** ${Math.round(s0.estimated_volume_litres)} L scheduled at ${s0.recommended_start_time || "06:00"}.` : "• No irrigation required today.")
      } else {
        reply = "You currently have no registered fields. Go to the Fields tab to register your first plot."
      }
    } else if (action) {
      reply = `I have recognized your request. I prepared the action card below for your confirmation. Please review the volume and target field, then tap **Confirm & Execute**.`
    } else {
      reply = `Hello! I am your **Verdant Agronomist & Student AI Assistant**.\n\n` +
        `I can help you:\n` +
        `• Check current soil moisture and weather outlook for your plots.\n` +
        `• Explain agronomic principles (FAO-56 water balance, Wilting Point, $K_c$ crop factors).\n` +
        `• Execute irrigation commands (e.g. *"Schedule 1,500 L for Field 1 tomorrow"* or *"Accept today's schedule"*).\n\n` +
        `What would you like to explore?`
    }

    return NextResponse.json({
      reply,
      action,
      poweredBy: sarvamApiKey ? "Sarvam AI" : "Verdant Agronomic Engine",
    })
  } catch (err: any) {
    console.error("Chat API error:", err)
    return NextResponse.json({ error: err.message || "Internal server error" }, { status: 500 })
  }
}
