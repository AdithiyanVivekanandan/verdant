package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"verdant/api/internal/models"
	"verdant/api/internal/services"
)

const readingSelect = `SELECT r.id, r.reading_id::text, COALESCE(r.farmer_id::text, ''), COALESCE(r.farm_id, 'default_farm'),
	r.field_id, r.sensor_id, s.sensor_identifier, f.field_name,
	COALESCE(r.growth_stage, '') AS growth_stage, r.moisture_percentage, r.soil_temperature,
	r.electrical_conductivity, COALESCE(r.measurement_unit, '%'), COALESCE(r.data_quality_status, 'valid'),
	COALESCE(r.ingestion_source, r.source), r.source, r.recorded_at, r.ingested_at, r.validation_status
	FROM sensor_readings r
	JOIN fields f ON f.id = r.field_id
	LEFT JOIN sensors s ON s.id = r.sensor_id`

func scanReading(row pgx.Row) (*models.Reading, error) {
	var r models.Reading
	if err := row.Scan(
		&r.ID, &r.ReadingID, &r.FarmerID, &r.FarmID,
		&r.FieldID, &r.SensorID, &r.SensorIdentifier, &r.FieldName,
		&r.GrowthStage, &r.MoisturePercentage, &r.SoilTemperature,
		&r.ElectricalConductivity, &r.MeasurementUnit, &r.DataQualityStatus,
		&r.IngestionSource, &r.Source, &r.RecordedAt,
		&r.IngestedAt, &r.ValidationStatus,
	); err != nil {
		return nil, err
	}
	return &r, nil
}

type readingInput struct {
	FieldID         int      `json:"field_id"`
	SensorID        *int     `json:"sensor_id"`
	CropGrowthStage string   `json:"crop_growth_stage"`
	GrowthStage     string   `json:"growth_stage"`
	Moisture        float64  `json:"moisture_percentage"`
	SoilTemperature *float64 `json:"soil_temperature"`
	Source          string   `json:"source"`
	RecordedAt      *string  `json:"recorded_at"`
	IdempotencyKey  *string  `json:"idempotency_key"`
}

// CreateReading handles POST /sensors/.
func (a *App) CreateReading(c *fiber.Ctx) error {
	var in readingInput
	if err := json.Unmarshal(c.Body(), &in); err != nil {
		return fail(c, fiber.StatusUnprocessableEntity, "Invalid request body")
	}
	if in.FieldID <= 0 {
		return fail(c, fiber.StatusUnprocessableEntity, "field_id must be greater than 0")
	}
	stage := strings.TrimSpace(in.CropGrowthStage)
	if stage == "" {
		stage = strings.TrimSpace(in.GrowthStage)
	}
	if stage == "" {
		stage = "Vegetative"
	}
	in.CropGrowthStage = stage
	if in.Moisture < 0 || in.Moisture > 100 {
		return fail(c, fiber.StatusUnprocessableEntity, "moisture_percentage must be between 0 and 100")
	}
	if in.SoilTemperature != nil && (*in.SoilTemperature < -50 || *in.SoilTemperature > 80) {
		return fail(c, fiber.StatusUnprocessableEntity, "soil_temperature is out of range")
	}

	field, err := a.fieldForUser(c, in.FieldID)
	if err != nil {
		return err
	}
	if field == nil {
		return fail(c, fiber.StatusNotFound, "Field not found")
	}

	if in.SensorID != nil {
		var exists int
		err := a.Pool.QueryRow(c.UserContext(),
			`SELECT id FROM sensors WHERE id = $1 AND field_id = $2`, *in.SensorID, in.FieldID).Scan(&exists)
		if errors.Is(err, pgx.ErrNoRows) {
			return fail(c, fiber.StatusBadRequest, "Sensor ID does not belong to the selected field")
		}
		if err != nil {
			return err
		}
	}

	recordedAt := time.Now().UTC()
	if in.RecordedAt != nil && strings.TrimSpace(*in.RecordedAt) != "" {
		recordedAt, err = parseTime(*in.RecordedAt)
		if err != nil {
			return fail(c, fiber.StatusUnprocessableEntity, "Invalid recorded_at")
		}
	}
	if recordedAt.After(time.Now().UTC().Add(10 * time.Minute)) {
		return fail(c, fiber.StatusBadRequest, "Recorded time is in the future. Check the date and time.")
	}

	var key *string
	if in.IdempotencyKey != nil && strings.TrimSpace(*in.IdempotencyKey) != "" {
		key = in.IdempotencyKey
	}

	if key != nil {
		existing, err := a.readingByKey(c, *key, &in.FieldID)
		if err != nil {
			return err
		}
		if existing != nil {
			return c.Status(fiber.StatusOK).JSON(existing)
		}
	}

	profile := c.Locals("profile").(*models.Profile)
	source := strings.TrimSpace(in.Source)
	if source != "iot_sensor" && source != "iot_probe" {
		source = "manual"
	}

	var readingID int
	err = a.Pool.QueryRow(c.UserContext(),
		`INSERT INTO sensor_readings (farmer_id, field_id, sensor_id, growth_stage, moisture_percentage,
		 soil_temperature, measurement_unit, data_quality_status, ingestion_source, source, recorded_at, idempotency_key)
		 VALUES ($1::uuid, $2, $3, $4, $5, $6, '%', 'valid', $7, $8, $9, $10) RETURNING id`,
		profile.ID, in.FieldID, in.SensorID, in.CropGrowthStage, in.Moisture, in.SoilTemperature, source, source, recordedAt, key).Scan(&readingID)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			if key != nil {
				existing, lookupErr := a.readingByKey(c, *key, nil)
				if lookupErr != nil {
					return lookupErr
				}
				if existing != nil {
					return c.Status(fiber.StatusOK).JSON(existing)
				}
			}
			return fail(c, fiber.StatusConflict, "This reading was already recorded.")
		}
		return fail(c, fiber.StatusInternalServerError, "Failed to persist sensor reading")
	}

	row := a.Pool.QueryRow(c.UserContext(), readingSelect+` WHERE r.id = $1`, readingID)
	reading, err := scanReading(row)
	if err != nil {
		return err
	}
	services.InvalidateUserBrief(c.UserContext(), a.Pool, profile.ID)
	return c.Status(fiber.StatusCreated).JSON(reading)
}

