package api

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"verdant/api/internal/models"
	"verdant/api/internal/services"
)

const fieldColumns = `id, user_id::text, field_name, farmer_name, location, village, district,
	state, latitude, longitude, area_acres, crop_type, soil_type, growth_stage, sowing_date,
	created_at, updated_at`

func scanField(row pgx.Row) (*models.Field, error) {
	var f models.Field
	if err := row.Scan(&f.ID, &f.UserID, &f.FieldName, &f.FarmerName, &f.Location, &f.Village,
		&f.District, &f.State, &f.Latitude, &f.Longitude, &f.AreaAcres, &f.CropType, &f.SoilType,
		&f.GrowthStage, &f.SowingDate, &f.CreatedAt, &f.UpdatedAt); err != nil {
		return nil, err
	}
	return &f, nil
}

func fieldsForUser(ctx context.Context, pool *pgxpool.Pool, userID string) ([]models.Field, error) {
	rows, err := pool.Query(ctx, `SELECT `+fieldColumns+` FROM fields WHERE user_id = $1::uuid ORDER BY field_name`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.Field{}
	for rows.Next() {
		f, err := scanField(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *f)
	}
	return out, rows.Err()
}

func (a *App) fieldForUser(c *fiber.Ctx, fieldID int) (*models.Field, error) {
	profile := c.Locals("profile").(*models.Profile)
	row := a.Pool.QueryRow(c.UserContext(),
		`SELECT `+fieldColumns+` FROM fields WHERE id = $1 AND user_id = $2::uuid`, fieldID, profile.ID)
	field, err := scanField(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return field, nil
}

type fieldInput struct {
	fieldName   string
	farmerName  string
	location    string
	village     *string
	district    *string
	state       *string
	latitude    *float64
	longitude   *float64
	area        float64
	cropType    string
	soilType    string
	growthStage string
	sowingDate  *time.Time
}

// CreateField handles POST /fields/.
func (a *App) CreateField(c *fiber.Ctx) error {
	var body map[string]json.RawMessage
	if err := json.Unmarshal(c.Body(), &body); err != nil {
		return fail(c, fiber.StatusUnprocessableEntity, "Invalid request body")
	}

	var in fieldInput
	var err *fiber.Error
	if in, err = decodeFieldCreate(body); err != nil {
		return fail(c, err.Code, err.Message)
	}

	profile := c.Locals("profile").(*models.Profile)
	row := a.Pool.QueryRow(c.UserContext(),
		`INSERT INTO fields (user_id, field_name, farmer_name, location, village, district, state,
		 latitude, longitude, area_acres, crop_type, soil_type, growth_stage, sowing_date)
		 VALUES ($1::uuid, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
		 RETURNING `+fieldColumns,
		profile.ID, in.fieldName, in.farmerName, in.location, in.village, in.district, in.state,
		in.latitude, in.longitude, in.area, in.cropType, in.soilType, in.growthStage, in.sowingDate)

	field, err2 := scanField(row)
	if err2 != nil {
		return fail(c, fiber.StatusInternalServerError, "Failed to create field")
	}
	services.InvalidateUserBrief(c.UserContext(), a.Pool, profile.ID)
	return c.Status(fiber.StatusCreated).JSON(field)
}

// ListFields handles GET /fields/.
func (a *App) ListFields(c *fiber.Ctx) error {
	profile := c.Locals("profile").(*models.Profile)
	rows, err := a.Pool.Query(c.UserContext(),
		`SELECT `+fieldColumns+` FROM fields WHERE user_id = $1::uuid ORDER BY created_at DESC`, profile.ID)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Failed to load fields")
	}
	defer rows.Close()
	fields := make([]*models.Field, 0)
	for rows.Next() {
		field, scanErr := scanField(rows)
		if scanErr != nil {
			return fail(c, fiber.StatusInternalServerError, "Failed to read field record")
		}
		fields = append(fields, field)
	}
	if err := rows.Err(); err != nil {
		return fail(c, fiber.StatusInternalServerError, "Failed to iterate fields")
	}
	return c.JSON(fields)
}

// GetField handles GET /fields/:field_id.
func (a *App) GetField(c *fiber.Ctx) error {
	id, err := c.ParamsInt("field_id")
	if err != nil {
		return fail(c, fiber.StatusUnprocessableEntity, "Invalid field id")
	}
	field, err := a.fieldForUser(c, id)
	if err != nil {
		return err
	}
	if field == nil {
		return fail(c, fiber.StatusNotFound, "Field not found")
	}
	return c.JSON(field)
}

// UpdateField handles PUT /fields/:field_id.
func (a *App) UpdateField(c *fiber.Ctx) error {
	id, err := c.ParamsInt("field_id")
	if err != nil {
		return fail(c, fiber.StatusUnprocessableEntity, "Invalid field id")
	}
	field, err := a.fieldForUser(c, id)
	if err != nil {
		return err
	}
	if field == nil {
		return fail(c, fiber.StatusNotFound, "Field not found")
	}

	var body map[string]json.RawMessage
	if err := json.Unmarshal(c.Body(), &body); err != nil {
		return fail(c, fiber.StatusUnprocessableEntity, "Invalid request body")
	}
	if ferr := applyFieldUpdate(field, body); ferr != nil {
		return fail(c, ferr.Code, ferr.Message)
	}

	profile := c.Locals("profile").(*models.Profile)
	row := a.Pool.QueryRow(c.UserContext(),
		`UPDATE fields SET field_name = $1, farmer_name = $2, location = $3, village = $4,
		 district = $5, state = $6, latitude = $7, longitude = $8, area_acres = $9,
		 crop_type = $10, soil_type = $11, growth_stage = $12, sowing_date = $13, updated_at = now()
		 WHERE id = $14 AND user_id = $15::uuid RETURNING `+fieldColumns,
		field.FieldName, field.FarmerName, field.Location, field.Village, field.District, field.State,
		field.Latitude, field.Longitude, field.AreaAcres, field.CropType, field.SoilType,
		field.GrowthStage, field.SowingDate, id, profile.ID)

	updated, err := scanField(row)
	if err != nil {
		return err
	}
	services.InvalidateUserBrief(c.UserContext(), a.Pool, profile.ID)
	return c.JSON(updated)
}

// DeleteField handles DELETE /fields/:field_id.
func (a *App) DeleteField(c *fiber.Ctx) error {
	id, err := c.ParamsInt("field_id")
	if err != nil {
		return fail(c, fiber.StatusUnprocessableEntity, "Invalid field id")
	}
	field, err := a.fieldForUser(c, id)
	if err != nil {
		return err
	}
	if field == nil {
		return fail(c, fiber.StatusNotFound, "Field not found")
	}
	profile := c.Locals("profile").(*models.Profile)
	if _, err := a.Pool.Exec(c.UserContext(),
		`DELETE FROM fields WHERE id = $1 AND user_id = $2::uuid`, id, profile.ID); err != nil {
		return err
	}
	services.InvalidateUserBrief(c.UserContext(), a.Pool, profile.ID)
	return c.SendStatus(fiber.StatusNoContent)
}

// ListSensors handles GET /fields/:field_id/sensors.
func (a *App) ListSensors(c *fiber.Ctx) error {
	id, err := c.ParamsInt("field_id")
	if err != nil {
		return fail(c, fiber.StatusUnprocessableEntity, "Invalid field id")
	}
	field, err := a.fieldForUser(c, id)
	if err != nil {
		return err
	}
	if field == nil {
		return fail(c, fiber.StatusNotFound, "Field not found")
	}

	rows, err := a.Pool.Query(c.UserContext(),
		`SELECT id, field_id, sensor_identifier, sensor_type, installation_date
		 FROM sensors WHERE field_id = $1 ORDER BY sensor_identifier`, id)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Failed to load sensors")
	}
	defer rows.Close()
	sensors := make([]*models.Sensor, 0)
	for rows.Next() {
		var s models.Sensor
		if err := rows.Scan(&s.ID, &s.FieldID, &s.SensorIdentifier, &s.SensorType, &s.InstallationDate); err != nil {
			return fail(c, fiber.StatusInternalServerError, "Failed to read sensor record")
		}
		sensors = append(sensors, &s)
	}
	return c.JSON(sensors)
}

