package services

import (
	"fmt"
	"sort"
	"time"

	"verdant/api/internal/models"
)

type WaterUsageSummary struct {
	TotalLitres                float64
	MeasuredEventCount         int
	UnmeasuredEventCount       int
	EventsWithoutMeasurement   []map[string]any
	PeriodStart                string
	PeriodEnd                  string
	ByField                    []map[string]any
	ByCrop                     []map[string]any
	ByDay                      []map[string]any
	DailySeries                []map[string]any
	WeeklySeries               []map[string]any
	MonthlySeries              []map[string]any
	AveragePerEventLitres      *float64
	AveragePerEventDays        *float64
	IrrigationFrequencyPerWeek *float64
	LitresPerAcre              *float64
	PlannedVsActual            []map[string]any
	EstimatedVsActual          []map[string]any
	DataNotes                  []string
}

func localDate(t time.Time, tz *time.Location) string {
	return t.In(tz).Format("2006-01-02")
}

func bucketKey(t time.Time, tz *time.Location, granularity string) string {
	local := t.In(tz)
	switch granularity {
	case "week":
		monday := local.AddDate(0, 0, -int(local.Weekday()))
		return monday.Format("2006-01-02")
	case "month":
		return local.Format("2006-01")
	default:
		return local.Format("2006-01-02")
	}
}

func round1(v float64) float64 { return PyRound(v, 1) }
func round2(v float64) float64 { return PyRound(v, 2) }