func (a *App) readingByKey(c *fiber.Ctx, key string, fieldID *int) (*models.Reading, error) {
	query := readingSelect + ` WHERE r.idempotency_key = $1`
	args := []any{key}
	if fieldID != nil {
		query += ` AND r.field_id = $2`
		args = append(args, *fieldID)
	}
	query += ` LIMIT 1`
	reading, err := scanReading(a.Pool.QueryRow(c.UserContext(), query, args...))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return reading, err
}

// ListReadings handles GET /sensors/ with optional filters.
func (a *App) ListReadings(c *fiber.Ctx) error {
	profile := c.Locals("profile").(*models.Profile)

	limit, err := queryInt(c, "limit", 100)
	if err != nil {
		return err
	}
	offset, err := queryInt(c, "offset", 0)
	if err != nil {
		return err
	}
	start, err := queryTime(c, "start_date")
	if err != nil {
		return err
	}
	end, err := queryTime(c, "end_date")
	if err != nil {
		return err
	}

	conditions := []string{"f.user_id = $1::uuid"}
	args := []any{profile.ID}
	if raw := c.Query("field_id"); raw != "" {
		fid, convErr := queryInt(c, "field_id", 0)
		if convErr != nil {
			return convErr
		}
		field, fErr := a.fieldForUser(c, fid)
		if fErr != nil {
			return fail(c, fiber.StatusInternalServerError, "Database error")
		}
		if field == nil {
			return fail(c, fiber.StatusNotFound, "Field not found")
		}
		args = append(args, fid)
		conditions = append(conditions, fmt.Sprintf("r.field_id = $%d", len(args)))
	}
	if start != nil {
		args = append(args, *start)
		conditions = append(conditions, fmt.Sprintf("r.recorded_at >= $%d", len(args)))
	}
	if end != nil {
		args = append(args, *end)
		conditions = append(conditions, fmt.Sprintf("r.recorded_at <= $%d", len(args)))
	}

	args = append(args, limit, offset)
	query := readingSelect + " WHERE " + strings.Join(conditions, " AND ") +
		fmt.Sprintf(" ORDER BY r.recorded_at DESC LIMIT $%d OFFSET $%d", len(args)-1, len(args))

	rows, err := a.Pool.Query(c.UserContext(), query, args...)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Failed to load sensor readings")
	}
	defer rows.Close()
	readings := make([]*models.Reading, 0)
	for rows.Next() {
		reading, scanErr := scanReading(rows)
		if scanErr != nil {
			return fail(c, fiber.StatusInternalServerError, "Failed to read sensor reading")
		}
		readings = append(readings, reading)
	}
	if err := rows.Err(); err != nil {
		return fail(c, fiber.StatusInternalServerError, "Failed to iterate sensor readings")
	}
	return c.JSON(readings)
}