// AddSensor handles POST /fields/:field_id/sensors.
func (a *App) AddSensor(c *fiber.Ctx) error {
	id, err := c.ParamsInt("field_id")
	if err != nil {
		return fail(c, fiber.StatusUnprocessableEntity, "Invalid field id")
	}
	field, err := a.fieldForUser(c, id)
	if err != nil {
		return err
	}
	if field == nil {
		return fail(c, fiber.StatusNotFound, "Field not found")
	}

	var body map[string]json.RawMessage
	if err := json.Unmarshal(c.Body(), &body); err != nil {
		return fail(c, fiber.StatusUnprocessableEntity, "Invalid request body")
	}

	identifier, ok, ferr := stringField(body, "sensor_identifier", 1, 100)
	if ferr != nil || !ok || identifier == nil {
		return fail(c, fiber.StatusUnprocessableEntity, "Invalid sensor_identifier")
	}
	sensorType, ok, ferr := stringField(body, "sensor_type", 1, 0)
	if ferr != nil || !ok || sensorType == nil {
		return fail(c, fiber.StatusUnprocessableEntity, "Invalid sensor_type")
	}
	installation, _, ferr := timeField(body, "installation_date")
	if ferr != nil {
		return fail(c, fiber.StatusUnprocessableEntity, "Invalid installation_date")
	}

	var existing int
	err = a.Pool.QueryRow(c.UserContext(),
		`SELECT id FROM sensors WHERE field_id = $1 AND sensor_identifier = $2`, id, *identifier).Scan(&existing)
	if err == nil {
		return fail(c, fiber.StatusConflict, "This sensor is already attached to the field.")
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}

	row := a.Pool.QueryRow(c.UserContext(),
		`INSERT INTO sensors (field_id, sensor_identifier, sensor_type, installation_date)
		 VALUES ($1, $2, $3, $4)
		 RETURNING id, field_id, sensor_identifier, sensor_type, installation_date`,
		id, *identifier, *sensorType, installation)

	var sensor models.Sensor
	if err := row.Scan(&sensor.ID, &sensor.FieldID, &sensor.SensorIdentifier, &sensor.SensorType,
		&sensor.InstallationDate); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return fail(c, fiber.StatusConflict, "This sensor is already attached to the field.")
		}
		return err
	}
	return c.Status(fiber.StatusCreated).JSON(&sensor)
}

