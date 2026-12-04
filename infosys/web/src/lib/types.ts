export type Language = "en" | "hi" | "kn" | "ta";

export interface Profile {
  id: string;
  supabase_user_id: string;
  full_name: string;
  email: string;
  preferred_language: Language | string;
  theme_preference: "light" | "dark" | "system" | string;
  created_at: string;
  updated_at: string;
}

export interface Field {
  id: number;
  user_id: string;
  field_name: string;
  farmer_name: string;
  location: string;
  village: string | null;
  district: string | null;
  state: string | null;
  latitude: number | null;
  longitude: number | null;
  area_acres: number;
  crop_type: string;
  soil_type: string;
  growth_stage: string;
  sowing_date: string | null;
  created_at: string;
  updated_at: string;
}

export type FieldStatus =
  | "healthy"
  | "needs_review"
  | "critical"
  | "stale"
  | "no_data"
  | "sensor_unavailable";

export type Freshness = "fresh" | "delayed" | "stale" | "missing";

export interface FieldSummary {
  id: number;
  field_name: string;
  crop_type: string;
  soil_type?: string;
  growth_stage?: string;
  location?: string;
  area_acres: number;
  latest_moisture: number | null;
  moisture_condition: string;
  last_updated: string | null;
  has_sensor: boolean;
  sensor_identifier: string | null;
  sensor_id: number | null;
  source: string | null;
  validation_status: string | null;
  ingested_at: string | null;
  freshness: Freshness;
  age_hours: number | null;
  status: FieldStatus;
  status_reason: string;
  requires_attention: boolean;
  threshold_low: number | null;
  threshold_high: number | null;
  crop_band: boolean;
  soil_adjusted: boolean;
}

export interface Sensor {
  id: number;
  field_id: number;
  sensor_identifier: string;
  sensor_type: string;
  installation_date: string | null;
}

export interface Reading {
  id: number;
  field_id: number;
  sensor_id: number | null;
  sensor_identifier: string | null;
  field_name: string | null;
  growth_stage: string;
  moisture_percentage: number;
  soil_temperature: number | null;
  source: string;
  recorded_at: string;
  ingested_at: string;
  validation_status: string;
}

export interface Alert {
  field_id: number;
  field_name: string;
  type: string;
  message: string;
  severity: "info" | "warning" | "critical" | string;
  moisture: number | null;
  reason?: string | null;
  action?: string | null;
  freshness?: string | null;
  last_updated?: string | null;
  threshold_low?: number | null;
  threshold_high?: number | null;
}

export interface WeatherCurrent {
  field_id: number;
  available: boolean;
  source: "openweathermap" | "unavailable" | string;
  observation_type?: "live" | "cached" | "historical_db" | "unavailable" | string;
  reason: string;
  message?: string;
  temperature?: number | null;
  feels_like?: number | null;
  conditions?: string | null;
  humidity?: number | null;
  pressure_hpa?: number | null;
  rainfall_probability?: number | null;
  rainfall?: number | null;
  wind_speed?: number | null;
  recorded_at?: string | null;
  age_minutes?: number | null;
  cached?: boolean;
  latitude?: number | null;
  longitude?: number | null;
}

export interface WeatherForecastDay {
  date: string;
  temperature: number;
  min_temperature: number | null;
  max_temperature: number | null;
  conditions: string;
  humidity: number;
  rainfall_probability: number;
  expected_rainfall_mm?: number;
  wind_speed: number;
  et0_mm?: number;
}

export interface WeatherForecastSlot {
  timestamp: string;
  temperature: number;
  humidity: number;
  conditions: string;
  rainfall_probability: number;
  rainfall_mm_3h: number;
  wind_speed: number;
}

export interface WeatherForecast {
  field_id: number;
  available: boolean;
  source: string;
  observation_type?: string;
  reason: string;
  message?: string;
  retrieved_at?: string | null;
  cached?: boolean;
  forecast: WeatherForecastDay[];
  hourly?: WeatherForecastSlot[];
  next_24h_rain_mm?: number;
  next_24h_max_rain_prob?: number;
  next_72h_rain_mm?: number;
}