// LatestReading handles GET /sensors/latest/:field_id.
func (a *App) LatestReading(c *fiber.Ctx) error {
	fieldID, err := c.ParamsInt("field_id")
	if err != nil {
		return fail(c, fiber.StatusUnprocessableEntity, "Invalid field id")
	}
	field, err := a.fieldForUser(c, fieldID)
	if err != nil {
		return err
	}
	if field == nil {
		return fail(c, fiber.StatusNotFound, "Field not found")
	}

	reading, err := scanReading(a.Pool.QueryRow(c.UserContext(),
		readingSelect+` WHERE r.field_id = $1 ORDER BY r.recorded_at DESC LIMIT 1`, fieldID))
	if errors.Is(err, pgx.ErrNoRows) {
		return fail(c, fiber.StatusNotFound, "No readings recorded for this field")
	}
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Failed to load latest reading")
	}
	return c.JSON(reading)
}

// IngestTelemetry handles POST /sensors/ingest (single or batch REST sensor payloads with calibration & raw audit).
func (a *App) IngestTelemetry(c *fiber.Ctx) error {
	profile := c.Locals("profile").(*models.Profile)
	rawBody := c.Body()

	var batch struct {
		Readings []services.TelemetryInput `json:"readings"`
	}
	if err := json.Unmarshal(rawBody, &batch); err == nil && len(batch.Readings) > 0 {
		results := make([]services.IngestedReadingResult, 0, len(batch.Readings))
		accepted := 0
		for _, item := range batch.Readings {
			if item.IngestionSource == "" {
				item.IngestionSource = "rest"
			}
			res, ingErr := a.SensorSvc.IngestTelemetry(c.UserContext(), profile.ID, item)
			if ingErr != nil {
				results = append(results, services.IngestedReadingResult{
					FieldID:           item.FieldID,
					SensorIdentifier:  item.SensorIdentifier,
					DataQualityStatus: services.QualityInvalidMeasurement,
					Quarantined:       true,
					Note:              ingErr.Error(),
				})
				continue
			}
			if !res.Quarantined && !res.Duplicate {
				accepted++
			}
			results = append(results, *res)
		}
		return c.Status(fiber.StatusCreated).JSON(fiber.Map{
			"total":    len(results),
			"accepted": accepted,
			"results":  results,
		})
	}

	var single services.TelemetryInput
	if err := json.Unmarshal(rawBody, &single); err != nil {
		return fail(c, fiber.StatusBadRequest, "Invalid sensor telemetry payload")
	}
	if single.FieldID <= 0 {
		return fail(c, fiber.StatusUnprocessableEntity, "field_id is required")
	}
	if single.IngestionSource == "" {
		single.IngestionSource = "rest"
	}
	res, err := a.SensorSvc.IngestTelemetry(c.UserContext(), profile.ID, single)
	if err != nil {
		if errors.Is(err, services.ErrFieldNotOwned) {
			return fail(c, fiber.StatusNotFound, "Field not found")
		}
		return fail(c, fiber.StatusBadRequest, err.Error())
	}
	status := fiber.StatusCreated
	if res.Duplicate {
		status = fiber.StatusOK
	}
	return c.Status(status).JSON(res)
}

// IngestMQTTTelemetry handles POST /sensors/mqtt for authenticated MQTT-to-REST telemetry bridges.
func (a *App) IngestMQTTTelemetry(c *fiber.Ctx) error {
	profile := c.Locals("profile").(*models.Profile)
	var body struct {
		Topic   string                  `json:"topic"`
		Payload services.TelemetryInput `json:"payload"`
	}
	if err := c.BodyParser(&body); err != nil || strings.TrimSpace(body.Topic) == "" {
		return fail(c, fiber.StatusBadRequest, "Expected JSON body with 'topic' and 'payload'")
	}
	farmID, fieldID, sensorIdent, err := services.ParseMQTTTopic(body.Topic)
	if err != nil {
		return fail(c, fiber.StatusBadRequest, err.Error())
	}
	body.Payload.FieldID = fieldID
	if body.Payload.FarmID == "" {
		body.Payload.FarmID = farmID
	}
	if body.Payload.SensorIdentifier == "" {
		body.Payload.SensorIdentifier = sensorIdent
	}
	body.Payload.IngestionSource = "mqtt"

	res, err := a.SensorSvc.IngestTelemetry(c.UserContext(), profile.ID, body.Payload)
	if err != nil {
		if errors.Is(err, services.ErrFieldNotOwned) {
			return fail(c, fiber.StatusNotFound, "Field not found")
		}
		return fail(c, fiber.StatusBadRequest, err.Error())
	}
	return c.Status(fiber.StatusCreated).JSON(res)
}

