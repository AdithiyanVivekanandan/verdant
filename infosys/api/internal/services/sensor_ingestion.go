package services

import (
	"context"
	"crypto/rand"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"verdant/api/internal/models"
)

const (
	QualityValid              = "valid"
	QualityMissingValue       = "missing_value"
	QualityInvalidMeasurement = "invalid_measurement"
	QualityOutlierQuarantined = "outlier_quarantined"
	QualityDelayedIngestion   = "delayed_ingestion"
	QualityDuplicateIgnored   = "duplicate_ignored"
	QualityUnmappedSensor     = "unmapped_sensor"
)

type TelemetryInput struct {
	FieldID                int            `json:"field_id"`
	FarmID                 string         `json:"farm_id"`
	SensorID               *int           `json:"sensor_id"`
	SensorIdentifier       string         `json:"sensor_identifier"`
	SoilMoisture           *float64       `json:"soil_moisture"`
	MoisturePercentage     *float64       `json:"moisture_percentage"`
	Temperature            *float64       `json:"temperature"`
	SoilTemperature        *float64       `json:"soil_temperature"`
	ElectricalConductivity *float64       `json:"electrical_conductivity"`
	EC                     *float64       `json:"ec"`
	MeasurementUnit        string         `json:"measurement_unit"`
	IngestionSource        string         `json:"ingestion_source"`
	GrowthStage            string         `json:"growth_stage"`
	CropGrowthStage        string         `json:"crop_growth_stage"`
	Timestamp              *string        `json:"timestamp"`
	RecordedAt             *string        `json:"recorded_at"`
	IdempotencyKey         *string        `json:"idempotency_key"`
	RawPayload             map[string]any `json:"raw_payload,omitempty"`
}

type IngestedReadingResult struct {
	ReadingID              string          `json:"reading_id"`
	RawReadingID           int             `json:"raw_reading_id"`
	FarmerID               string          `json:"farmer_id"`
	FarmID                 string          `json:"farm_id"`
	FieldID                int             `json:"field_id"`
	SensorID               *int            `json:"sensor_id,omitempty"`
	SensorIdentifier       string          `json:"sensor_identifier,omitempty"`
	RawMoisture            *float64        `json:"raw_moisture,omitempty"`
	SoilMoisture           *float64        `json:"soil_moisture,omitempty"`
	Temperature            *float64        `json:"temperature,omitempty"`
	ElectricalConductivity *float64        `json:"electrical_conductivity,omitempty"`
	MeasurementUnit        string          `json:"measurement_unit"`
	DataQualityStatus      string          `json:"data_quality_status"`
	IngestionSource        string          `json:"ingestion_source"`
	Timestamp              time.Time       `json:"timestamp"`
	IngestedAt             time.Time       `json:"ingested_at"`
	Duplicate              bool            `json:"duplicate,omitempty"`
	Quarantined            bool            `json:"quarantined,omitempty"`
	Note                   string          `json:"note,omitempty"`
	Canonical              *models.Reading `json:"canonical_reading,omitempty"`
}

type RawReadingAudit struct {
	ID                int       `json:"id"`
	ReadingID         string    `json:"reading_id"`
	FarmerID          string    `json:"farmer_id"`
	FarmID            string    `json:"farm_id"`
	FieldID           int       `json:"field_id"`
	SensorID          *int      `json:"sensor_id,omitempty"`
	SensorIdentifier  string    `json:"sensor_identifier"`
	RawMoisture       *float64  `json:"raw_moisture"`
	RawTemperature    *float64  `json:"raw_temperature"`
	RawEC             *float64  `json:"raw_ec"`
	MeasurementUnit   string    `json:"measurement_unit"`
	DataQualityStatus string    `json:"data_quality_status"`
	IngestionSource   string    `json:"ingestion_source"`
	ServerRecordedAt  time.Time `json:"server_recorded_at"`
	IngestedAt        time.Time `json:"ingested_at"`
}

type CSVImportReport struct {
	TotalRows    int                     `json:"total_rows"`
	AcceptedRows int                     `json:"accepted_rows"`
	DuplicateRows int                    `json:"duplicate_rows"`
	MissingRows  int                     `json:"missing_rows"`
	InvalidRows  int                     `json:"invalid_rows"`
	OutlierRows  int                     `json:"outlier_rows"`
	Results      []IngestedReadingResult `json:"results"`
}