export interface IrrigationEvent {
  id: number;
  field_id: number;
  field_name: string | null;
  start_time: string;
  end_time: string | null;
  duration_minutes: number | null;
  water_volume_litres: number | null;
  volume_measured: boolean;
  application_method: string | null;
  water_source: string | null;
  recorded_by: string;
  notes: string | null;
  created_at: string;
}

export interface IrrigationEventList {
  items: IrrigationEvent[];
  total: number;
  limit: number;
  offset: number;
}

export type SchedulePriority = "low" | "medium" | "high" | "critical" | "uncertain";

export interface IrrigationSchedule {
  id: number;
  field_id: number;
  field_name: string | null;
  scheduled_date: string;
  recommended_start_time: string | null;
  recommended_window_end: string | null;
  estimated_volume_litres: number | null;
  estimated_duration_minutes: number | null;
  estimated_depth_mm: number | null;
  priority: SchedulePriority;
  reason: string | null;
  reason_code: string | null;
  model_version: string | null;
  confidence: number | null;
  uncertainty_litres: number | null;
  status: "pending" | "accepted" | "completed" | "skipped" | "cancelled" | string;
  actual_volume_litres: number | null;
  actual_duration_minutes: number | null;
  completed_at: string | null;
  created_at: string | null;
  prediction_id: number | null;
  is_decision_support: boolean;
}

export interface TodaySchedule {
  date: string;
  timezone: string;
  entries: IrrigationSchedule[];
  total_estimated_litres: number;
  decision_support_notice: string;
  generated_at: string;
}

export interface WaterRequirement {
  current_moisture: number | null;
  field_capacity: number | null;
  wilting_point: number | null;
  root_depth_mm: number | null;
  root_depth_m: number | null;
  kc: number | null;
  et0_mm: number | null;
  et0_source: string | null;
  crop_water_use_mm: number | null;
  depletion_mm: number | null;
  effective_rainfall_mm: number | null;
  net_requirement_mm: number | null;
  gross_requirement_mm: number | null;
  application_efficiency: number | null;
  area_ha: number | null;
  net_volume_litres: number | null;
  gross_volume_litres: number | null;
  assumptions: string[];
  missing_inputs: string[];
  confidence: string;
  calculation_version: string;
}

export interface WaterUsageByField {
  field_id: number;
  field_name: string;
  crop_type: string | null;
  area_acres: number | null;
  total_litres: number;
  events: number;
  litres_per_acre: number | null;
  average_per_event_litres: number | null;
}

export interface WaterUsageByCrop {
  crop_type: string;
  total_litres: number;
  events: number;
  fields: number[];
  average_per_event_litres: number | null;
}

export interface WaterSeriesPoint {
  bucket: string;
  litres: number;
  events: number;
}

export interface WaterDayPoint {
  date: string;
  total_litres: number;
  events: number;
}

export interface PlannedVsActualPoint {
  date: string;
  planned_litres: number;
  actual_litres: number;
}

export interface EstimatedVsActualPoint {
  schedule_id: number;
  field_id: number;
  field_name: string | null;
  scheduled_date: string | null;
  estimated_litres: number | null;
  actual_litres: number | null;
  difference_litres: number | null;
  difference_percent: number | null;
}

export interface WaterUsage {
  period?: string;
  period_label?: string;
  total_litres: number;
  measured_event_count: number;
  unmeasured_event_count: number;
  all_time_total_litres?: number;
  all_time_measured_events?: number;
  recent_7d_litres?: number;
  events_without_measurement: Array<Record<string, unknown>>;
  events?: Array<{
    id?: number;
    field_id: number;
    field_name?: string;
    start_time: string;
    duration_minutes?: number | null;
    water_volume_litres?: number | null;
    volume_measured?: boolean;
    application_method?: string | null;
    water_source?: string | null;
  }>;
  period_start: string | null;
  period_end: string | null;
  by_field: WaterUsageByField[];
  by_crop: WaterUsageByCrop[];
  by_day: WaterDayPoint[];
  daily_series: WaterSeriesPoint[];
  weekly_series: WaterSeriesPoint[];
  monthly_series: WaterSeriesPoint[];
  average_per_event_litres: number | null;
  average_per_event_days: number | null;
  irrigation_frequency_per_week: number | null;
  litres_per_acre: number | null;
  planned_vs_actual: PlannedVsActualPoint[];
  estimated_vs_actual: EstimatedVsActualPoint[];
  data_notes: string[];
}

