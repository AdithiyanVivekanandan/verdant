package models

import "time"

type Field struct {
	ID          int        `json:"id"`
	UserID      string     `json:"user_id"`
	FieldName   string     `json:"field_name"`
	FarmerName  string     `json:"farmer_name"`
	Location    string     `json:"location"`
	Village     *string    `json:"village"`
	District    *string    `json:"district"`
	State       *string    `json:"state"`
	Latitude    *float64   `json:"latitude"`
	Longitude   *float64   `json:"longitude"`
	AreaAcres   float64    `json:"area_acres"`
	CropType    string     `json:"crop_type"`
	SoilType    string     `json:"soil_type"`
	GrowthStage string     `json:"growth_stage"`
	SowingDate  *time.Time `json:"sowing_date"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

type Sensor struct {
	ID                      int        `json:"id"`
	FieldID                 int        `json:"field_id"`
	FarmerID                *string    `json:"farmer_id,omitempty"`
	FarmID                  string     `json:"farm_id,omitempty"`
	SensorIdentifier        string     `json:"sensor_identifier"`
	SensorType              string     `json:"sensor_type"`
	InstallationDate        *time.Time `json:"installation_date"`
	CalibrationOffset       float64    `json:"calibration_offset"`
	CalibrationScale        float64    `json:"calibration_scale"`
	CalibratedAt            *time.Time `json:"calibrated_at,omitempty"`
	MeasurementUnit         string     `json:"measurement_unit,omitempty"`
	ExpectedIntervalMinutes int        `json:"expected_interval_minutes,omitempty"`
	OfflineAfterMinutes     int        `json:"offline_after_minutes,omitempty"`
	LastSeenAt              *time.Time `json:"last_seen_at,omitempty"`
	ConnectionStatus        string     `json:"connection_status,omitempty"`
}

type Reading struct {
	ID                     int       `json:"id"`
	ReadingID              string    `json:"reading_id,omitempty"`
	FarmerID               string    `json:"farmer_id,omitempty"`
	FarmID                 string    `json:"farm_id,omitempty"`
	FieldID                int       `json:"field_id"`
	SensorID               *int      `json:"sensor_id"`
	SensorIdentifier       *string   `json:"sensor_identifier"`
	FieldName              *string   `json:"field_name"`
	GrowthStage            *string   `json:"growth_stage"`
	MoisturePercentage     float64   `json:"moisture_percentage"`
	SoilTemperature        *float64  `json:"soil_temperature"`
	ElectricalConductivity *float64  `json:"electrical_conductivity,omitempty"`
	MeasurementUnit        string    `json:"measurement_unit,omitempty"`
	DataQualityStatus      string    `json:"data_quality_status,omitempty"`
	IngestionSource        string    `json:"ingestion_source,omitempty"`
	Source                 string    `json:"source"`
	RecordedAt             time.Time `json:"recorded_at"`
	IngestedAt             time.Time `json:"ingested_at"`
	ValidationStatus       string    `json:"validation_status"`
}