type SensorHealthReport struct {
	SensorID                int        `json:"sensor_id"`
	FieldID                 int        `json:"field_id"`
	SensorIdentifier        string     `json:"sensor_identifier"`
	SensorType              string     `json:"sensor_type"`
	ConnectionStatus        string     `json:"connection_status"` // online | delayed | offline | stale | never_seen
	LastSeenAt              *time.Time `json:"last_seen_at,omitempty"`
	MinutesSinceLastSeen    *float64   `json:"minutes_since_last_seen,omitempty"`
	ExpectedIntervalMinutes int        `json:"expected_interval_minutes"`
	OfflineAfterMinutes     int        `json:"offline_after_minutes"`
	CalibrationOffset       float64    `json:"calibration_offset"`
	CalibrationScale        float64    `json:"calibration_scale"`
	InvalidCount24h         int        `json:"invalid_count_24h"`
	MissingCount24h         int        `json:"missing_count_24h"`
}

type SensorIngestionService struct {
	Pool *pgxpool.Pool
}

func NewSensorIngestionService(pool *pgxpool.Pool) *SensorIngestionService {
	return &SensorIngestionService{Pool: pool}
}

func newUUIDStr() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return fmt.Sprintf("%s-%s-%s-%s-%s",
		hex.EncodeToString(b[0:4]),
		hex.EncodeToString(b[4:6]),
		hex.EncodeToString(b[6:8]),
		hex.EncodeToString(b[8:10]),
		hex.EncodeToString(b[10:16]),
	)
}

// NormalizeMoistureUnit converts ratio (0..1 v/v), percentage (%), or kPa/centibar soil tension to canonical %.
func NormalizeMoistureUnit(val float64, unit string) (float64, string, error) {
	u := strings.ToLower(strings.TrimSpace(unit))
	switch u {
	case "", "%", "pct", "percent", "percentage":
		return val, "%", nil
	case "ratio", "fraction", "v/v", "vwc", "m3/m3":
		if val < 0 || val > 1.05 {
			return 0, "", fmt.Errorf("fraction moisture %.3f out of [0, 1] range", val)
		}
		return PyRound(val*100.0, 2), "%", nil
	case "kpa", "cb", "centibar":
		// Approximate tension-to-volumetric % mapping (0 kPa saturated ~62%, 150 kPa very dry ~5%)
		absV := math.Abs(val)
		if absV > 300 {
			return 0, "", fmt.Errorf("soil tension %.1f %s out of sensor range", val, u)
		}
		est := math.Max(5.0, math.Min(62.0, 62.0-0.38*absV))
		return PyRound(est, 2), "%", nil
	default:
		return 0, "", fmt.Errorf("unsupported measurement_unit %q", unit)
	}
}

// ParseFlexibleTimestamp validates client/device timestamps into UTC, returning whether parsing succeeded.
func ParseFlexibleTimestamp(raw *string, fallback time.Time) (time.Time, *time.Time, error) {
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return fallback, nil, nil
	}
	s := strings.TrimSpace(*raw)
	layouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02 15:04:05",
		"2006-01-02T15:04:05",
		"2006-01-02 15:04",
		"2006-01-02",
	}
	for _, layout := range layouts {
		if parsed, err := time.Parse(layout, s); err == nil {
			utc := parsed.UTC()
			return utc, &utc, nil
		}
	}
	if unixSec, err := strconv.ParseInt(s, 10, 64); err == nil && unixSec > 1000000000 {
		utc := time.Unix(unixSec, 0).UTC()
		return utc, &utc, nil
	}
	return time.Time{}, nil, fmt.Errorf("unparseable timestamp %q", s)
}