export interface WaterUsageTrends {
  days?: number;
  total_litres?: number;
  measured_event_count?: number;
  unmeasured_event_count?: number;
  daily: WaterSeriesPoint[];
  weekly: WaterSeriesPoint[];
  monthly: WaterSeriesPoint[];
  by_day: WaterDayPoint[];
  by_crop: WaterUsageByCrop[];
  by_field?: WaterUsageByField[];
  planned_vs_actual: PlannedVsActualPoint[];
  estimated_vs_actual: EstimatedVsActualPoint[];
  period_comparison: {
    days: number;
    current_start: string;
    current_end: string;
    previous_start: string;
    previous_end: string;
    current_litres: number;
    previous_litres: number;
    change_litres: number | null;
    change_percent: number | null;
  };
  period_totals: {
    today: { litres: number; events: number };
    this_week: { litres: number; events: number };
    this_month: { litres: number; events: number };
    timezone: string;
    week_start: string;
    month_start: string;
  };
  average_per_event_litres: number | null;
  average_per_event_days: number | null;
  irrigation_frequency_per_week: number | null;
  timezone: string;
  data_notes: string[];
}

export interface ModelStatus {
  model_name: string | null;
  model_version: string | null;
  status: "baseline_only" | "provisional" | "validated" | string;
  trained_at: string | null;
  training_samples: number | null;
  validation_samples: number | null;
  training_period_start: string | null;
  training_period_end: string | null;
  validation_period_start: string | null;
  validation_period_end: string | null;
  features: string[];
  metrics: Record<string, any>;
  baseline_metrics: Record<string, any>;
  comparison: Record<string, any>;
  data_limitations: string[];
  minimum_production_requirements: {
    min_training_samples: number;
    min_fields: number;
    min_span_days: number;
    actual_training_samples: number;
    actual_fields: number;
    actual_span_days: number;
    meets_requirements: boolean;
  };
  active_predictor: string;
  provisional: boolean;
  note: string;
  available_versions: Array<Record<string, any>>;
}


export type FarmerStatusCode =
  | 'irrigation_recommended'
  | 'check_before_watering'
  | 'no_watering_needed'
  | 'possible_excess_moisture'
  | 'measurement_needed'
  | 'sensor_needs_attention';

export type DecisionCategory =
  | 'irrigation_needed'
  | 'monitor_closely'
  | 'can_postpone'
  | 'excess_moisture_risk'
  | 'insufficient_data';

export interface FieldDecisionReadingPoint {
  recorded_at: string;
  moisture_percentage: number;
  soil_temperature?: number | null;
  source?: string;
}