func decodeFieldCreate(body map[string]json.RawMessage) (fieldInput, *fiber.Error) {
	var in fieldInput
	required := func(key string, max int) (string, *fiber.Error) {
		value, ok, err := stringField(body, key, 1, max)
		if err != nil || !ok || value == nil {
			return "", fiber.NewError(fiber.StatusUnprocessableEntity, "Invalid "+key)
		}
		return *value, nil
	}

	var ferr *fiber.Error
	if in.fieldName, ferr = required("field_name", 200); ferr != nil {
		return in, ferr
	}
	if in.farmerName, ferr = required("farmer_name", 200); ferr != nil {
		return in, ferr
	}
	if in.location, ferr = required("location", 300); ferr != nil {
		return in, ferr
	}
	if in.cropType, ferr = required("crop_type", 0); ferr != nil {
		return in, ferr
	}
	if in.soilType, ferr = required("soil_type", 0); ferr != nil {
		return in, ferr
	}
	if in.growthStage, ferr = required("growth_stage", 0); ferr != nil {
		return in, ferr
	}

	for _, key := range []string{"village", "district", "state"} {
		value, _, err := stringField(body, key, 0, 200)
		if err != nil {
			return in, fiber.NewError(fiber.StatusUnprocessableEntity, "Invalid "+key)
		}
		switch key {
		case "village":
			in.village = value
		case "district":
			in.district = value
		case "state":
			in.state = value
		}
	}

	latitude, _, latErr := floatField(body, "latitude")
	if latErr != nil {
		return in, fiber.NewError(fiber.StatusUnprocessableEntity, "Invalid latitude")
	}
	if latitude != nil && (*latitude < -90 || *latitude > 90) {
		return in, fiber.NewError(fiber.StatusUnprocessableEntity, "latitude out of range")
	}
	in.latitude = latitude

	longitude, _, lonErr := floatField(body, "longitude")
	if lonErr != nil {
		return in, fiber.NewError(fiber.StatusUnprocessableEntity, "Invalid longitude")
	}
	if longitude != nil && (*longitude < -180 || *longitude > 180) {
		return in, fiber.NewError(fiber.StatusUnprocessableEntity, "longitude out of range")
	}
	in.longitude = longitude

	area, _, err := floatField(body, "area_acres")
	if err != nil || area == nil || *area <= 0 || *area > 10000 {
		return in, fiber.NewError(fiber.StatusUnprocessableEntity, "area_acres must be greater than 0 and at most 10000")
	}
	in.area = *area

	sowingDate, _, sowErr := timeField(body, "sowing_date")
	if sowErr != nil {
		return in, fiber.NewError(fiber.StatusUnprocessableEntity, "Invalid sowing_date")
	}
	in.sowingDate = sowingDate
	return in, nil
}