func (s *SensorIngestionService) IngestTelemetry(ctx context.Context, farmerID string, in TelemetryInput) (*IngestedReadingResult, error) {
	now := time.Now().UTC()
	farmID := strings.TrimSpace(in.FarmID)
	if farmID == "" {
		farmID = "default_farm"
	}
	unit := strings.TrimSpace(in.MeasurementUnit)
	if unit == "" {
		unit = "%"
	}
	src := normalizeIngestionSource(in.IngestionSource)

	rawMoist := in.SoilMoisture
	if rawMoist == nil {
		rawMoist = in.MoisturePercentage
	}
	rawTemp := in.Temperature
	if rawTemp == nil {
		rawTemp = in.SoilTemperature
	}
	rawEC := in.ElectricalConductivity
	if rawEC == nil {
		rawEC = in.EC
	}

	rawTimePtr := in.Timestamp
	if rawTimePtr == nil {
		rawTimePtr = in.RecordedAt
	}
	recordedAt, deviceTs, tsErr := ParseFlexibleTimestamp(rawTimePtr, now)

	// Stage 1: Verify field ownership
	var fieldStage string
	if s.Pool != nil {
		err := s.Pool.QueryRow(ctx,
			`SELECT COALESCE(growth_stage, 'Vegetative') FROM fields WHERE id = $1 AND user_id = $2::uuid`,
			in.FieldID, farmerID,
		).Scan(&fieldStage)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrFieldNotOwned
		}
		if err != nil {
			return nil, err
		}
	} else {
		fieldStage = "Vegetative"
	}

	growthStage := strings.TrimSpace(in.GrowthStage)
	if growthStage == "" {
		growthStage = strings.TrimSpace(in.CropGrowthStage)
	}
	if growthStage == "" {
		growthStage = fieldStage
	}

	// Stage 2: Resolve sensor mapping + calibration (never trust mismatched sensor-to-field mappings)
	var sensorIDPtr = in.SensorID
	sensorIdent := strings.TrimSpace(in.SensorIdentifier)
	calOffset := 0.0
	calScale := 1.0
	mappingFailed := false

	if s.Pool != nil && (sensorIDPtr != nil || sensorIdent != "") {
		var dbID int
		var dbIdent string
		var qErr error
		if sensorIDPtr != nil && *sensorIDPtr > 0 {
			qErr = s.Pool.QueryRow(ctx, `
				SELECT id, sensor_identifier, COALESCE(calibration_offset, 0), COALESCE(calibration_scale, 1)
				FROM sensors WHERE id = $1 AND field_id = $2`,
				*sensorIDPtr, in.FieldID,
			).Scan(&dbID, &dbIdent, &calOffset, &calScale)
		} else {
			qErr = s.Pool.QueryRow(ctx, `
				SELECT id, sensor_identifier, COALESCE(calibration_offset, 0), COALESCE(calibration_scale, 1)
				FROM sensors WHERE sensor_identifier = $1 AND field_id = $2`,
				sensorIdent, in.FieldID,
			).Scan(&dbID, &dbIdent, &calOffset, &calScale)
		}
		if errors.Is(qErr, pgx.ErrNoRows) {
			mappingFailed = true
		} else if qErr != nil {
			return nil, qErr
		} else {
			sensorIDPtr = &dbID
			sensorIdent = dbIdent
			if calScale <= 0 {
				calScale = 1.0
			}
		}
	}

	if tsErr != nil {
		recordedAt = now
	}

	// Build raw payload JSON safely
	rawJSONBytes, _ := json.Marshal(in)
	readingUUID := newUUIDStr()

	// Stage 3: Duplicate detection & idempotency check
	var idemPtr *string
	if in.IdempotencyKey != nil && strings.TrimSpace(*in.IdempotencyKey) != "" {
		k := strings.TrimSpace(*in.IdempotencyKey)
		idemPtr = &k
	} else if !mappingFailed && tsErr == nil && (sensorIDPtr != nil || sensorIdent != "") {
		// Deterministic natural deduplication key for timestamped IoT/CSV replays
		k := fmt.Sprintf("auto:%d:%s:%d", in.FieldID, sensorIdent, recordedAt.Unix())
		idemPtr = &k
	}

	if s.Pool != nil && idemPtr != nil {
		var existingRawID int
		var existingUUID string
		var existingStatus string
		dupErr := s.Pool.QueryRow(ctx, `
			SELECT id, reading_id::text, data_quality_status
			FROM sensor_readings_raw
			WHERE idempotency_key = $1 AND field_id = $2
			LIMIT 1`, *idemPtr, in.FieldID).Scan(&existingRawID, &existingUUID, &existingStatus)
		if dupErr == nil {
			return &IngestedReadingResult{
				ReadingID:         existingUUID,
				RawReadingID:      existingRawID,
				FarmerID:          farmerID,
				FarmID:            farmID,
				FieldID:           in.FieldID,
				SensorID:          sensorIDPtr,
				SensorIdentifier:  sensorIdent,
				RawMoisture:       rawMoist,
				MeasurementUnit:   unit,
				DataQualityStatus: QualityDuplicateIgnored,
				IngestionSource:   src,
				Timestamp:         recordedAt,
				IngestedAt:        now,
				Duplicate:         true,
				Note:              fmt.Sprintf("Idempotent duplicate skipped (original reading_id=%s, status=%s)", existingUUID, existingStatus),
			}, nil
		}
	}

	// Stage 4: Classify quality status & validate values strictly
	qualityStatus := QualityValid
	quarantined := false
	note := ""
	var cleanMoisture *float64

	switch {
	case mappingFailed:
		qualityStatus = QualityUnmappedSensor
		quarantined = true
		note = "Sensor identifier or sensor_id is not registered on this field"
	case tsErr != nil:
		qualityStatus = QualityInvalidMeasurement
		quarantined = true
		note = tsErr.Error()
	case recordedAt.After(now.Add(10 * time.Minute)):
		qualityStatus = QualityInvalidMeasurement
		quarantined = true
		note = "Server-side timestamp check rejected future clock skew (> 10 minutes ahead of UTC)"
	case rawMoist == nil:
		qualityStatus = QualityMissingValue
		quarantined = true
		note = "Missing soil_moisture preserved as NULL (never coerced to 0)"
	default:
		normVal, _, normErr := NormalizeMoistureUnit(*rawMoist, unit)
		if normErr != nil {
			qualityStatus = QualityInvalidMeasurement
			quarantined = true
			note = normErr.Error()
		} else {
			calibrated := PyRound(normVal*calScale+calOffset, 2)
			if calibrated < 0 || calibrated > 100 {
				qualityStatus = QualityInvalidMeasurement
				quarantined = true
				note = fmt.Sprintf("Calibrated soil moisture %.2f%% is outside valid 0–100%% bounds", calibrated)
			} else if rawTemp != nil && (*rawTemp < -50 || *rawTemp > 80) {
				qualityStatus = QualityInvalidMeasurement
				quarantined = true
				note = fmt.Sprintf("Soil temperature %.1fC is outside sensor bounds (-50..80)", *rawTemp)
			} else if rawEC != nil && (*rawEC < 0 || *rawEC > 30) {
				qualityStatus = QualityInvalidMeasurement
				quarantined = true
				note = fmt.Sprintf("Electrical conductivity %.2f dS/m is outside bounds (0..30)", *rawEC)
			} else {
				// Outlier detection: >35% step jump within 20 minutes around timestamp
				if s.isSuddenOutlier(ctx, in.FieldID, recordedAt, calibrated) {
					qualityStatus = QualityOutlierQuarantined
					quarantined = true
					note = fmt.Sprintf("Sudden step spike (%.1f%% vs recent neighborhood) quarantined for audit", calibrated)
				} else {
					cleanMoisture = &calibrated
					if now.Sub(recordedAt) > 6*time.Hour {
						qualityStatus = QualityDelayedIngestion
						note = "Delayed historical telemetry validated and stored out-of-order"
					}
				}
			}
		}
	}

	// Stage 5: Persist immutable raw audit record first
	var rawID int
	if s.Pool != nil {
		// Prevent non-valid duplicate idem keys from colliding on unique index while keeping lookup clean
		var rawIdem *string
		if !quarantined || qualityStatus == QualityMissingValue {
			rawIdem = idemPtr
		}
		err := s.Pool.QueryRow(ctx, `
			INSERT INTO sensor_readings_raw (
				reading_id, farmer_id, farm_id, field_id, sensor_id, sensor_identifier,
				raw_moisture, raw_temperature, raw_ec, measurement_unit, data_quality_status,
				ingestion_source, idempotency_key, device_timestamp, server_recorded_at, ingested_at, raw_payload
			) VALUES (
				$1::uuid, $2::uuid, $3, $4, $5, $6,
				$7, $8, $9, $10, $11,
				$12, $13, $14, $15, $16, $17::jsonb
			) RETURNING id`,
			readingUUID, farmerID, farmID, in.FieldID, sensorIDPtr, sensorIdent,
			rawMoist, rawTemp, rawEC, unit, qualityStatus,
			src, rawIdem, deviceTs, recordedAt, now, string(rawJSONBytes),
		).Scan(&rawID)
		if err != nil {
			return nil, err
		}
		if sensorIDPtr != nil && !mappingFailed {
			_, _ = s.Pool.Exec(ctx, `
				UPDATE sensors
				SET last_seen_at = GREATEST(COALESCE(last_seen_at, $2), $2),
				    connection_status = CASE WHEN $3 = 'delayed_ingestion' THEN 'delayed' ELSE 'online' END,
				    updated_at = NOW()
				WHERE id = $1`, *sensorIDPtr, now, qualityStatus)
		}
	}

	res := &IngestedReadingResult{
		ReadingID:              readingUUID,
		RawReadingID:           rawID,
		FarmerID:               farmerID,
		FarmID:                 farmID,
		FieldID:                in.FieldID,
		SensorID:               sensorIDPtr,
		SensorIdentifier:       sensorIdent,
		RawMoisture:            rawMoist,
		SoilMoisture:           cleanMoisture,
		Temperature:            rawTemp,
		ElectricalConductivity: rawEC,
		MeasurementUnit:        "%",
		DataQualityStatus:      qualityStatus,
		IngestionSource:        src,
		Timestamp:              recordedAt,
		IngestedAt:             now,
		Quarantined:            quarantined,
		Note:                   note,
	}

	// Stage 6: Only valid / delayed calibrated telemetry enters canonical sensor_readings
	if !quarantined && cleanMoisture != nil && s.Pool != nil {
		valStatus := "valid"
		if qualityStatus == QualityDelayedIngestion {
			valStatus = "delayed"
		}
		legacySource := src
		if legacySource == "mqtt" || legacySource == "rest" || legacySource == "csv_import" {
			legacySource = "iot_sensor"
		}
		var canonicalID int
		err := s.Pool.QueryRow(ctx, `
			INSERT INTO sensor_readings (
				reading_id, farmer_id, farm_id, field_id, sensor_id, growth_stage,
				moisture_percentage, soil_temperature, electrical_conductivity,
				measurement_unit, data_quality_status, ingestion_source,
				source, recorded_at, ingested_at, validation_status, idempotency_key, raw_reading_id
			) VALUES (
				$1::uuid, $2::uuid, $3, $4, $5, $6,
				$7, $8, $9,
				'%', $10, $11,
				$12, $13, $14, $15, $16, $17
			) RETURNING id`,
			readingUUID, farmerID, farmID, in.FieldID, sensorIDPtr, growthStage,
			*cleanMoisture, rawTemp, rawEC,
			qualityStatus, src,
			legacySource, recordedAt, now, valStatus, idemPtr, rawID,
		).Scan(&canonicalID)
		if err != nil {
			return nil, err
		}
		res.Canonical = &models.Reading{
			ID:                     canonicalID,
			ReadingID:              readingUUID,
			FarmerID:               farmerID,
			FarmID:                 farmID,
			FieldID:                in.FieldID,
			SensorID:               sensorIDPtr,
			SensorIdentifier:       strPtrIfNotEmpty(sensorIdent),
			GrowthStage:            &growthStage,
			MoisturePercentage:     *cleanMoisture,
			SoilTemperature:        rawTemp,
			ElectricalConductivity: rawEC,
			MeasurementUnit:        "%",
			DataQualityStatus:      qualityStatus,
			IngestionSource:        src,
			Source:                 legacySource,
			RecordedAt:             recordedAt,
			IngestedAt:             now,
			ValidationStatus:       valStatus,
		}
		InvalidateUserBrief(ctx, s.Pool, farmerID)
	}

	return res, nil
}