export interface FieldDecision {
  field_id: number;
  field_name: string;
  crop_type: string;
  soil_type: string;
  growth_stage?: string | null;
  area_acres: number;
  location?: string | null;
  has_coordinates: boolean;
  status_code?: FarmerStatusCode | string;
  status_label?: string;
  plain_summary?: string;
  expanded_explanation?: string;
  action_prompt?: string;
  action_kind?: string;
  over_irrigation_assessment?: string;
  decision_category: DecisionCategory;
  decision_label: string;
  priority_rank: number;
  urgency_score: number;
  current_moisture?: number | null;
  predicted_moisture_24h?: number | null;
  raw_model_prediction?: number | null;
  model_out_of_distribution?: boolean;
  prediction_baseline_at?: string | null;
  moisture_trend_pp_per_day?: number | null;
  soil_temperature_c?: number | null;
  threshold_low?: number | null;
  threshold_high?: number | null;
  threshold_crop_band?: boolean;
  threshold_soil_adjusted?: boolean;
  threshold_note?: string;
  field_capacity?: number | null;
  wilting_point?: number | null;
  data_freshness: 'fresh' | 'aging' | 'stale' | 'missing' | string;
  data_quality_status?: 'current' | 'aging' | 'stale' | 'missing' | string;
  data_quality_label?: string;
  reliable_for_decision?: boolean;
  reading_age_hours?: number | null;
  last_reading_at?: string | null;
  reading_source?: string | null;
  sensor_identifiers?: string[];
  sensor_healthy: boolean;
  sensor_health_note?: string | null;
  weather_available: boolean;
  weather_cached: boolean;
  weather_recorded_at?: string | null;
  weather_source_label?: string;
  temperature_c?: number | null;
  humidity_pct?: number | null;
  wind_speed_ms?: number | null;
  conditions?: string | null;
  observed_rain_mm: number;
  forecast_24h_rain_mm: number;
  forecast_24h_rain_prob: number;
  forecast_72h_rain_mm: number;
  et0_mm_per_day?: number | null;
  etc_mm_per_day?: number | null;
  kc?: number | null;
  fao56_net_mm?: number | null;
  fao56_gross_litres?: number | null;
  effective_rainfall_mm?: number | null;
  depletion_mm?: number | null;
  recommended_duration_min?: number | null;
  last_irrigation_at?: string | null;
  hours_since_irrigation?: number | null;
  water_used_7d_litres: number;
  irrigation_events_7d: number;
  unmeasured_events_7d: number;
  confidence: string;
  confidence_score: number;
  confidence_text?: string;
  model_used: string;
  model_status: string;
  reasons: string[];
  weather_influence?: string | null;
  missing_or_stale_warnings: string[];
  next_steps: string[];
  recent_readings?: FieldDecisionReadingPoint[];
  forecast_days?: WeatherForecastDay[];
  forecast_slots?: WeatherForecastSlot[];
  eligible_for_recommendation?: boolean;
  eligibility_reason?: string;
  awc?: AWCBreakdown;
  reasoning_breakdown?: ScientificReasoningBreakdown;
  provenance?: DecisionProvenance;
}

export interface AWCBreakdown {
  available_water_pct?: number | null;
  current_moisture_pct?: number | null;
  wilting_point_pct: number;
  field_capacity_pct: number;
  deficit_to_fc_pct?: number | null;
  root_depth_m: number;
  status_label: string;
  measurement_source: 'sensor_measurement' | 'manual_soil_check' | 'missing' | string;
  measurement_source_label: string;
}

export interface ReasoningStep {
  key: string;
  title: string;
  question_answered: string;
  summary: string;
  detail: string;
}

export interface RecommendedActionSummary {
  depth_mm: number;
  volume_litres: number;
  best_window: string;
  duration_minutes?: number | null;
  next_check_hours: number;
  wait_consequence: string;
}

export interface ScientificReasoningBreakdown {
  soil_water_balance: ReasoningStep;
  crop_physiological_demand: ReasoningStep;
  weather_forecast_influence: ReasoningStep;
  historical_inputs: ReasoningStep;
  recommended_action: RecommendedActionSummary;
}

export interface DecisionProvenance {
  engine: 'fao56_rule_based' | 'validated_ml' | 'hybrid_ml_fao56' | 'fallback_insufficient_data' | string;
  label: string;
  note: string;
}

export interface DecisionHistoryItem {
  id: number;
  field_id: number;
  status_code: string;
  decision_label: string;
  awc_pct?: number | null;
  current_moisture_pct?: number | null;
  recommended_mm: number;
  recommended_litres: number;
  provenance_engine: string;
  trigger_reason: string;
  summary: string;
  created_at: string;
}

export interface FarmDecisionOverview {
  request_id?: string;
  evaluated_at: string;
  horizon_days: number;
  total_fields: number;
  irrigation_needed_count: number;
  monitor_closely_count: number;
  can_postpone_count: number;
  excess_moisture_count: number;
  insufficient_data_count: number;
  irrigation_recommended_count?: number;
  check_before_watering_count?: number;
  no_watering_needed_count?: number;
  possible_excess_count?: number;
  measurement_needed_count?: number;
  sensor_needs_attention_count?: number;
  water_used_this_week_litres: number;
  water_used_prev_week_litres: number;
  decisions: FieldDecision[];
}