func WaterUsage(events []models.IrrigationEventRow, fields []models.Field, tz *time.Location,
	fieldID *int, start, end *time.Time) WaterUsageSummary {

	filtered := []models.IrrigationEventRow{}
	for _, event := range events {
		if fieldID != nil && event.FieldID != *fieldID {
			continue
		}
		if start != nil && event.StartTime.Before(*start) {
			continue
		}
		if end != nil && event.StartTime.After(*end) {
			continue
		}
		filtered = append(filtered, event)
	}
	sort.SliceStable(filtered, func(i, j int) bool {
		return filtered[i].StartTime.Before(filtered[j].StartTime)
	})

	fieldMap := map[int]models.Field{}
	for _, f := range fields {
		fieldMap[f.ID] = f
	}

	total := 0.0
	measured := 0
	unmeasured := 0
	missing := []map[string]any{}
	perField := map[int]map[string]any{}
	perCrop := map[string]map[string]any{}

	areaSum := 0.0
	for _, f := range fields {
		if f.AreaAcres > 0 {
			areaSum += f.AreaAcres
		}
	}

	for _, event := range filtered {
		field := fieldMap[event.FieldID]
		if event.WaterVolumeLitres == nil {
			unmeasured++
			missing = append(missing, map[string]any{
				"event_id":         event.ID,
				"field_id":         event.FieldID,
				"field_name":       field.FieldName,
				"start_time":       event.StartTime.UTC(),
				"duration_minutes": event.DurationMinutes,
			})
			continue
		}
		measured++
		volume := *event.WaterVolumeLitres
		total += volume

		entry := perField[event.FieldID]
		if entry == nil {
			entry = map[string]any{
				"field_id":     event.FieldID,
				"field_name":   field.FieldName,
				"crop_type":    field.CropType,
				"area_acres":   field.AreaAcres,
				"total_litres": 0.0,
				"events":       0,
			}
		}
		entry["total_litres"] = entry["total_litres"].(float64) + volume
		entry["events"] = entry["events"].(int) + 1
		perField[event.FieldID] = entry

		if field.CropType != "" {
			cropEntry := perCrop[field.CropType]
			if cropEntry == nil {
				cropEntry = map[string]any{
					"crop_type": field.CropType, "total_litres": 0.0, "events": 0, "fields": []int{},
				}
			}
			cropEntry["total_litres"] = cropEntry["total_litres"].(float64) + volume
			cropEntry["events"] = cropEntry["events"].(int) + 1
			fieldsList := cropEntry["fields"].([]int)
			seen := false
			for _, id := range fieldsList {
				if id == field.ID {
					seen = true
					break
				}
			}
			if !seen {
				cropEntry["fields"] = append(fieldsList, field.ID)
			}
			perCrop[field.CropType] = cropEntry
		}
	}

	byField := []map[string]any{}
	for _, entry := range perField {
		totalL := entry["total_litres"].(float64)
		eventsCount := entry["events"].(int)
		area := entry["area_acres"].(float64)
		entry["total_litres"] = round1(totalL)
		if area > 0 {
			entry["litres_per_acre"] = round1(totalL / area)
		}
		if eventsCount > 0 {
			entry["average_per_event_litres"] = round1(totalL / float64(eventsCount))
		}
		byField = append(byField, entry)
	}
	sort.SliceStable(byField, func(i, j int) bool {
		return byField[i]["total_litres"].(float64) > byField[j]["total_litres"].(float64)
	})

	byCrop := []map[string]any{}
	for _, entry := range perCrop {
		totalL := entry["total_litres"].(float64)
		eventsCount := entry["events"].(int)
		entry["total_litres"] = round1(totalL)
		fieldsList := entry["fields"].([]int)
		sort.Ints(fieldsList)
		entry["fields"] = fieldsList
		if eventsCount > 0 {
			entry["average_per_event_litres"] = round1(totalL / float64(eventsCount))
		}
		byCrop = append(byCrop, entry)
	}
	sort.SliceStable(byCrop, func(i, j int) bool {
		return byCrop[i]["total_litres"].(float64) > byCrop[j]["total_litres"].(float64)
	})

	averagePerEvent := (*float64)(nil)
	if measured > 0 {
		v := round1(total / float64(measured))
		averagePerEvent = &v
	}

	intervals := []float64{}
	byFieldTimes := map[int][]time.Time{}
	for _, event := range filtered {
		byFieldTimes[event.FieldID] = append(byFieldTimes[event.FieldID], event.StartTime)
	}
	for _, times := range byFieldTimes {
		sort.SliceStable(times, func(i, j int) bool { return times[i].Before(times[j]) })
		for k := 1; k < len(times); k++ {
			intervals = append(intervals, times[k].Sub(times[k-1]).Hours()/24.0)
		}
	}
	averageDays := (*float64)(nil)
	if len(intervals) > 0 {
		sum := 0.0
		for _, v := range intervals {
			sum += v
		}
		v := round2(sum / float64(len(intervals)))
		averageDays = &v
	}
	frequencyPerWeek := (*float64)(nil)
	if averageDays != nil && *averageDays > 0 {
		v := round2(7.0 / *averageDays)
		frequencyPerWeek = &v
	}

	litresPerAcre := (*float64)(nil)
	if areaSum > 0 {
		v := round1(total / areaSum)
		litresPerAcre = &v
	}

	byDay := map[string]map[string]any{}
	for _, event := range filtered {
		if event.WaterVolumeLitres == nil {
			continue
		}
		key := bucketKey(event.StartTime, tz, "day")
		entry := byDay[key]
		if entry == nil {
			entry = map[string]any{"date": key, "total_litres": 0.0, "events": 0}
			byDay[key] = entry
		}
		entry["total_litres"] = entry["total_litres"].(float64) + *event.WaterVolumeLitres
		entry["events"] = entry["events"].(int) + 1
	}
	for _, entry := range byDay {
		entry["total_litres"] = round1(entry["total_litres"].(float64))
	}
	byDayList := []map[string]any{}
	for _, entry := range byDay {
		byDayList = append(byDayList, entry)
	}
	sort.SliceStable(byDayList, func(i, j int) bool {
		return byDayList[i]["date"].(string) < byDayList[j]["date"].(string)
	})

	series := func(granularity string) []map[string]any {
		buckets := map[string]float64{}
		counts := map[string]int{}
		for _, event := range filtered {
			if event.WaterVolumeLitres == nil {
				continue
			}
			key := bucketKey(event.StartTime, tz, granularity)
			buckets[key] += *event.WaterVolumeLitres
			counts[key]++
		}
		keys := []string{}
		for key := range buckets {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		out := []map[string]any{}
		for _, key := range keys {
			out = append(out, map[string]any{
				"bucket": key, "litres": round1(buckets[key]), "events": counts[key],
			})
		}
		return out
	}

	notes := []string{}
	if unmeasured > 0 {
		notes = append(notes, fmt.Sprintf("%d irrigation event(s) have no measured volume and are excluded from every total.", unmeasured))
	}
	if measured == 0 {
		notes = append(notes, "No measured irrigation volume is recorded yet, so the totals are empty rather than estimated.")
	}

	return WaterUsageSummary{
		TotalLitres:              round1(total),
		MeasuredEventCount:       measured,
		UnmeasuredEventCount:     unmeasured,
		EventsWithoutMeasurement: missing,
		PeriodStart: func() string {
			if start == nil {
				return ""
			}
			return start.UTC().Format("2006-01-02T15:04:05Z")
		}(),
		PeriodEnd: func() string {
			if end == nil {
				return ""
			}
			return end.UTC().Format("2006-01-02T15:04:05Z")
		}(),
		ByField:                    byField,
		ByCrop:                     byCrop,
		ByDay:                      byDayList,
		DailySeries:                series("day"),
		WeeklySeries:               series("week"),
		MonthlySeries:              series("month"),
		AveragePerEventLitres:      averagePerEvent,
		AveragePerEventDays:        averageDays,
		IrrigationFrequencyPerWeek: frequencyPerWeek,
		LitresPerAcre:              litresPerAcre,
		DataNotes:                  notes,
	}
}

func PeriodTotals(events []models.IrrigationEventRow, tz *time.Location) map[string]any {
	now := time.Now().In(tz)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, tz)
	weekStart := today.AddDate(0, 0, -int(today.Weekday()))
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, tz)

	sumBetween := func(start, end time.Time) (float64, int) {
		total := 0.0
		count := 0
		for _, event := range events {
			if event.WaterVolumeLitres == nil {
				continue
			}
			local := event.StartTime.In(tz)
			d := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, tz)
			if !d.Before(start) && !d.After(end) {
				total += *event.WaterVolumeLitres
				count++
			}
		}
		return round1(total), count
	}

	todayLitres, todayEvents := sumBetween(today, today)
	weekLitres, weekEvents := sumBetween(weekStart, today)
	monthLitres, monthEvents := sumBetween(monthStart, today)

	return map[string]any{
		"today":       map[string]any{"litres": todayLitres, "events": todayEvents},
		"this_week":   map[string]any{"litres": weekLitres, "events": weekEvents},
		"this_month":  map[string]any{"litres": monthLitres, "events": monthEvents},
		"timezone":    tz.String(),
		"week_start":  weekStart.Format("2006-01-02"),
		"month_start": monthStart.Format("2006-01-02"),
	}
}