func (s *SensorIngestionService) isSuddenOutlier(ctx context.Context, fieldID int, recordedAt time.Time, candidate float64) bool {
	if s.Pool == nil {
		return false
	}
	var neighbor float64
	err := s.Pool.QueryRow(ctx, `
		SELECT moisture_percentage
		FROM sensor_readings
		WHERE field_id = $1
		  AND recorded_at BETWEEN $2 AND $3
		ORDER BY ABS(EXTRACT(EPOCH FROM (recorded_at - $4))) ASC
		LIMIT 1`,
		fieldID, recordedAt.Add(-20*time.Minute), recordedAt.Add(20*time.Minute), recordedAt,
	).Scan(&neighbor)
	if err != nil {
		return false
	}
	return math.Abs(candidate-neighbor) > 35.0
}

func (s *SensorIngestionService) IngestCSV(ctx context.Context, farmerID, rawCSV string, defaultFieldID *int) (CSVImportReport, error) {
	reader := csv.NewReader(strings.NewReader(strings.TrimSpace(rawCSV)))
	reader.TrimLeadingSpace = true
	headers, err := reader.Read()
	if err != nil {
		return CSVImportReport{}, fmt.Errorf("failed to read CSV header: %w", err)
	}
	colIdx := make(map[string]int, len(headers))
	for i, h := range headers {
		colIdx[strings.ToLower(strings.TrimSpace(h))] = i
	}

	report := CSVImportReport{Results: []IngestedReadingResult{}}
	for {
		row, rErr := reader.Read()
		if rErr == io.EOF {
			break
		}
		if rErr != nil {
			report.TotalRows++
			report.InvalidRows++
			continue
		}
		report.TotalRows++

		cell := func(keys ...string) string {
			for _, k := range keys {
				if idx, ok := colIdx[k]; ok && idx < len(row) {
					return strings.TrimSpace(row[idx])
				}
			}
			return ""
		}

		fid := 0
		if defaultFieldID != nil && *defaultFieldID > 0 {
			fid = *defaultFieldID
		}
		if rawFID := cell("field_id"); rawFID != "" {
			if parsed, convErr := strconv.Atoi(rawFID); convErr == nil {
				fid = parsed
			}
		}

		in := TelemetryInput{
			FieldID:          fid,
			FarmID:           cell("farm_id"),
			SensorIdentifier: cell("sensor_identifier", "sensor_id"),
			MeasurementUnit:  cell("measurement_unit", "unit"),
			IngestionSource:  "csv_import",
		}
		if ts := cell("timestamp", "recorded_at"); ts != "" {
			in.Timestamp = &ts
		}
		if mStr := cell("soil_moisture", "moisture_percentage", "moisture"); mStr != "" {
			if mVal, convErr := strconv.ParseFloat(mStr, 64); convErr == nil {
				in.SoilMoisture = &mVal
			} else {
				bad := -999.0
				in.SoilMoisture = &bad
			}
		}
		if tStr := cell("temperature", "soil_temperature"); tStr != "" {
			if tVal, convErr := strconv.ParseFloat(tStr, 64); convErr == nil {
				in.Temperature = &tVal
			}
		}
		if ecStr := cell("electrical_conductivity", "ec"); ecStr != "" {
			if ecVal, convErr := strconv.ParseFloat(ecStr, 64); convErr == nil {
				in.ElectricalConductivity = &ecVal
			}
		}

		res, ingErr := s.IngestTelemetry(ctx, farmerID, in)
		if ingErr != nil {
			report.InvalidRows++
			report.Results = append(report.Results, IngestedReadingResult{
				FieldID:           fid,
				SensorIdentifier:  in.SensorIdentifier,
				DataQualityStatus: QualityInvalidMeasurement,
				IngestionSource:   "csv_import",
				Quarantined:       true,
				Note:              ingErr.Error(),
			})
			continue
		}
		report.Results = append(report.Results, *res)
		switch res.DataQualityStatus {
		case QualityDuplicateIgnored:
			report.DuplicateRows++
		case QualityMissingValue:
			report.MissingRows++
		case QualityOutlierQuarantined:
			report.OutlierRows++
		case QualityInvalidMeasurement, QualityUnmappedSensor:
			report.InvalidRows++
		default:
			report.AcceptedRows++
		}
	}
	return report, nil
}