export interface ChartSeriesSpec {
  name: string;
  type: 'line' | 'bar';
  unit: string;
  values: (number | null)[];
  dashed?: boolean;
}

export interface ChartSpec {
  id: string;
  title: string;
  subtitle?: string;
  kind: string;
  x_axis_labels: string[];
  y_axis_unit: string;
  series: ChartSeriesSpec[];
  threshold_low?: number | null;
  threshold_high?: number | null;
  data_freshness?: string;
}

export interface ToolTrace {
  name: string;
  duration_ms: number;
  status: 'ok' | 'partial' | 'error' | string;
  cached?: boolean;
  note?: string;
}

export interface DiagnosticsMeta {
  request_id?: string;
  provider_used?: string;
  model_name?: string;
  fallback_activated?: boolean;
  fallback_reason?: string;
  data_freshness?: string;
  weather_cached?: boolean;
  weather_available?: boolean;
  latency_ms?: number;
}

export interface CopilotActionCard {
  type: 'create_farm_task' | 'create_reminder' | 'create_watering_plan' | 'save_field_observation' | 'update_crop_stage' | 'generate_farm_report' | 'ACCEPT_SCHEDULE' | 'CANCEL_SCHEDULE' | 'LOG_IRRIGATION' | 'RECORD_READING' | 'ADD_FIELD' | 'ML_PREDICTION' | string;
  confirmation_id?: string;
  tool_name?: string;
  title: string;
  field?: string;
  field_id?: number;
  schedule_id?: number;
  status: string;
  target_resource?: string;
  idempotency_key?: string;
  expires_at?: string;
  args?: Record<string, any>;
  window?: string;
  flowRate?: string;
  cycle?: string;
  volume?: number;
  moisture?: number;
  temp?: number;
  crop?: string;
  area?: number;
  note?: string;
}

export interface FarmTask {
  id: string;
  user_id: string;
  field_id?: number | null;
  field_name?: string;
  conversation_id?: string | null;
  title: string;
  task_type: string;
  priority: string;
  due_at?: string | null;
  status: 'pending' | 'completed' | 'cancelled' | 'snoozed' | string;
  notes?: string;
  completed_at?: string | null;
  created_at: string;
  updated_at: string;
}

export interface ToolConfirmation {
  id: string;
  user_id: string;
  conversation_id?: string | null;
  tool_name: string;
  args: Record<string, any>;
  preview_summary: string;
  target_resource: string;
  idempotency_key: string;
  status: 'pending' | 'confirmed' | 'rejected' | 'expired' | 'failed' | string;
  result?: Record<string, any>;
  error_message?: string;
  expires_at: string;
  decided_at?: string | null;
  created_at: string;
  already_decided?: boolean;
}

export interface CopilotResponse {
  request_id?: string;
  session_id: string;
  reply: string;
  summary?: string;
  language: string;
  intent?: string;
  response_mode?: string;
  needs_confirmation?: boolean;
  clarification_prompt?: string;
  fields?: FieldDecision[];
  charts?: ChartSpec[];
  warnings?: string[];
  next_steps?: string[];
  technical_notes?: string[];
  timeline?: BriefTimelineEntry[];
  confidence?: string;
  action?: CopilotActionCard | null;
  predictedQuestions?: string[];
  poweredBy?: string;
  tools_used?: ToolTrace[];
  diagnostics?: DiagnosticsMeta;
  conversation_id?: string;
  user_message_id?: string;
  assistant_message_id?: string;
  response_schema_version?: string;
  citations?: KnowledgeCitation[];
  knowledge_claim_mode?: string;
  memory_facts_used?: FarmerMemoryFact[];
}