func PreviousPeriodComparison(events []models.IrrigationEventRow, tz *time.Location, days int) map[string]any {
	now := time.Now().In(tz)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, tz)
	currentStart := today.AddDate(0, 0, -(days - 1))
	previousStart := currentStart.AddDate(0, 0, -days)
	previousEnd := currentStart.AddDate(0, 0, -1)

	sum := func(start, end time.Time) float64 {
		total := 0.0
		for _, event := range events {
			if event.WaterVolumeLitres == nil {
				continue
			}
			local := event.StartTime.In(tz)
			d := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, tz)
			if !d.Before(start) && !d.After(end) {
				total += *event.WaterVolumeLitres
			}
		}
		return round1(total)
	}
	current := sum(currentStart, today)
	previous := sum(previousStart, previousEnd)
	var change, changePercent *float64
	if previous > 0 {
		c := round1(current - previous)
		change = &c
		p := round2((current - previous) / previous * 100.0)
		changePercent = &p
	}
	return map[string]any{
		"days":            days,
		"current_start":   currentStart.Format("2006-01-02"),
		"current_end":     today.Format("2006-01-02"),
		"previous_start":  previousStart.Format("2006-01-02"),
		"previous_end":    previousEnd.Format("2006-01-02"),
		"current_litres":  current,
		"previous_litres": previous,
		"change_litres":   change,
		"change_percent":  changePercent,
	}
}

func PlannedVsActual(schedules []models.ScheduleRow, tz *time.Location, fieldID *int) []map[string]any {
	planned := map[string]float64{}
	actual := map[string]float64{}
	for _, row := range schedules {
		if fieldID != nil && row.FieldID != *fieldID {
			continue
		}
		key := bucketKey(time.Date(row.ScheduledDate.Year(), row.ScheduledDate.Month(), row.ScheduledDate.Day(), 0, 0, 0, 0, time.UTC), tz, "day")
		if row.EstimatedVolumeLitres != nil {
			planned[key] += *row.EstimatedVolumeLitres
		}
		if row.ActualVolumeLitres != nil {
			actual[key] += *row.ActualVolumeLitres
		}
	}
	keys := map[string]bool{}
	for key := range planned {
		keys[key] = true
	}
	for key := range actual {
		keys[key] = true
	}
	sorted := []string{}
	for key := range keys {
		sorted = append(sorted, key)
	}
	sort.Strings(sorted)
	out := []map[string]any{}
	for _, key := range sorted {
		out = append(out, map[string]any{
			"date":           key,
			"planned_litres": round1(planned[key]),
			"actual_litres":  round1(actual[key]),
		})
	}
	return out
}

func EstimatedVsActual(schedules []models.ScheduleRow, events []models.IrrigationEventRow) []map[string]any {
	eventsByField := map[int][]models.IrrigationEventRow{}
	for _, event := range events {
		eventsByField[event.FieldID] = append(eventsByField[event.FieldID], event)
	}
	_ = eventsByField
	out := []map[string]any{}
	for _, row := range schedules {
		if row.Status != "completed" {
			continue
		}
		estimated := row.EstimatedVolumeLitres
		actual := row.ActualVolumeLitres
		if estimated == nil && actual == nil {
			continue
		}
		var difference, differencePercent *float64
		if estimated != nil && actual != nil && *estimated > 0 {
			d := round1(*actual - *estimated)
			difference = &d
			p := round2((*actual - *estimated) / *estimated * 100.0)
			differencePercent = &p
		}
		out = append(out, map[string]any{
			"schedule_id":        row.ID,
			"field_id":           row.FieldID,
			"field_name":         row.FieldName,
			"scheduled_date":     localDate(row.ScheduledDate, time.UTC),
			"estimated_litres":   estimated,
			"actual_litres":      actual,
			"difference_litres":  difference,
			"difference_percent": differencePercent,
		})
	}
	return out
}