func applyFieldUpdate(field *models.Field, body map[string]json.RawMessage) *fiber.Error {
	type stringRule struct {
		key string
		max int
		set func(*string)
	}
	for _, rule := range []stringRule{
		{"field_name", 200, func(v *string) { field.FieldName = *v }},
		{"farmer_name", 200, func(v *string) { field.FarmerName = *v }},
		{"location", 300, func(v *string) { field.Location = *v }},
	} {
		value, exists, err := stringField(body, rule.key, 1, rule.max)
		if err != nil {
			return fiber.NewError(fiber.StatusUnprocessableEntity, "Invalid "+rule.key)
		}
		if !exists {
			continue
		}
		if value == nil {
			return fiber.NewError(fiber.StatusUnprocessableEntity, "Invalid "+rule.key)
		}
		rule.set(value)
	}

	nullableStrings := map[string]**string{
		"village":  &field.Village,
		"district": &field.District,
		"state":    &field.State,
	}
	for key, target := range nullableStrings {
		value, exists, err := stringField(body, key, 0, 200)
		if err != nil {
			return fiber.NewError(fiber.StatusUnprocessableEntity, "Invalid "+key)
		}
		if exists {
			*target = value
		}
	}

	for _, key := range []string{"crop_type", "soil_type", "growth_stage"} {
		value, exists, err := stringField(body, key, 1, 0)
		if err != nil {
			return fiber.NewError(fiber.StatusUnprocessableEntity, "Invalid "+key)
		}
		if !exists {
			continue
		}
		if value == nil {
			return fiber.NewError(fiber.StatusUnprocessableEntity, "Invalid "+key)
		}
		switch key {
		case "crop_type":
			field.CropType = *value
		case "soil_type":
			field.SoilType = *value
		case "growth_stage":
			field.GrowthStage = *value
		}
	}

	lat, latSet, err := floatField(body, "latitude")
	if err != nil || (lat != nil && (*lat < -90 || *lat > 90)) {
		return fiber.NewError(fiber.StatusUnprocessableEntity, "Invalid latitude")
	}
	if latSet {
		field.Latitude = lat
	}
	lon, lonSet, err := floatField(body, "longitude")
	if err != nil || (lon != nil && (*lon < -180 || *lon > 180)) {
		return fiber.NewError(fiber.StatusUnprocessableEntity, "Invalid longitude")
	}
	if lonSet {
		field.Longitude = lon
	}

	area, areaSet, err := floatField(body, "area_acres")
	if err != nil || (areaSet && area != nil && (*area <= 0 || *area > 10000)) {
		return fiber.NewError(fiber.StatusUnprocessableEntity, "Invalid area_acres")
	}
	if areaSet {
		if area == nil {
			return fiber.NewError(fiber.StatusUnprocessableEntity, "Invalid area_acres")
		}
		field.AreaAcres = *area
	}

	sowing, sowingSet, err := timeField(body, "sowing_date")
	if err != nil {
		return fiber.NewError(fiber.StatusUnprocessableEntity, "Invalid sowing_date")
	}
	if sowingSet {
		field.SowingDate = sowing
	}
	return nil
}