// ParseMQTTTopic extracts farm_id, field_id, and sensor_identifier from MQTT IoT telemetry topics.
// Supports: verdant/farms/{farm_id}/fields/{field_id}/sensors/{sensor_identifier}/telemetry
func ParseMQTTTopic(topic string) (farmID string, fieldID int, sensorIdentifier string, err error) {
	parts := strings.Split(strings.Trim(strings.TrimSpace(topic), "/"), "/")
	for i := 0; i < len(parts)-1; i++ {
		switch parts[i] {
		case "farms":
			farmID = parts[i+1]
		case "fields":
			if fid, convErr := strconv.Atoi(parts[i+1]); convErr == nil {
				fieldID = fid
			}
		case "sensors":
			sensorIdentifier = parts[i+1]
		}
	}
	if fieldID <= 0 || sensorIdentifier == "" {
		return "", 0, "", fmt.Errorf("invalid MQTT telemetry topic %q: expected .../fields/{field_id}/sensors/{sensor_identifier}/telemetry", topic)
	}
	if farmID == "" {
		farmID = "default_farm"
	}
	return farmID, fieldID, sensorIdentifier, nil
}

func (s *SensorIngestionService) CheckFieldSensorsHealth(ctx context.Context, farmerID string, fieldID int) ([]SensorHealthReport, error) {
	if s.Pool == nil {
		return []SensorHealthReport{}, nil
	}
	var owned int
	if err := s.Pool.QueryRow(ctx, `SELECT id FROM fields WHERE id = $1 AND user_id = $2::uuid`, fieldID, farmerID).Scan(&owned); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrFieldNotOwned
		}
		return nil, err
	}

	rows, err := s.Pool.Query(ctx, `
		SELECT s.id, s.field_id, s.sensor_identifier, s.sensor_type,
		       COALESCE(s.calibration_offset, 0), COALESCE(s.calibration_scale, 1),
		       COALESCE(s.expected_interval_minutes, 60), COALESCE(s.offline_after_minutes, 180),
		       COALESCE(s.last_seen_at, MAX(r.recorded_at)) AS effective_seen,
		       (SELECT count(*) FROM sensor_readings_raw rr WHERE rr.sensor_id = s.id AND rr.data_quality_status = 'invalid_measurement' AND rr.ingested_at >= NOW() - INTERVAL '24 hours')::int,
		       (SELECT count(*) FROM sensor_readings_raw rr WHERE rr.sensor_id = s.id AND rr.data_quality_status = 'missing_value' AND rr.ingested_at >= NOW() - INTERVAL '24 hours')::int
		FROM sensors s
		LEFT JOIN sensor_readings r ON r.sensor_id = s.id
		WHERE s.field_id = $1
		GROUP BY s.id
		ORDER BY s.sensor_identifier ASC`, fieldID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	now := time.Now().UTC()
	out := []SensorHealthReport{}
	for rows.Next() {
		var rep SensorHealthReport
		var seen *time.Time
		if err := rows.Scan(
			&rep.SensorID, &rep.FieldID, &rep.SensorIdentifier, &rep.SensorType,
			&rep.CalibrationOffset, &rep.CalibrationScale,
			&rep.ExpectedIntervalMinutes, &rep.OfflineAfterMinutes,
			&seen, &rep.InvalidCount24h, &rep.MissingCount24h,
		); err != nil {
			return nil, err
		}
		rep.LastSeenAt = seen
		if seen == nil {
			rep.ConnectionStatus = "never_seen"
		} else {
			mins := PyRound(now.Sub(seen.UTC()).Minutes(), 1)
			rep.MinutesSinceLastSeen = &mins
			switch {
			case mins > float64(rep.OfflineAfterMinutes):
				rep.ConnectionStatus = "offline"
			case mins > float64(rep.ExpectedIntervalMinutes)*1.5:
				rep.ConnectionStatus = "stale"
			default:
				rep.ConnectionStatus = "online"
			}
		}
		_, _ = s.Pool.Exec(ctx, `UPDATE sensors SET connection_status = $2 WHERE id = $1`, rep.SensorID, rep.ConnectionStatus)
		out = append(out, rep)
	}
	return out, rows.Err()
}

