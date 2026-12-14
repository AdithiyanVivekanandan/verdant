export interface FieldOption {
  id: number
  field_name: string
  crop_type: string
}

export interface ReportFieldSummary {
  field_id: number
  field_name: string
  moisture_avg_pct: number | null
  soil_ph: number | null
  measured_litres: number | null
  measured_events: number
  events_with_unknown_volume: number
}

export interface ReportSummary {
  start_at: string
  end_at: string
  generated_at: string
  fields: ReportFieldSummary[]
  measured_litres: number | null
  measured_events: number
  events_with_unknown_volume: number
}

export interface ServingModel {
  status: string
  service_ready: boolean
  model_name: string | null
  model_version: string | null
}