export interface KnowledgeCitation {
  record_id: string;
  chunk_id: string;
  record_slug: string;
  domain: string;
  crop?: string;
  region: string;
  growth_stage?: string;
  source_org: string;
  title: string;
  url: string;
  license_status: string;
  confidence_quality: string;
  grounding_type: string;
  excerpt: string;
  last_verified_at?: string | null;
  relevance_score: number;
}

export interface ConversationRecord {
  id: string;
  user_id: string;
  primary_field_id?: number | null;
  title: string;
  language: string;
  pinned: boolean;
  archived: boolean;
  message_count: number;
  last_preview?: string;
  last_message_at: string;
  created_at: string;
  updated_at: string;
}

export interface MessageRecord {
  id: string;
  conversation_id: string;
  user_id: string;
  parent_message_id?: string | null;
  role: 'user' | 'assistant' | 'system' | 'tool';
  content: string;
  structured_payload?: Record<string, any>;
  intent?: string;
  provider_used?: string;
  model_name?: string;
  citations?: KnowledgeCitation[];
  tool_traces?: ToolTrace[];
  is_regenerated: boolean;
  active: boolean;
  created_at: string;
}

export interface ConversationDetail {
  conversation: ConversationRecord;
  context?: {
    conversation_id: string;
    active_intent?: string;
    last_field_id?: number | null;
    last_field_name?: string;
  } | null;
  summary?: {
    id: string;
    summary_text: string;
    message_count: number;
    created_at: string;
  } | null;
  messages: MessageRecord[];
  total_messages: number;
}

export interface FarmerMemoryFact {
  id: string;
  user_id: string;
  field_id?: number | null;
  fact_key: string;
  fact_label: string;
  fact_value: any;
  provenance: 'user_entered' | 'sensor_verified' | 'soil_lab' | 'confirmed_ai' | string;
  confidence: number;
  verified_at: string;
  active: boolean;
}

export interface VoiceSessionResponse {
  request_id?: string;
  session_id: string;
  provider: string;
  language: string;
  expires_at: string;
  ws_path: string;
  capabilities?: Record<string, any>;
}

export interface VoiceLatencyMetrics {
  sample_count: number;
  p50_first_audio_ms: number;
  p95_first_audio_ms: number;
  p50_total_turn_ms: number;
  p95_total_turn_ms: number;
  recent_turns?: Array<Record<string, any>>;
}

export interface AIDiagnosticsResponse {
  request_id?: string;
  llm_providers: {
    sarvam_cloud_configured: boolean;
    sarvam_model?: string;
    ollama_online: boolean;
    ollama_primary_model?: string;
    ollama_secondary_model?: string;
    deterministic_fallback: boolean;
  };
  weather_provider: {
    configured: boolean;
    name: string;
  };
  voice_provider: {
    active_provider: string;
    gemini_configured: boolean;
    openai_configured: boolean;
    sarvam_configured: boolean;
    capabilities?: Record<string, any>;
  };
  voice_latency: VoiceLatencyMetrics;
}

export interface BriefPreferences {
  user_id?: string;
  timezone: string;
  morning_brief_time: string;
  evening_brief_enabled: boolean;
  evening_brief_time: string;
  preferred_field_ids: number[];
  event_updates_enabled: boolean;
  voice_readout_enabled: boolean;
  detail_level: 'concise' | 'detailed' | string;
  preferred_language?: string;
  updated_at?: string;
}

export interface BriefStats {
  registered_fields: number;
  scoped_fields: number;
  important_tasks: number;
  completed_tasks_today: number;
  urgent_watering_fields: number;
  stale_or_sensor_fields: number;
  missing_reading_fields: number;
  possible_excess_fields: number;
  steady_fields: number;
  missing_location_fields: number;
}

export interface BriefExplainContext {
  field_id: number;
  field_name: string;
  crop_type: string;
  soil_type: string;
  growth_stage?: string;
  current_moisture?: number | null;
  last_reading_at?: string | null;
  reading_age_hours?: number | null;
  threshold_low: number;
  threshold_high: number;
  predicted_moisture_24h?: number | null;
  prediction_baseline_at?: string | null;
  fao56_net_mm?: number | null;
  fao56_gross_litres?: number | null;
  weather_available: boolean;
  weather_freshness?: string;
  forecast_24h_rain_mm?: number | null;
  status_code: string;
  data_freshness: string;
  reason_in_brief: string;
  reliable_for_decision: boolean;
}