func (s *SensorIngestionService) UpdateSensorCalibration(ctx context.Context, farmerID string, sensorID int, offset, scale float64, expectedMin, offlineMin int) (*models.Sensor, error) {
	if s.Pool == nil {
		return nil, fmt.Errorf("database unavailable")
	}
	if scale <= 0 || scale > 10 {
		return nil, fmt.Errorf("calibration_scale must be between 0 and 10")
	}
	if offset < -50 || offset > 50 {
		return nil, fmt.Errorf("calibration_offset must be between -50 and +50")
	}
	if expectedMin <= 0 {
		expectedMin = 60
	}
	if offlineMin < expectedMin {
		offlineMin = expectedMin * 3
	}

	var sen models.Sensor
	err := s.Pool.QueryRow(ctx, `
		UPDATE sensors s
		SET calibration_offset = $3,
		    calibration_scale = $4,
		    calibrated_at = NOW(),
		    expected_interval_minutes = $5,
		    offline_after_minutes = $6,
		    updated_at = NOW()
		FROM fields f
		WHERE s.id = $1 AND s.field_id = f.id AND f.user_id = $2::uuid
		RETURNING s.id, s.field_id, s.sensor_identifier, s.sensor_type, s.installation_date,
		          s.calibration_offset, s.calibration_scale, s.calibrated_at,
		          s.measurement_unit, s.expected_interval_minutes, s.offline_after_minutes,
		          s.last_seen_at, s.connection_status`,
		sensorID, farmerID, offset, scale, expectedMin, offlineMin,
	).Scan(
		&sen.ID, &sen.FieldID, &sen.SensorIdentifier, &sen.SensorType, &sen.InstallationDate,
		&sen.CalibrationOffset, &sen.CalibrationScale, &sen.CalibratedAt,
		&sen.MeasurementUnit, &sen.ExpectedIntervalMinutes, &sen.OfflineAfterMinutes,
		&sen.LastSeenAt, &sen.ConnectionStatus,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrFieldNotOwned
	}
	if err != nil {
		return nil, err
	}
	return &sen, nil
}

