package api

import (
	"github.com/gofiber/fiber/v2"
)

// Register mounts every route group, mirroring backend/app/api/v1/api.py.
func (a *App) Register(app *fiber.App) {
	app.Get("/health", a.Health)
	app.Get("/metrics", a.Metrics)

	v1 := app.Group("/api/v1")
	authGroup := v1.Group("/auth")
	authGroup.Get("/me", a.RequireAuth(), a.Me)
	authGroup.Patch("/me", a.RequireAuth(), a.UpdateMe)
	authGroup.Post("/profile", a.EnsureProfile)
	authGroup.Post("/login", a.AuthLogin)
	authGroup.Post("/register", a.AuthRegister)
	authGroup.Post("/logout", a.Logout)

	fields := v1.Group("/fields")
	fields.Post("/", a.RequireAuth(), a.CreateField)
	fields.Get("/", a.RequireAuth(), a.ListFields)
	fields.Get("/:field_id", a.RequireAuth(), a.GetField)
	fields.Put("/:field_id", a.RequireAuth(), a.UpdateField)
	fields.Delete("/:field_id", a.RequireAuth(), a.DeleteField)
	fields.Get("/:field_id/sensors", a.RequireAuth(), a.ListSensors)
	fields.Get("/:field_id/sensors/health", a.RequireAuth(), a.FieldSensorsHealth)
	fields.Post("/:field_id/sensors", a.RequireAuth(), a.AddSensor)

	// FastAPI redirects these to the trailing-slash form; serve them directly.
	v1.Post("/fields", a.RequireAuth(), a.CreateField)
	v1.Get("/fields", a.RequireAuth(), a.ListFields)

	sensors := v1.Group("/sensors")
	sensors.Post("/", a.RequireAuth(), a.CreateReading)
	sensors.Post("/readings", a.RequireAuth(), a.CreateReading)
	sensors.Get("/", a.RequireAuth(), a.ListReadings)
	sensors.Post("/ingest", a.RequireAuth(), a.IngestTelemetry)
	sensors.Post("/mqtt", a.RequireAuth(), a.IngestMQTTTelemetry)
	sensors.Post("/import-csv", a.RequireAuth(), a.ImportCSVReadings)
	sensors.Get("/raw", a.RequireAuth(), a.ListRawAuditReadings)
	sensors.Patch("/:sensor_id/calibration", a.RequireAuth(), a.CalibrateSensor)
	sensors.Get("/latest/:field_id", a.RequireAuth(), a.LatestReading)

	weather := v1.Group("/weather")
	weather.Get("/providers", a.RequireAuth(), a.WeatherProvidersInfo)
	weather.Get("/current/:field_id", a.RequireAuth(), a.CurrentWeather)
	weather.Get("/forecast/:field_id", a.RequireAuth(), a.ForecastWeather)
	weather.Get("/snapshots/:field_id", a.RequireAuth(), a.ForecastSnapshots)

	guidance := v1.Group("/guidance")
	guidance.Get("/", a.RequireAuth(), a.GuidanceList)
	guidance.Get("/:field_id", a.RequireAuth(), a.GuidanceField)

	analytics := v1.Group("/analytics")
	analytics.Get("/dashboard", a.RequireAuth(), a.DashboardAnalytics)
	analytics.Get("/water-usage", a.RequireAuth(), a.WaterUsage)
	analytics.Get("/water-usage/trends", a.RequireAuth(), a.WaterUsageTrends)

	// Aliases for direct water-usage routes
	v1.Get("/water-usage", a.RequireAuth(), a.WaterUsage)
	v1.Get("/water-usage/trends", a.RequireAuth(), a.WaterUsageTrends)

	dashboard := v1.Group("/dashboard")
	dashboard.Get("/summary", a.RequireAuth(), a.DashboardSummary)
	dashboard.Get("/fields", a.RequireAuth(), a.DashboardFields)
	dashboard.Get("/alerts", a.RequireAuth(), a.DashboardAlerts)

	ml := v1.Group("/ml")
	ml.Get("/models/status", a.RequireAuth(), a.MLStatus)
	ml.Get("/benchmark", a.RequireAuth(), a.Milestone2Benchmark)
	ml.Post("/models/train", a.RequireAuth(), a.MLTrain)
	ml.Post("/predict", a.RequireAuth(), a.MLDirectPredict)

	copilot := v1.Group("/copilot")
	copilot.Post("/chat", a.RequireAuth(), a.CopilotChat)
	copilot.Get("/diagnostics", a.RequireAuth(), a.AIDiagnostics)
	v1.Post("/ai/chat", a.RequireAuth(), a.CopilotChat)
	v1.Post("/sarvam-chat", a.RequireAuth(), a.CopilotChat)

	knowledge := v1.Group("/knowledge")
	knowledge.Post("/search", a.RequireAuth(), a.KnowledgeSearch)
	knowledge.Get("/sources", a.RequireAuth(), a.KnowledgeSources)

	conversations := v1.Group("/conversations")
	conversations.Get("/", a.RequireAuth(), a.ListConversations)
	conversations.Post("/", a.RequireAuth(), a.CreateConversation)
	conversations.Get("/:id", a.RequireAuth(), a.GetConversation)
	conversations.Patch("/:id", a.RequireAuth(), a.UpdateConversation)
	conversations.Delete("/:id", a.RequireAuth(), a.DeleteConversation)
	conversations.Get("/:id/export", a.RequireAuth(), a.ExportConversation)
	conversations.Post("/:id/regenerate", a.RequireAuth(), a.RegenerateConversationMessage)
	conversations.Post("/:id/stream", a.RequireAuth(), a.StreamConversationMessage)
	v1.Get("/conversations", a.RequireAuth(), a.ListConversations)
	v1.Post("/conversations", a.RequireAuth(), a.CreateConversation)

	memory := v1.Group("/memory")
	memory.Get("/", a.RequireAuth(), a.ListMemory)
	memory.Post("/", a.RequireAuth(), a.UpsertMemory)
	memory.Patch("/:id", a.RequireAuth(), a.CorrectMemory)
	memory.Delete("/:id", a.RequireAuth(), a.DeleteMemory)
	v1.Get("/memory", a.RequireAuth(), a.ListMemory)
	v1.Post("/memory", a.RequireAuth(), a.UpsertMemory)

	decision := v1.Group("/decision")
	decision.Get("/farm", a.RequireAuth(), a.FarmDecisionOverview)
	decision.Get("/field/:field_id", a.RequireAuth(), a.FieldDecisionDetail)
	decision.Get("/field/:field_id/history", a.RequireAuth(), a.FieldDecisionHistory)

	brief := v1.Group("/brief")
	brief.Get("/today", a.RequireAuth(), a.GetTodayBrief)
	brief.Get("/timeline", a.RequireAuth(), a.GetBriefTimeline)
	brief.Get("/preferences", a.RequireAuth(), a.GetBriefPreferences)
	brief.Put("/preferences", a.RequireAuth(), a.PutBriefPreferences)

	voiceGroup := v1.Group("/voice")
	voiceGroup.Post("/session", a.RequireAuth(), a.CreateVoiceSession)
	voiceGroup.Delete("/session/:session_id", a.RequireAuth(), a.CloseVoiceSession)
	voiceGroup.Get("/metrics", a.RequireAuth(), a.VoiceMetrics)
	voiceGroup.Use("/ws", a.VoiceWSUpgrade)
	voiceGroup.Get("/ws", a.VoiceWSHandler())

	irrigation := v1.Group("/irrigation")
	irrigation.Get("/predictions/:field_id", a.RequireAuth(), a.GetFieldPrediction)
	irrigation.Get("/predictions/:field_id/history", a.RequireAuth(), a.PredictionHistory)
	irrigation.Post("/ml/schedule/:field_id", a.RequireAuth(), a.Milestone2Schedule)
	// Static routes before parameterised ones.
	irrigation.Get("/schedule/today", a.RequireAuth(), a.TodaySchedule)
	irrigation.Get("/schedule", a.RequireAuth(), a.ListSchedules)
	irrigation.Post("/schedule/:schedule_id/accept", a.RequireAuth(), a.AcceptSchedule)
	irrigation.Post("/schedule/:schedule_id/skip", a.RequireAuth(), a.SkipSchedule)
	irrigation.Patch("/schedule/:schedule_id", a.RequireAuth(), a.UpdateSchedule)
	irrigation.Post("/schedule/:schedule_id/complete", a.RequireAuth(), a.CompleteSchedule)
	irrigation.Post("/events", a.RequireAuth(), a.CreateEvent)
	irrigation.Get("/events", a.RequireAuth(), a.ListEvents)
	irrigation.Put("/fields/:field_id/settings", a.RequireAuth(), a.PutSettings)
	irrigation.Get("/fields/:field_id/settings", a.RequireAuth(), a.GetSettings)
	irrigation.Put("/preferences", a.RequireAuth(), a.PutPreferences)
	irrigation.Get("/preferences", a.RequireAuth(), a.GetPreferences)

	tasks := v1.Group("/tasks")
	tasks.Get("/", a.RequireAuth(), a.ListFarmTasks)
	tasks.Post("/", a.RequireAuth(), a.CreateFarmTask)
	tasks.Patch("/:id", a.RequireAuth(), a.UpdateFarmTask)
	tasks.Delete("/:id", a.RequireAuth(), a.DeleteFarmTask)

	agent := v1.Group("/agent")
	agent.Get("/confirmations", a.RequireAuth(), a.ListAgentConfirmations)
	agent.Post("/confirm", a.RequireAuth(), a.ConfirmAgentAction)
	agent.Post("/reject", a.RequireAuth(), a.RejectAgentAction)
	agent.Get("/audit", a.RequireAuth(), a.ListAIAuditLogs)

	// Phase 4 Soil Lab, Crop Cycles, Fertilizer Stoichiometry & Crop Recommender
	v1.Get("/fields/:field_id/soil-analyses", a.RequireAuth(), a.ListSoilAnalyses)
	v1.Post("/fields/:field_id/soil-analyses", a.RequireAuth(), a.CreateSoilAnalysis)
	v1.Get("/fields/:field_id/crop-cycles", a.RequireAuth(), a.ListCropCycles)
	v1.Post("/fields/:field_id/crop-cycles", a.RequireAuth(), a.CreateCropCycle)
	v1.Patch("/crop-cycles/:id", a.RequireAuth(), a.UpdateCropCycle)

	agronomy := v1.Group("/agronomy")
	agronomy.Post("/fertilizer-plan", a.RequireAuth(), a.CalculateFertilizerPlan)
	agronomy.Post("/crop-recommend", a.RequireAuth(), a.RecommendCrops)

	vision := v1.Group("/vision")
	vision.Post("/upload-url", a.RequireAuth(), a.CreateVisionUploadURL)
	vision.Post("/diagnose", a.RequireAuth(), a.DiagnoseCropPhoto)
	vision.Get("/diagnoses", a.RequireAuth(), a.ListDiagnoses)

	ops := v1.Group("/ops")
	ops.Get("/summary", a.RequireAuth(), a.GetOpsSummary)
	ops.Get("/consent", a.RequireAuth(), a.GetOpsConsent)
	ops.Put("/consent", a.RequireAuth(), a.PutOpsConsent)
	ops.Post("/feedback", a.RequireAuth(), a.SubmitOpsFeedback)
	ops.Get("/feedback", a.RequireAuth(), a.ListOpsFeedback)
	ops.Get("/drift", a.RequireAuth(), a.GetOpsDrift)
	ops.Get("/knowledge-freshness", a.RequireAuth(), a.GetKnowledgeFreshness)
	ops.Post("/audit-run", a.RequireAuth(), a.RunOpsAudit)
}