export interface BriefInsight {
  id: string;
  rank: number;
  kind: string;
  field_id?: number;
  field_name?: string;
  severity: 'urgent' | 'attention' | 'info' | 'ok' | string;
  title: string;
  body: string;
  action_label: string;
  action_href: string;
  action_kind: string;
  explain_label: string;
  explain_prompt: string;
  explain_context?: BriefExplainContext;
}

export interface BriefFieldItem {
  field_id: number;
  field_name: string;
  crop_type: string;
  soil_type: string;
  area_acres: number;
  has_coordinates: boolean;
  current_moisture: number | null;
  threshold_low: number;
  threshold_high: number;
  predicted_moisture_24h?: number | null;
  reading_age_hours?: number | null;
  human_age: string;
  data_freshness: string;
  reliable_for_decision: boolean;
  status_code: string;
  status_label: string;
  summary: string;
  expanded_note?: string;
  fao56_net_mm?: number | null;
  fao56_gross_litres?: number | null;
  action_label: string;
  action_href: string;
  explain_label: string;
  explain_prompt: string;
  explain_context: BriefExplainContext;
}

export interface BriefFieldGroup {
  id: string;
  kind: string;
  title: string;
  description: string;
  severity: string;
  count: number;
  default_open: boolean;
  fields: BriefFieldItem[];
}

export interface BriefRainBar {
  label: string;
  rain_mm: number;
  rain_prob: number;
  temp_c: number;
}

export interface BriefWeatherInsight {
  available: boolean;
  is_verified_location: boolean;
  is_cached: boolean;
  field_id?: number;
  field_name?: string;
  location?: string;
  temperature_c?: number | null;
  humidity_pct?: number | null;
  conditions?: string;
  next_24h_rain_mm: number;
  next_24h_rain_prob: number;
  next_72h_rain_mm: number;
  freshness_label: string;
  source_label: string;
  recorded_at?: string | null;
  summary_text: string;
  unverified_fields?: string[];
  rain_bars?: BriefRainBar[];
}

export interface BriefChangeItem {
  kind: 'resolved' | 'new_reading' | 'watered' | 'rain_shift' | 'new_alert' | string;
  field_id?: number;
  field_name?: string;
  title: string;
  detail: string;
  action_href?: string;
}

export interface BriefTimelineEntry {
  id?: number;
  event_key: string;
  event_type: string;
  event_nature?: string;
  nature_label?: string;
  field_id?: number | null;
  field_name?: string;
  title: string;
  description: string;
  source: string;
  occurred_at: string;
  recorded_at: string;
  time_label: string;
  relevance_score: number;
  status: string;
  expires_at?: string | null;
  action_href?: string;
  supporting_data?: Record<string, any>;
}

export interface FarmBriefResponse {
  request_id?: string;
  brief_date: string;
  generated_at: string;
  expires_at: string;
  timezone: string;
  language: string;
  period_window: 'morning' | 'day' | 'evening' | string;
  fingerprint: string;
  from_cache: boolean;
  detail_level: 'concise' | 'detailed' | string;
  voice_readout_enabled: boolean;
  brief_title: string;
  today_label: string;
  updated_label: string;
  collapsed_line_1: string;
  collapsed_line_2: string;
  collapsed_badge: string;
  summary_greeting: string;
  summary_intro: string;
  summary_headline: string;
  summary_detail: string;
  stats: BriefStats;
  changes_since_last_visit?: BriefChangeItem[];
  priority_insights: BriefInsight[];
  weather_insight: BriefWeatherInsight;
  field_groups: BriefFieldGroup[];
  timeline: BriefTimelineEntry[];
  primary_visual?: ChartSpec | null;
  glossary: Array<{ term: string; explanation: string }>;
  freshness_meta: {
    is_stale: boolean;
    has_missing: boolean;
    weather_cached: boolean;
    notes: string[];
  };
  sources: string[];
}
