package services

import (
	"context"
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"verdant/api/internal/ml"
	"verdant/api/internal/models"
)

// DatasetStats mirrors app/ml/training/dataset.DatasetBundle for model status.
type DatasetStats struct {
	SampleCount         int
	FieldCount          int
	SpanDays            float64
	Limitations         []string
	MissingFeatureCount map[string]int
	ReadingCounts       map[int]int
}

func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

func maxTime(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

// BuildDatasetStats computes training-set stats from DB rows, mirroring
// build_dataset() in app/ml/training/dataset.py.
func BuildDatasetStats(fields []models.Field, readingsByField map[int][]models.Reading,
	weatherByField map[int][]models.WeatherRow, eventsByField map[int][]models.IrrigationEventRow) DatasetStats {
	fieldIDs := make([]int, 0, len(fields))
	for _, field := range fields {
		fieldIDs = append(fieldIDs, field.ID)
	}

	var samples []sampleKeyed
	readingCounts := make(map[int]int)
	limitations := []string{}

	for _, field := range fields {
		readings := readingsByField[field.ID]
		readingCounts[field.ID] = len(readings)
		if len(readings) < 3 {
			limitations = append(limitations,
				fmt.Sprintf("Field %d has %d reading(s); it contributes no training rows.",
					field.ID, len(readings)))
			continue
		}
		weather := weatherByField[field.ID]
		events := eventsByField[field.ID]
		area := field.AreaAcres
		for _, reading := range readings {
			recorded := reading.RecordedAt.UTC()
			target, moisture, ok := ml.FindHorizonTarget(readingsFromModels(readings), recorded, ml.HorizonHours, ml.HorizonToleranceHours)
			if !ok {
				continue
			}
			context := ml.BuildContext(ml.BuildContextInput{
				AtTime:           recorded,
				Readings:         readingsFromModels(readings),
				Weather:          weatherFromModels(weather),
				IrrigationEvents: eventsFromModels(events),
				CropType:         field.CropType,
				SoilType:         field.SoilType,
				GrowthStage:      field.GrowthStage,
				AreaAcres:        &area,
				SowingDate:       field.SowingDate,
			})
			vector := ml.Vectorise(context)
			samples = append(samples, sampleKeyed{
				fieldID:     field.ID,
				featureTime: recorded,
				targetTime:  target,
				target:      moisture,
				features:    vector,
				cropType:    field.CropType,
				fieldName:   field.FieldName,
			})
		}
	}

	spanStart := time.Time{}
	spanEnd := time.Time{}
	spanSet := false
	for _, s := range samples {
		if !spanSet {
			spanStart, spanEnd = s.featureTime, s.targetTime
			spanSet = true
			continue
		}
		spanStart = minTime(spanStart, s.featureTime)
		spanEnd = maxTime(spanEnd, s.targetTime)
	}
	spanDays := 0.0
	if spanSet {
		spanDays = spanEnd.Sub(spanStart).Seconds() / 86400.0
	}

	missing := map[string]int{}
	if len(samples) > 0 {
		names := ml.FeatureNames()
		for _, name := range names {
			count := 0
			for _, s := range samples {
				if s.features[name] == nil {
					count++
				}
			}
			if count > 0 {
				missing[name] = count
			}
		}
	}

	if len(samples) == 0 {
		limitations = append(limitations,
			"No field has enough readings to form a 24 h ahead supervised sample.")
	} else {
		thin := []int{}
		for fid, count := range readingCounts {
			if count < 3 {
				thin = append(thin, fid)
			}
		}
		if len(thin) > 0 {
			sort.Ints(thin)
			limitations = append(limitations, fmt.Sprintf("Fields %v have fewer than 3 readings and could not "+
				"contribute samples.", thin))
		}
	}

	return DatasetStats{
		SampleCount:         len(samples),
		FieldCount:          len(fieldIDs),
		SpanDays:            math.Round(spanDays*100) / 100,
		Limitations:         limitations,
		MissingFeatureCount: missing,
		ReadingCounts:       readingCounts,
	}
}

// RequirementReport mirrors build_dataset.requirement_report().
func RequirementReport(stats DatasetStats) map[string]any {
	return map[string]any{
		"min_training_samples":    200,
		"min_fields":              3,
		"min_span_days":           21,
		"actual_training_samples": stats.SampleCount,
		"actual_fields":           stats.FieldCount,
		"actual_span_days":        stats.SpanDays,
		"meets_requirements":      stats.SampleCount >= 200 && stats.FieldCount >= 3 && stats.SpanDays >= 21,
	}
}

type sampleKeyed struct {
	fieldID     int
	featureTime time.Time
	targetTime  time.Time
	target      float64
	features    map[string]*float64
	cropType    string
	fieldName   string
}

// BuildDatasetStatsFromDB mirrors build_dataset() using the PostgreSQL pool.
func BuildDatasetStatsFromDB(pool *pgxpool.Pool, ctx context.Context) (DatasetStats, error) {
	fields := []models.Field{}
	fieldRows, err := pool.Query(ctx,
		`SELECT id, user_id::text, field_name, farmer_name, location, village, district, state,
		 latitude, longitude, area_acres, crop_type, soil_type, growth_stage, sowing_date, created_at, updated_at
		 FROM fields ORDER BY field_name`)
	if err != nil {
		return DatasetStats{}, err
	}
	defer fieldRows.Close()
	for fieldRows.Next() {
		var f models.Field
		if err := fieldRows.Scan(&f.ID, &f.UserID, &f.FieldName, &f.FarmerName, &f.Location, &f.Village,
			&f.District, &f.State, &f.Latitude, &f.Longitude, &f.AreaAcres, &f.CropType, &f.SoilType,
			&f.GrowthStage, &f.SowingDate, &f.CreatedAt, &f.UpdatedAt); err != nil {
			return DatasetStats{}, err
		}
		fields = append(fields, f)
	}

	readingsByField := map[int][]models.Reading{}
	weatherByField := map[int][]models.WeatherRow{}
	eventsByField := map[int][]models.IrrigationEventRow{}
	for _, field := range fields {
		readingRows, err := pool.Query(ctx,
			`SELECT id, field_id, sensor_id, sensor_identifier, moisture_percentage, soil_temperature, source,
			 recorded_at, ingested_at, validation_status, growth_stage
			 FROM sensor_readings WHERE field_id = $1 ORDER BY recorded_at`, field.ID)
		if err != nil {
			return DatasetStats{}, err
		}
		readings, err := pgx.CollectRows(readingRows, pgx.RowToStructByName[models.Reading])
		readingRows.Close()
		if err != nil {
			return DatasetStats{}, err
		}
		readingsByField[field.ID] = readings

		weatherRows, err := pool.Query(ctx,
			`SELECT temperature, humidity, wind_speed, rainfall_probability, rainfall, provider, recorded_at
			 FROM weather_records WHERE field_id = $1 ORDER BY recorded_at`, field.ID)
		if err != nil {
			return DatasetStats{}, err
		}
		weathers, err := pgx.CollectRows(weatherRows, pgx.RowToStructByName[models.WeatherRow])
		weatherRows.Close()
		if err != nil {
			return DatasetStats{}, err
		}
		weatherByField[field.ID] = weathers

		eventRows, err := pool.Query(ctx,
			`SELECT field_id, start_time, water_volume_litres FROM irrigation_events WHERE field_id = $1 ORDER BY start_time`, field.ID)
		if err != nil {
			return DatasetStats{}, err
		}
		events, err := pgx.CollectRows(eventRows, pgx.RowToStructByName[models.IrrigationEventRow])
		eventRows.Close()
		if err != nil {
			return DatasetStats{}, err
		}
		eventsByField[field.ID] = events
	}

	return BuildDatasetStats(fields, readingsByField, weatherByField, eventsByField), nil
}