// ImportCSVReadings handles POST /sensors/import-csv (multipart file or raw text/csv historical import).
func (a *App) ImportCSVReadings(c *fiber.Ctx) error {
	profile := c.Locals("profile").(*models.Profile)
	var defaultFID *int
	if rawFID := strings.TrimSpace(c.Query("field_id", c.FormValue("field_id"))); rawFID != "" {
		fid, err := strconv.Atoi(rawFID)
		if err != nil || fid <= 0 {
			return fail(c, fiber.StatusBadRequest, "Invalid field_id")
		}
		defaultFID = &fid
	}

	var csvContent string
	if fh, err := c.FormFile("file"); err == nil && fh != nil {
		if fh.Size > 5*1024*1024 {
			return fail(c, fiber.StatusRequestEntityTooLarge, "CSV exceeds 5 MB limit")
		}
		f, oErr := fh.Open()
		if oErr != nil {
			return fail(c, fiber.StatusBadRequest, "Could not read CSV upload")
		}
		defer f.Close()
		rawBytes, _ := io.ReadAll(io.LimitReader(f, 5*1024*1024))
		csvContent = string(rawBytes)
	} else {
		csvContent = string(c.Body())
	}
	if strings.TrimSpace(csvContent) == "" {
		return fail(c, fiber.StatusBadRequest, "Empty CSV payload")
	}

	report, err := a.SensorSvc.IngestCSV(c.UserContext(), profile.ID, csvContent, defaultFID)
	if err != nil {
		return fail(c, fiber.StatusBadRequest, err.Error())
	}
	return c.Status(fiber.StatusCreated).JSON(report)
}

// ListRawAuditReadings handles GET /sensors/raw to inspect immutable raw payloads separately from cleaned readings.
func (a *App) ListRawAuditReadings(c *fiber.Ctx) error {
	profile := c.Locals("profile").(*models.Profile)
	var fieldIDPtr *int
	if raw := strings.TrimSpace(c.Query("field_id")); raw != "" {
		fid, err := strconv.Atoi(raw)
		if err != nil || fid <= 0 {
			return fail(c, fiber.StatusBadRequest, "Invalid field_id")
		}
		fieldIDPtr = &fid
	}
	limit, _ := strconv.Atoi(c.Query("limit", "50"))
	items, err := a.SensorSvc.ListRawAudit(c.UserContext(), profile.ID, fieldIDPtr, c.Query("status"), limit)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Failed to load raw sensor audit log")
	}
	return c.JSON(fiber.Map{"raw_readings": items})
}

// FieldSensorsHealth handles GET /fields/:field_id/sensors/health.
func (a *App) FieldSensorsHealth(c *fiber.Ctx) error {
	profile := c.Locals("profile").(*models.Profile)
	fieldID, err := c.ParamsInt("field_id")
	if err != nil {
		return fail(c, fiber.StatusUnprocessableEntity, "Invalid field id")
	}
	reports, err := a.SensorSvc.CheckFieldSensorsHealth(c.UserContext(), profile.ID, fieldID)
	if err != nil {
		if errors.Is(err, services.ErrFieldNotOwned) {
			return fail(c, fiber.StatusNotFound, "Field not found")
		}
		return fail(c, fiber.StatusInternalServerError, "Failed to evaluate sensor health")
	}
	return c.JSON(fiber.Map{"field_id": fieldID, "sensors": reports})
}

// CalibrateSensor handles PATCH /sensors/:sensor_id/calibration.
func (a *App) CalibrateSensor(c *fiber.Ctx) error {
	profile := c.Locals("profile").(*models.Profile)
	sensorID, err := c.ParamsInt("sensor_id")
	if err != nil || sensorID <= 0 {
		return fail(c, fiber.StatusUnprocessableEntity, "Invalid sensor id")
	}
	var body struct {
		CalibrationOffset       float64 `json:"calibration_offset"`
		CalibrationScale        float64 `json:"calibration_scale"`
		ExpectedIntervalMinutes int     `json:"expected_interval_minutes"`
		OfflineAfterMinutes     int     `json:"offline_after_minutes"`
	}
	if err := c.BodyParser(&body); err != nil {
		return fail(c, fiber.StatusBadRequest, "Invalid calibration payload")
	}
	if body.CalibrationScale == 0 {
		body.CalibrationScale = 1
	}
	sen, err := a.SensorSvc.UpdateSensorCalibration(
		c.UserContext(), profile.ID, sensorID,
		body.CalibrationOffset, body.CalibrationScale,
		body.ExpectedIntervalMinutes, body.OfflineAfterMinutes,
	)
	if err != nil {
		if errors.Is(err, services.ErrFieldNotOwned) {
			return fail(c, fiber.StatusNotFound, "Sensor not found")
		}
		return fail(c, fiber.StatusBadRequest, err.Error())
	}
	return c.JSON(sen)
}