func (s *SensorIngestionService) ListRawAudit(ctx context.Context, farmerID string, fieldID *int, status string, limit int) ([]RawReadingAudit, error) {
	if s.Pool == nil {
		return []RawReadingAudit{}, nil
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	q := `
		SELECT id, reading_id::text, farmer_id::text, farm_id, field_id, sensor_id,
		       sensor_identifier, raw_moisture, raw_temperature, raw_ec,
		       measurement_unit, data_quality_status, ingestion_source, server_recorded_at, ingested_at
		FROM sensor_readings_raw
		WHERE farmer_id = $1::uuid`
	args := []any{farmerID}
	if fieldID != nil && *fieldID > 0 {
		args = append(args, *fieldID)
		q += fmt.Sprintf(" AND field_id = $%d", len(args))
	}
	if strings.TrimSpace(status) != "" {
		args = append(args, strings.TrimSpace(status))
		q += fmt.Sprintf(" AND data_quality_status = $%d", len(args))
	}
	args = append(args, limit)
	q += fmt.Sprintf(" ORDER BY ingested_at DESC LIMIT $%d", len(args))

	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []RawReadingAudit{}
	for rows.Next() {
		var r RawReadingAudit
		if err := rows.Scan(
			&r.ID, &r.ReadingID, &r.FarmerID, &r.FarmID, &r.FieldID, &r.SensorID,
			&r.SensorIdentifier, &r.RawMoisture, &r.RawTemperature, &r.RawEC,
			&r.MeasurementUnit, &r.DataQualityStatus, &r.IngestionSource, &r.ServerRecordedAt, &r.IngestedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func normalizeIngestionSource(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "mqtt":
		return "mqtt"
	case "csv", "csv_import":
		return "csv_import"
	case "manual":
		return "manual"
	case "rest", "iot_sensor", "iot_probe":
		return "rest"
	default:
		return "rest"
	}
}

func strPtrIfNotEmpty(v string) *string {
	if strings.TrimSpace(v) == "" {
		return nil
	}
	return &v
}
